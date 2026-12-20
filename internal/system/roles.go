package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
)

const (
	RoleList   = "system:role:list"
	RoleRead   = "system:role:read"
	RoleCreate = "system:role:create"
	RoleUpdate = "system:role:update"
	RoleDelete = "system:role:delete"
)

var (
	ErrRoleNotFound = errors.New("role not found")
	ErrRoleCode     = errors.New("role code already exists")
	ErrRoleVersion  = errors.New("role version conflict")
	ErrBuiltInRole  = errors.New("built-in role is protected")
)

type Roles struct{ DB *gorm.DB }

type Role struct {
	OutsideScope    bool      `json:"outside_scope,omitempty" gorm:"-"`
	ID              int64     `json:"id,string"`
	Code            string    `json:"code"`
	DisallowConsole bool      `json:"disallow_console"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type RoleListQuery struct {
	Page, Size      int
	Keyword, Status string
}

type RolePatch struct {
	Version int64
	Name    *string
	Status  *string
}

func (r Roles) List(ctx context.Context, account auth.Account, filters RoleListQuery) ([]Role, int64, error) {
	rows := make([]Role, 0)
	var total int64
	err := readAuthorized(r.DB, ctx, account, RoleList, func(tx *gorm.DB) error {
		query := tx.Table("sys_role")
		if filters.Keyword != "" {
			pattern := literalContains(filters.Keyword)
			query = query.Where("(code ILIKE ? ESCAPE '!' OR name ILIKE ? ESCAPE '!')", pattern, pattern)
		}
		if filters.Status != "" {
			query = query.Where("status = ?", filters.Status)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		if err := query.Order("id").Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(&rows).Error; err != nil {
			return err
		}
		ids := make([]int64, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		denied, err := outsideScope(tx, account, false, ids)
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

func (r Roles) Get(ctx context.Context, account auth.Account, id int64) (Role, error) {
	var row Role
	err := readAuthorized(r.DB, ctx, account, RoleRead, func(tx *gorm.DB) error {
		if err := findRole(tx, id, &row); err != nil {
			return err
		}
		denied, err := outsideScope(tx, account, false, []int64{id})
		row.OutsideScope = denied[id]
		return err
	})
	return row, err
}

func (r Roles) Update(ctx context.Context, account auth.Account, requestID string, id int64, patch RolePatch) (Role, error) {
	var row Role
	err := batchWrite(ctx, r.DB, account, RoleUpdate, map[int64]int64{id: patch.Version}, func(tx *gorm.DB, id, version int64) error {
		return updateRole(tx, account.ID, requestID, id, patch, &row)
	})
	return row, err
}

func (r Roles) BatchStatus(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64, status string) error {
	return batchWrite(ctx, r.DB, account, RoleUpdate, versions, func(tx *gorm.DB, id, version int64) error {
		return updateRole(tx, account.ID, requestID, id, RolePatch{Version: version, Status: &status}, &Role{})
	})
}

func updateRole(tx *gorm.DB, actorID int64, requestID string, id int64, patch RolePatch, row *Role) error {
	start := time.Now()
	if err := lockMutableRole(tx, id, patch.Version, row); err != nil {
		return err
	}

	changes := map[string]any{}
	if patch.Name != nil && *patch.Name != row.Name {
		changes["name"] = *patch.Name
	}
	statusChanged := patch.Status != nil && *patch.Status != row.Status
	if statusChanged {
		changes["status"] = *patch.Status
	}
	if len(changes) == 0 {
		return nil
	}
	changes["version"] = gorm.Expr("version + 1")
	changes["updated_at"] = gorm.Expr("now()")
	if err := tx.Table("sys_role").Where("id = ?", id).Updates(changes).Error; err != nil {
		return err
	}
	if err := findRole(tx, id, row); err != nil {
		return err
	}
	return auditWrite(tx, requestID, actorID, RoleUpdate, "ROLE", id, start)
}

func (r Roles) Delete(ctx context.Context, account auth.Account, requestID string, id, version int64) error {
	return r.BatchDelete(ctx, account, requestID, map[int64]int64{id: version})
}

func (r Roles) BatchDelete(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64) error {
	start := time.Now()
	return batchWrite(ctx, r.DB, account, RoleDelete, versions, func(tx *gorm.DB, id, version int64) error {
		var row Role
		if err := lockMutableRole(tx, id, version, &row); err != nil {
			return err
		}
		if err := tx.Exec(`WITH removed AS (
			DELETE FROM sys_user_role WHERE role_id = ? RETURNING user_id
		)
		UPDATE sys_user SET version = version + 1, updated_at = now()
		WHERE id IN (SELECT user_id FROM removed)`, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM sys_role_permission WHERE role_id = ?`, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM sys_role WHERE id = ?`, id).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, RoleDelete, "ROLE", id, start)
	})
}

func lockRoleForWrite(tx *gorm.DB, account auth.Account, operation string, id, version int64, row *Role) error {
	if err := lockPolicy(tx); err != nil {
		return err
	}
	if err := auth.Authorize(tx, account, operation); err != nil {
		return err
	}
	if err := checkScope(tx, account, false, id); err != nil {
		return err
	}
	return lockMutableRole(tx, id, version, row)
}

func lockMutableRole(tx *gorm.DB, id, version int64, row *Role) error {
	if err := findRole(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id, row); err != nil {
		return err
	}
	if row.Code == "SUPER_ADMIN" {
		return ErrBuiltInRole
	}
	if row.Version != version {
		return ErrRoleVersion
	}
	return nil
}

func findRole(tx *gorm.DB, id int64, row *Role) error {
	err := tx.Table("sys_role").Where("id = ?", id).Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrRoleNotFound
	}
	return err
}

func (r Roles) Create(ctx context.Context, account auth.Account, requestID string, input Role) (Role, error) {
	var row Role
	start := time.Now()
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, RoleCreate); err != nil {
			return err
		}
		insert := tx.Raw(`INSERT INTO sys_role (code, name, status, disallow_console)
			VALUES (?, ?, ?, ?) ON CONFLICT (code) DO NOTHING RETURNING *`,
			input.Code, input.Name, input.Status, input.DisallowConsole).Scan(&row)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 {
			return ErrRoleCode
		}
		return auditWrite(tx, requestID, account.ID, RoleCreate, "ROLE", row.ID, start)
	})
	return row, err
}
