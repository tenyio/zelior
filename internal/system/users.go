package system

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/mail"
	"zelior/internal/verification"
)

const (
	UserList          = "system:user:list"
	UserRead          = "system:user:read"
	UserCreate        = "system:user:create"
	UserUpdate        = "system:user:update"
	UserDelete        = "system:user:delete"
	UserResetPassword = "system:user:reset-password"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrDuplicateUsername = errors.New("username already exists")
	ErrUserVersion       = errors.New("user version conflict")
	ErrLastAdmin         = errors.New("at least one enabled administrator is required")
	ErrAdminDelete       = errors.New("built-in administrator cannot be deleted")
)

type Users struct {
	Stats       cache.Backend
	Storage     ObjectStore
	Development bool
	SMSDelivery func(context.Context, string, string) error
	DB          *gorm.DB
	Mail        mail.Sender
	Codes       verification.Service
}

type User struct {
	OutsideScope       bool      `json:"outside_scope,omitempty" gorm:"-"`
	ID                 int64     `json:"id,string"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"display_name"`
	Avatar             string    `json:"avatar,omitempty"`
	Status             string    `json:"status"`
	IsSuperAdmin       bool      `json:"is_super_admin"`
	ActivationRequired bool      `json:"activation_required"`
	Version            int64     `json:"version"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type UserListQuery struct {
	Page, Size       int
	Username, Status string
}

type UserPatch struct {
	Version     int64
	DisplayName *string
	Status      *string
}

const userColumns = "id, username, display_name, status, version, created_at, updated_at"
const userDetails = userColumns + ", " + auth.AccountAvatarColumn + `, activation_code_hash IS NOT NULL AS activation_required, EXISTS (
	SELECT 1 FROM sys_user_role ur JOIN sys_role r ON r.id = ur.role_id
	WHERE ur.user_id = sys_user.id AND r.code = 'SUPER_ADMIN'
) AS is_super_admin`

func (u Users) List(ctx context.Context, account auth.Account, filters UserListQuery) ([]User, int64, error) {
	rows := make([]User, 0)
	var total int64
	err := readAuthorized(u.DB, ctx, account, UserList, func(tx *gorm.DB) error {
		query := tx.Table("sys_user")
		if filters.Username != "" {
			query = query.Where("username ILIKE ? ESCAPE '!'", literalContains(filters.Username))
		}
		if filters.Status != "" {
			query = query.Where("status = ?", filters.Status)
		}
		if err := readPage(query, userDetails, "id", filters.Page, filters.Size, &rows, &total); err != nil {
			return err
		}
		ids := make([]int64, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		denied, err := outsideScope(tx, account, true, ids)
		if err != nil {
			return err
		}
		for i := range rows {
			rows[i].OutsideScope = denied[rows[i].ID]
		}
		return nil
	})
	return rows, total, err
}

func (u Users) Get(ctx context.Context, account auth.Account, id int64) (User, error) {
	var row User
	err := readAuthorized(u.DB, ctx, account, UserRead, func(tx *gorm.DB) error {
		if err := findUser(tx, id, &row); err != nil {
			return err
		}
		denied, err := outsideScope(tx, account, true, []int64{id})
		row.OutsideScope = denied[id]
		return err
	})
	return row, err
}

func (u Users) Create(ctx context.Context, account auth.Account, requestID string, input User, invite string) (CreatedUser, error) {
	var row CreatedUser
	start := time.Now()
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, UserCreate); err != nil {
			return err
		}
		if invite != "" {
			if u.sender(tx) == nil {
				return ErrMailUnavailable
			}
			var err error
			invite, err = normalizeEmail(invite)
			if err != nil {
				return err
			}
			if err = checkDomain(tx, invite); err != nil {
				return err
			}
		}
		row.Activation = newUserActivation()
		insert := tx.Raw(`INSERT INTO sys_user (username, display_name, password_hash, status, activation_code_hash, activation_expires_at)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (username) DO NOTHING RETURNING `+userColumns,
			input.Username, input.DisplayName, "", input.Status,
			activationCodeHash(row.Activation.Code), row.Activation.ExpiresAt).Scan(&row.User)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 {
			return ErrDuplicateUsername
		}
		row.ActivationRequired = true
		return auditWrite(tx, requestID, account.ID, UserCreate, "USER", row.ID, start)
	})
	if err == nil && invite != "" {
		u.notifyActivation(ctx, invite, &row.Activation)
	}
	return row, err
}

func (u Users) Update(ctx context.Context, account auth.Account, requestID string, id int64, patch UserPatch) (User, error) {
	var row User
	err := batchWrite(ctx, u.DB, account, UserUpdate, map[int64]int64{id: patch.Version}, func(tx *gorm.DB, id, version int64) error {
		return updateUser(tx, account, requestID, id, patch, &row)
	})
	return row, err
}

func (u Users) BatchStatus(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64, status string) error {
	return batchWrite(ctx, u.DB, account, UserUpdate, versions, func(tx *gorm.DB, id, version int64) error {
		return updateUser(tx, account, requestID, id, UserPatch{Version: version, Status: &status}, &User{})
	})
}

func updateUser(tx *gorm.DB, account auth.Account, requestID string, id int64, patch UserPatch, row *User) error {
	start := time.Now()
	if err := findUser(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id, row); err != nil {
		return err
	}

	disabling := row.Status == "ENABLED" && patch.Status != nil && *patch.Status == "DISABLED"
	if row.IsSuperAdmin {
		if err := protectAdministrator(tx, account.ID, id, disabling); err != nil {
			return err
		}
	}
	if row.Version != patch.Version {
		return ErrUserVersion
	}
	changes := map[string]any{}
	if patch.DisplayName != nil && *patch.DisplayName != row.DisplayName {
		changes["display_name"] = *patch.DisplayName
	}
	if patch.Status != nil && *patch.Status != row.Status {
		changes["status"] = *patch.Status
		changes["session_version"] = gorm.Expr("session_version + 1")
	}
	if len(changes) == 0 {
		return nil
	}
	changes["version"] = gorm.Expr("version + 1")
	changes["updated_at"] = gorm.Expr("now()")
	if err := tx.Table("sys_user").Where("id = ?", id).Updates(changes).Error; err != nil {
		return err
	}
	if err := findUser(tx, id, row); err != nil {
		return err
	}
	return auditWrite(tx, requestID, account.ID, UserUpdate, "USER", id, start)
}

func (u Users) Delete(ctx context.Context, account auth.Account, requestID string, id, version int64) error {
	return u.BatchDelete(ctx, account, requestID, map[int64]int64{id: version})
}

func (u Users) BatchDelete(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64) error {
	start := time.Now()
	return batchWrite(ctx, u.DB, account, UserDelete, versions, func(tx *gorm.DB, id, version int64) error {
		var row User
		if err := findUser(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id, &row); err != nil {
			return err
		}
		if row.IsSuperAdmin {
			return ErrAdminDelete
		}
		if row.Version != version {
			return ErrUserVersion
		}
		if err := tx.Exec(`DELETE FROM sys_user_role WHERE user_id = ?`, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM sys_user WHERE id = ?`, id).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, UserDelete, "USER", id, start)
	})
}

