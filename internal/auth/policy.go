package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"gorm.io/gorm"
	"zelior/internal/requestlog"
)

var ErrForbidden = errors.New("operation forbidden")

type grantedRole struct {
	ID       int64
	Code     string
	HasGrant bool
}

func CheckAccount(tx *gorm.DB, account Account) error {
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

// Authorize checks registered permissions on active roles in the caller's transaction.
func Authorize(tx *gorm.DB, account Account, operation string) error {
	defer requestlog.Record(tx.Statement.Context, requestlog.Authorization, time.Now())
	if err := CheckAccount(tx, account); err != nil {
		return err
	}
	var roles []grantedRole
	err := tx.Raw(`
	SELECT r.id, r.code, EXISTS (
		SELECT 1 FROM sys_role_permission rm
		WHERE rm.role_id = r.id AND rm.permission_code = ?
	) AS has_grant
	FROM sys_role r JOIN sys_user_role ur ON ur.role_id = r.id
	WHERE ur.user_id = ? AND r.status = 'ENABLED' AND NOT r.disallow_console`, operation, account.ID).Scan(&roles).Error
	if err != nil {
		return err
	}
	return enforceGrants(roles, operation)
}

func enforceGrants(roles []grantedRole, operation string) error {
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
		if role.Code == "SUPER_ADMIN" || (role.HasGrant && Assignable(operation)) {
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
