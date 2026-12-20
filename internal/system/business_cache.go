package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/core/cache"
)

// Spread expirations of entries loaded together during startup.
const businessCacheJitter = 3 * time.Second

// The query projects id and key. Paginate on a fresh statement each time so
// later pages cannot inherit earlier cursor predicates or result limits.
func warmBusinessCache(ctx context.Context, query *gorm.DB, missing error, read func(context.Context, string) error) error {
	return cache.Warm(ctx, func(ctx context.Context, cursor int64) ([]cache.WarmKey, error) {
		var keys []cache.WarmKey
		err := query.WithContext(ctx).Where("id > ?", cursor).Order("id").Limit(100).Find(&keys).Error
		return keys, err
	}, func(ctx context.Context, key string) error {
		err := read(ctx, key)
		if errors.Is(err, missing) {
			return nil
		}
		return err
	})
}