func (u Users) ResetPassword(ctx context.Context, account auth.Account, requestID string, id, version int64, password string) (*UserActivation, error) {
	start := time.Now()
	var activation *UserActivation
	var recipient string
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockUserForWrite(tx, account, UserResetPassword, id, &user); err != nil {
			return err
		}
		if user.IsSuperAdmin {
			if err := protectAdministrator(tx, account.ID, id, false); err != nil {
				return err
			}
		}
		if user.Version != version {
			return ErrUserVersion
		}
		var passwordHash string
		var codeHash *string
		var expiresAt *time.Time
		if user.IsSuperAdmin {
			if password == "" {
				return ErrPersonalAdminPassword
			}
			passwordHash = auth.HashPassword(password)
		} else {
			issued := newUserActivation()
			digest := activationCodeHash(issued.Code)
			codeHash, expiresAt = &digest, &issued.ExpiresAt
			activation = &issued
			if u.sender(tx) != nil {
				if err := tx.Raw("SELECT email FROM sys_user WHERE id=? AND email_verified", id).Scan(&recipient).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Exec(`UPDATE sys_user SET password_hash = ?, session_version = session_version + 1,
			activation_code_hash = ?, activation_expires_at = ?, version = version + 1, updated_at = now() WHERE id = ?`,
			passwordHash, codeHash, expiresAt, id).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, UserResetPassword, "USER", id, start)
	})
	if err == nil && activation != nil && recipient != "" {
		u.notifyActivation(ctx, recipient, activation)
	}
	return activation, err
}

func lockUserForWrite(tx *gorm.DB, account auth.Account, operation string, id int64, row *User) error {
	// Serialize changes to accounts and role membership before checking permissions.
	if err := lockPolicy(tx); err != nil {
		return err
	}
	if err := auth.Authorize(tx, account, operation); err != nil {
		return err
	}
	if err := findUser(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id, row); err != nil {
		return err
	}
	if row.IsSuperAdmin {
		return nil
	}
	return checkScope(tx, account, true, id)
}

func findUser(tx *gorm.DB, id int64, row *User) error {
	err := tx.Table("sys_user").Select(userDetails).Where("id = ?", id).Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrUserNotFound
	}
	return err
}

func protectAdministrator(tx *gorm.DB, actorID, targetID int64, disabling bool) error {
	var actorAdmin, enabledPeer bool
	err := tx.Raw(`SELECT
		EXISTS (SELECT 1 FROM sys_user_role ur WHERE ur.role_id = r.id AND ur.user_id = ? AND r.status = 'ENABLED'),
		EXISTS (SELECT 1 FROM sys_user_role ur JOIN sys_user u ON u.id = ur.user_id
			WHERE ur.role_id = r.id AND u.id <> ? AND u.status = 'ENABLED' AND r.status = 'ENABLED')
		FROM sys_role r WHERE r.code = 'SUPER_ADMIN'`, actorID, targetID).
		Row().Scan(&actorAdmin, &enabledPeer)
	if err != nil {
		return err
	}
	if !actorAdmin {
		return auth.ErrForbidden
	}
	if disabling && !enabledPeer {
		return ErrLastAdmin
	}
	return nil
}

func auditWrite(tx *gorm.DB, requestID string, actorID int64, operation, targetType string, targetID int64, start time.Time) error {
	return tx.Exec(`INSERT INTO sys_operation_log (request_id, actor_id, operation_code, target_type, target_id, result, duration_ms)
		VALUES (?, ?, ?, ?, ?, 'SUCCESS', ?)`,
		requestID, actorID, operation, targetType, targetID, time.Since(start).Milliseconds()).Error
}

func readAuthorized(db *gorm.DB, ctx context.Context, account auth.Account, operation string, run func(*gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.Authorize(tx, account, operation); err != nil {
			return err
		}
		return run(tx)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func literalContains(value string) string {
	return "%" + likeEscaper.Replace(value) + "%"
}
