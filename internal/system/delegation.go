package system

import (
	"gorm.io/gorm"
	"zelior/internal/auth"
)

// Compare all configured target grants (including dormant ones) with the
// actor's effective permissions. Call in the authorized snapshot, or after
// acquiring the exclusive policy lock on writes. Built-in protections remain
// separate so callers keep their existing error codes.
func outsideScope(tx *gorm.DB, actor auth.Account, users bool, ids []int64) (map[int64]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	access, err := auth.EffectiveAccess(tx, actor.ID)
	if err != nil || access.IsSuperAdmin {
		return nil, err
	}
	query := tx.Table("sys_role_permission AS p")
	field := "p.role_id"
	if users {
		query = query.Joins("JOIN sys_user_role AS ur ON ur.role_id=p.role_id")
		field = "ur.user_id"
	}
	if len(access.Permissions) > 0 {
		query = query.Where("p.permission_code NOT IN ?", access.Permissions)
	}
	var denied []int64
	if err := query.Where(field+" IN ?", ids).Distinct().Pluck(field, &denied).Error; err != nil {
		return nil, err
	}
	result := make(map[int64]bool, len(denied))
	for _, id := range denied {
		result[id] = true
	}
	return result, nil
}

func checkScope(tx *gorm.DB, actor auth.Account, users bool, ids ...int64) error {
	denied, err := outsideScope(tx, actor, users, ids)
	if err != nil {
		return err
	}
	if len(denied) > 0 {
		return auth.ErrForbidden
	}
	return nil
}
