package cache

import (
	"context"
	"errors"
	"time"
)

const (
	defaultTTL             = 30 * time.Second
	defaultCleanupInterval = time.Minute
	loadTimeout            = 3 * time.Second
)

// Warm loads source keys in bounded batches through the normal cache read path.
func Warm(ctx context.Context, next func(context.Context, int64) ([]WarmKey, error), read func(context.Context, string) error) error {
	var cursor int64
	var failures error
	for ctx.Err() == nil {
		keys, err := next(ctx, cursor)
		if err != nil || len(keys) == 0 {
			return errors.Join(failures, err)
		}
		for _, key := range keys {
			if err := ctx.Err(); err != nil {
				return errors.Join(failures, err)
			}
			if key.ID <= cursor {
				return errors.New("cache warmup keys are not ordered by ID")
			}
			cursor = key.ID
			if err := read(ctx, key.Key); err != nil && failures == nil {
				failures = err
			}
		}
	}
	return errors.Join(failures, ctx.Err())
}

type WarmKey struct {
	ID  int64
	Key string
}
