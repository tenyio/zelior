package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const RoleGrant = "system:role:grant"

var (
	ErrMenuNotFound = errors.New("menu not found")
	ErrDisabledMenu = errors.New("menu is not enabled")
)

type RoleMenuOption struct {
	ID             int64   `json:"id,string"`
	ParentID       *int64  `json:"parent_id,string"`
	Title          string  `json:"title"`
	Kind           string  `json:"kind"`
	PermissionCode *string `json:"permission_code"`
	Enabled        bool    `json:"enabled"`
	Assigned       bool    `json:"assigned"`
	Grantable      bool    `json:"grantable"`
}

type RoleMenuSelection struct {
	Version int64            `json:"version"`
	Menus   []RoleMenuOption `json:"menus"`
}

func (r Roles) MenuSelection(ctx context.Context, account auth.Account, id int64) (RoleMenuSelection, error) {
	selection := RoleMenuSelection{Menus: make([]RoleMenuOption, 0)}
	err := readAuthorized(r.DB, ctx, account, RoleGrant, func(tx *gorm.DB) error {
		var role Role
		if err := findRole(tx, id, &role); err != nil {
			return err
		}
		if role.Code == "SUPER_ADMIN" {
			return ErrBuiltInRole
		}
		selection.Version = role.Version
		return tx.Raw(auth.EnabledMenusCTE+`,
			actor_roles AS (
				SELECT r.id, r.code FROM sys_role r JOIN sys_user_role ur ON ur.role_id = r.id
				WHERE ur.user_id = ? AND r.status = 'ENABLED'
			),
			actor_menus AS (
				SELECT rm.menu_id FROM sys_role_menu rm JOIN actor_roles ar ON ar.id = rm.role_id
			)
			SELECT m.id, m.parent_id, m.title, m.kind, m.permission_code,
				e.id IS NOT NULL AS enabled, rm.menu_id IS NOT NULL AS assigned,
				e.id IS NOT NULL AND ((m.permission_code IS NULL AND m.open_mode = 'INTERNAL')
					OR EXISTS (SELECT 1 FROM actor_roles WHERE code = 'SUPER_ADMIN')
					OR EXISTS (SELECT 1 FROM actor_menus WHERE menu_id = m.id)) AS grantable
			FROM sys_menu m LEFT JOIN enabled_menu e ON e.id = m.id
			LEFT JOIN sys_role_menu rm ON rm.menu_id = m.id AND rm.role_id = ?
			WHERE e.id IS NOT NULL OR rm.menu_id IS NOT NULL
			ORDER BY m.sort_order, m.id`, account.ID, id).Scan(&selection.Menus).Error
	})
	return selection, err
}

func (r Roles) ReplaceMenus(ctx context.Context, account auth.Account, requestID string, id, version int64, menuIDs []int64) (Role, error) {
	var role Role
	start := time.Now()
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockRoleForWrite(tx, account, RoleGrant, id, version, &role); err != nil {
			return err
		}
		var current []int64
		if err := tx.Table("sys_role_menu").Where("role_id = ?", id).Pluck("menu_id", &current).Error; err != nil {
			return err
		}
		added, removed := associationChanges(current, menuIDs)
		if len(added) == 0 && len(removed) == 0 {
			return nil
		}
		if len(added) > 0 {
			if err := checkMenuGrants(tx, account, added); err != nil {
				return err
			}
			links := make([]map[string]any, 0, len(added))
			for _, menuID := range added {
				links = append(links, map[string]any{"role_id": id, "menu_id": menuID})
			}
			if err := tx.Table("sys_role_menu").Create(links).Error; err != nil {
				return err
			}
		}
		if len(removed) > 0 {
			if err := tx.Exec(`DELETE FROM sys_role_menu WHERE role_id = ? AND menu_id IN ?`, id, removed).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`UPDATE sys_role SET version = version + 1, updated_at = now() WHERE id = ?`, id).Error; err != nil {
			return err
		}
		if err := findRole(tx, id, &role); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, RoleGrant, "ROLE", id, start)
	})
	return role, err
}

func checkRoleMenuGrants(tx *gorm.DB, account auth.Account, roleID int64) error {
	var ids []int64
	if err := tx.Raw(auth.EnabledMenusCTE+`
		SELECT m.id FROM sys_menu m JOIN enabled_menu e ON e.id = m.id
		JOIN sys_role_menu rm ON rm.menu_id = m.id
		WHERE rm.role_id = ? AND (m.permission_code IS NOT NULL OR m.open_mode <> 'INTERNAL')`, roleID).Scan(&ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return checkMenuGrants(tx, account, ids)
}

func checkMenuGrants(tx *gorm.DB, account auth.Account, ids []int64) error {
	var menus []struct {
		ID             int64
		Enabled        bool
		OpenMode       string
		PermissionCode *string
	}
	if err := tx.Raw(auth.EnabledMenusCTE+`
		SELECT m.id, m.open_mode, m.permission_code, e.id IS NOT NULL AS enabled
		FROM sys_menu m LEFT JOIN enabled_menu e ON e.id = m.id WHERE m.id IN ?`, ids).Scan(&menus).Error; err != nil {
		return err
	}
	if len(menus) != len(ids) {
		return ErrMenuNotFound
	}
	var externalIDs []int64
	for _, menu := range menus {
		if !menu.Enabled {
			return ErrDisabledMenu
		}
		if menu.PermissionCode != nil {
			if err := auth.Authorize(tx, account, *menu.PermissionCode); err != nil {
				return err
			}
		} else if menu.OpenMode != "INTERNAL" {
			externalIDs = append(externalIDs, menu.ID)
		}
	}
	if len(externalIDs) > 0 {
		var allowed bool
		if err := tx.Raw(`WITH actor_roles AS (
			SELECT r.id, r.code FROM sys_role r JOIN sys_user_role ur ON ur.role_id = r.id
			WHERE ur.user_id = ? AND r.status = 'ENABLED'
		)
		SELECT EXISTS (SELECT 1 FROM actor_roles WHERE code = 'SUPER_ADMIN')
			OR (SELECT COUNT(DISTINCT rm.menu_id) FROM sys_role_menu rm
			    JOIN actor_roles r ON r.id = rm.role_id WHERE rm.menu_id IN ?) = ?`,
			account.ID, externalIDs, len(externalIDs)).Row().Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return auth.ErrForbidden
		}
	}
	return nil
}
