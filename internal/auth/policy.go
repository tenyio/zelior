package auth

import (
	"errors"
	"strconv"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"gorm.io/gorm"
)

var ErrForbidden = errors.New("operation forbidden")

// EnabledMenusCTE selects nodes whose entire menu path is enabled.
const EnabledMenusCTE = `WITH RECURSIVE enabled_menu(id, permission_code) AS (
	SELECT id, permission_code FROM sys_menu WHERE parent_id IS NULL AND status = 'ENABLED'
	UNION ALL
	SELECT child.id, child.permission_code FROM sys_menu child
	JOIN enabled_menu parent ON child.parent_id = parent.id WHERE child.status = 'ENABLED'
)`

// RolePermissions returns menu permissions that take effect when the role is enabled.
func RolePermissions(tx *gorm.DB, roleID int64) ([]string, error) {
	var permissions []string
	err := tx.Raw(EnabledMenusCTE+`
		SELECT m.permission_code FROM sys_role_menu rm JOIN enabled_menu m ON m.id = rm.menu_id
		WHERE rm.role_id = ? AND m.permission_code IS NOT NULL`, roleID).Scan(&permissions).Error
	return permissions, err
}

type grantedRole struct {
	ID       int64
	Code     string
	HasGrant bool
}

func checkAccount(tx *gorm.DB, account Account) error {
	var actor Account
	err := tx.Table("sys_user").Select("id", "status", "session_version").Take(&actor, account.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSession
	}
	if err != nil {
		return err
	}
	if actor.Status != "ENABLED" || actor.SessionVersion != account.SessionVersion {
		return ErrSession
	}
	return nil
}

// Authorize checks active role and menu grants in the caller's transaction.
func Authorize(tx *gorm.DB, account Account, operation string) error {
	if err := checkAccount(tx, account); err != nil {
		return err
	}
	var roles []grantedRole
	err := tx.Raw(EnabledMenusCTE+`
	SELECT r.id, r.code, EXISTS (
		SELECT 1 FROM sys_role_menu rm JOIN enabled_menu m ON m.id = rm.menu_id
		WHERE rm.role_id = r.id AND m.permission_code = ?
	) AS has_grant
	FROM sys_role r JOIN sys_user_role ur ON ur.role_id = r.id
	WHERE ur.user_id = ? AND r.status = 'ENABLED'`, operation, account.ID).Scan(&roles).Error
	if err != nil {
		return err
	}
	policy, err := model.NewModelFromString(`[request_definition]
r = role, op
[policy_definition]
p = role, op
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.role == p.role && r.op == p.op`)
	if err != nil {
		return err
	}
	enforcer, err := casbin.NewEnforcer(policy)
	if err != nil {
		return err
	}
	for _, role := range roles {
		if role.HasGrant || role.Code == "SUPER_ADMIN" {
			if _, err := enforcer.AddPolicy(strconv.FormatInt(role.ID, 10), operation); err != nil {
				return err
			}
		}
	}
	for _, role := range roles {
		allowed, err := enforcer.Enforce(strconv.FormatInt(role.ID, 10), operation)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return ErrForbidden
}
