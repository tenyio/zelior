package system

import (
	"context"
	"maps"
	"slices"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

// Authorize against the original policy, even when the batch changes the actor's own roles.
// Lock targets in a deterministic order. Each mutation audits inside this transaction.
func batchWrite(ctx context.Context, db *gorm.DB, actor auth.Account, operation string, versions map[int64]int64, apply func(tx *gorm.DB, id, version int64) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lock := lockPolicyShared
		switch operation {
		case UserUpdate, UserDelete, RoleUpdate, RoleDelete:
			lock = lockPolicy
		}
		if err := lock(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, actor, operation); err != nil {
			return err
		}
		ids := slices.Sorted(maps.Keys(versions))
		switch operation {
		case UserUpdate, UserDelete, RoleUpdate, RoleDelete:
			if err := checkScope(tx, actor, operation == UserUpdate || operation == UserDelete, ids...); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if err := apply(tx, id, versions[id]); err != nil {
				return err
			}
		}
		return nil
	})
}
