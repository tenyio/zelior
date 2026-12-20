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
	ErrDisabledRole        = errors.New("disabled role cannot be assigned")
	ErrAdminRoles          = errors.New("super administrator roles cannot be changed")
	ErrAdminRoleAssignment = errors.New("the super administrator role is reserved for setup")
)

type UserRoleOption struct {
	Grantable bool   `json:"grantable"`
	ID        int64  `json:"id,string"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Assigned  bool   `json:"assigned"`
}

type UserRoleSelection struct {
	OutsideScope bool             `json:"outside_scope,omitempty"`
	Version      int64            `json:"version"`
	Roles        []UserRoleOption `json:"roles"`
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
		selection.Version = user.Version
		if err := tx.Raw(`SELECT r.id, r.code, r.name, r.status, ur.role_id IS NOT NULL AS assigned
			FROM sys_role r LEFT JOIN sys_user_role ur ON ur.role_id = r.id AND ur.user_id = ?
			WHERE r.code <> 'SUPER_ADMIN' AND (r.status = 'ENABLED' OR ur.role_id IS NOT NULL)
			ORDER BY r.id`, id).Scan(&selection.Roles).Error; err != nil {
			return err
		}
		ids := make([]int64, len(selection.Roles))
		for i, r := range selection.Roles {
			ids[i] = r.ID
		}
		denied, err := outsideScope(tx, account, false, ids)
		if err != nil {
			return err
		}
		for i, r := range selection.Roles {
			if r.Assigned && denied[r.ID] {
				selection.OutsideScope = true
			}
			selection.Roles[i].Grantable = r.Status == "ENABLED" && !denied[r.ID]
		}
		return nil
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
			if err := checkRoleGrant(tx, account, roleID); err != nil {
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

func checkRoleGrant(tx *gorm.DB, account auth.Account, roleID int64) error {
	var role Role
	if err := findRole(tx, roleID, &role); err != nil {
		return err
	}
	if role.Code == "SUPER_ADMIN" {
		return ErrAdminRoleAssignment
	}
	if role.Status != "ENABLED" {
		return ErrDisabledRole
	}
	return checkRoleGrants(tx, account, roleID)
}
