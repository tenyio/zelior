package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const UserGrant = "system:user:grant"

var (
	ErrDisabledRole = errors.New("disabled role cannot be assigned")
	ErrAdminRoles   = errors.New("super administrator roles cannot be changed")
)

type UserRoleOption struct {
	ID       int64  `json:"id,string"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Assigned bool   `json:"assigned"`
}

type UserRoleSelection struct {
	Version int64            `json:"version"`
	Roles   []UserRoleOption `json:"roles"`
}

func (u Users) RoleSelection(ctx context.Context, account auth.Account, id int64) (UserRoleSelection, error) {
	selection := UserRoleSelection{Roles: make([]UserRoleOption, 0)}
	err := readAuthorized(u.DB, ctx, account, UserGrant, func(tx *gorm.DB) error {
		var user User
		if err := findUser(tx, id, &user); err != nil {
			return err
		}
		if user.IsSuperAdmin {
			return ErrAdminRoles
		}
		adminErr := protectAdministrator(tx, account.ID, id, false)
		if adminErr != nil && !errors.Is(adminErr, auth.ErrForbidden) {
			return adminErr
		}
		selection.Version = user.Version
		return tx.Raw(`SELECT r.id, r.code, r.name, r.status, ur.role_id IS NOT NULL AS assigned
			FROM sys_role r LEFT JOIN sys_user_role ur ON ur.role_id = r.id AND ur.user_id = ?
			WHERE (? OR r.code <> 'SUPER_ADMIN') AND (r.status = 'ENABLED' OR ur.role_id IS NOT NULL)
			ORDER BY r.id`, id, adminErr == nil).Scan(&selection.Roles).Error
	})
	return selection, err
}

func (u Users) ReplaceRoles(ctx context.Context, account auth.Account, requestID string, id, version int64, roleIDs []int64) (User, error) {
	var user User
	start := time.Now()
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserForWrite(tx, account, UserGrant, id, &user); err != nil {
			return err
		}
		if user.IsSuperAdmin {
			return ErrAdminRoles
		}
		if user.Version != version {
			return ErrUserVersion
		}

		var current []int64
		if err := tx.Table("sys_user_role").Where("user_id = ?", id).Pluck("role_id", &current).Error; err != nil {
			return err
		}
		added, removed := associationChanges(current, roleIDs)
		if len(added) == 0 && len(removed) == 0 {
			return nil
		}
		links := make([]map[string]any, 0, len(added))
		for _, roleID := range added {
			if err := checkRoleGrant(tx, account, id, roleID); err != nil {
				return err
			}
			links = append(links, map[string]any{"user_id": id, "role_id": roleID})
		}
		if len(removed) != 0 {
			if err := tx.Exec(`DELETE FROM sys_user_role WHERE user_id = ? AND role_id IN ?`, id, removed).Error; err != nil {
				return err
			}
		}
		if len(links) != 0 {
			if err := tx.Table("sys_user_role").Create(links).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`UPDATE sys_user SET version = version + 1, updated_at = now() WHERE id = ?`, id).Error; err != nil {
			return err
		}
		if err := findUser(tx, id, &user); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, UserGrant, "USER", id, start)
	})
	return user, err
}

func checkRoleGrant(tx *gorm.DB, account auth.Account, userID, roleID int64) error {
	var role Role
	if err := findRole(tx, roleID, &role); err != nil {
		return err
	}
	if role.Status != "ENABLED" {
		return ErrDisabledRole
	}
	if role.Code == "SUPER_ADMIN" {
		return protectAdministrator(tx, account.ID, userID, false)
	}
	permissions, err := auth.RolePermissions(tx, roleID)
	if err != nil {
		return err
	}
	for _, permission := range permissions {
		if err := auth.Authorize(tx, account, permission); err != nil {
			return err
		}
	}
	var externalIDs []int64
	if err := tx.Raw(auth.EnabledMenusCTE+`
		SELECT m.id FROM sys_menu m JOIN enabled_menu e ON e.id = m.id
		JOIN sys_role_menu rm ON rm.menu_id = m.id
		WHERE rm.role_id = ? AND m.open_mode <> 'INTERNAL' AND m.permission_code IS NULL`, roleID).Scan(&externalIDs).Error; err != nil {
		return err
	}
	if len(externalIDs) > 0 {
		return checkMenuGrants(tx, account, externalIDs)
	}
	return nil
}
