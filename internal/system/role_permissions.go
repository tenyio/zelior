package system

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const RoleGrant = "system:role:grant"

var ErrPermissionCode = errors.New("unknown, reserved or duplicate permission")

type PermissionOption struct {
	auth.Permission
	Assigned  bool `json:"assigned"`
	Grantable bool `json:"grantable"`
}

type RolePermissionSelection struct {
	OutsideScope    bool               `json:"outside_scope,omitempty"`
	DisallowConsole bool               `json:"disallow_console"`
	Version         int64              `json:"version"`
	Permissions     []PermissionOption `json:"permissions"`
}

func roleCodes(tx *gorm.DB, id int64) ([]string, error) {
	var codes []string
	err := tx.Table("sys_role_permission").Where("role_id = ?", id).Pluck("permission_code", &codes).Error
	return codes, err
}

func (r Roles) PermissionSelection(ctx context.Context, account auth.Account, id int64) (RolePermissionSelection, error) {
	var selection RolePermissionSelection
	err := readAuthorized(r.DB, ctx, account, RoleGrant, func(tx *gorm.DB) error {
		var role Role
		if err := findRole(tx, id, &role); err != nil {
			return err
		}
		if role.Code == "SUPER_ADMIN" {
			return ErrBuiltInRole
		}
		codes, err := roleCodes(tx, id)
		if err != nil {
			return err
		}
		access, err := auth.EffectiveAccess(tx, account.ID)
		if err != nil {
			return err
		}
		selection.OutsideScope = !access.IsSuperAdmin && slices.ContainsFunc(codes, func(code string) bool { return !slices.Contains(access.Permissions, code) })
		selection.Version = role.Version
		selection.DisallowConsole = role.DisallowConsole
		for _, p := range auth.Permissions() {
			selection.Permissions = append(selection.Permissions, PermissionOption{
				Permission: p, Assigned: slices.Contains(codes, p.Code),
				Grantable: !p.SuperAdminOnly && slices.Contains(access.Permissions, p.Code),
			})
		}
		return nil
	})
	return selection, err
}

func (r Roles) ReplacePermissions(ctx context.Context, account auth.Account, requestID string, id, version int64, codes []string, disallow *bool) (Role, error) {
	var role Role
	start := time.Now()
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockRoleForWrite(tx, account, RoleGrant, id, version, &role); err != nil {
			return err
		}
		seen := make(map[string]bool, len(codes))
		for _, code := range codes {
			if seen[code] || !auth.Assignable(code) {
				return ErrPermissionCode
			}
			seen[code] = true
		}
		current, err := roleCodes(tx, id)
		if err != nil {
			return err
		}
		added, removed := associationChanges(current, codes)
		restricted := role.DisallowConsole
		if disallow != nil {
			restricted = *disallow
		}
		if len(added) == 0 && len(removed) == 0 && restricted == role.DisallowConsole {
			return nil
		}
		// Reopening activates retained grants, including those from other grantors.
		check := added
		if role.DisallowConsole && !restricted {
			check = codes
		}
		if err := checkGrants(tx, account, check); err != nil {
			return err
		}
		if len(removed) > 0 {
			if err := tx.Exec("DELETE FROM sys_role_permission WHERE role_id=? AND permission_code IN ?", id, removed).Error; err != nil {
				return err
			}
		}
		if len(added) > 0 {
			links := make([]map[string]any, 0, len(added))
			for _, code := range added {
				links = append(links, map[string]any{"role_id": id, "permission_code": code})
			}
			if err := tx.Table("sys_role_permission").Create(links).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec("UPDATE sys_role SET disallow_console=?, version=version+1, updated_at=now() WHERE id=?", restricted, id).Error; err != nil {
			return err
		}
		if err := findRole(tx, id, &role); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, RoleGrant, "ROLE", id, start)
	})
	return role, err
}

func checkRoleGrants(tx *gorm.DB, account auth.Account, roleID int64) error {
	codes, err := roleCodes(tx, roleID)
	if err != nil {
		return err
	}
	return checkGrants(tx, account, codes)
}

func checkGrants(tx *gorm.DB, account auth.Account, codes []string) error {
	for _, code := range codes {
		if !auth.Assignable(code) {
			return auth.ErrForbidden
		}
		if err := auth.Authorize(tx, account, code); err != nil {
			return err
		}
	}
	return nil
}
