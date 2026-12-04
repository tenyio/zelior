package system

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zelior/internal/monitor"
)

const (
	cacheParameter = "parameter"
	cacheDict      = "dict"
	cachePending   = "sys_business_cache_pending"
)

type cacheChange struct {
	Kind string
	Key  string
}

func ReadCacheQueue(ctx context.Context, db *gorm.DB) (monitor.CacheQueue, error) {
	var queue monitor.CacheQueue
	err := db.WithContext(ctx).Table(cachePending).
		Select(`count(*) FILTER (WHERE kind = ?) AS parameters,
			count(*) FILTER (WHERE kind = ?) AS dictionaries,
			count(*) FILTER (WHERE retry_at > statement_timestamp()) AS waiting_retry`, cacheParameter, cacheDict).
		Scan(&queue).Error
	return queue, err
}

func enqueueCache(tx *gorm.DB, kind, key string) error {
	return tx.Exec(`INSERT INTO sys_business_cache_pending (kind, key)
		VALUES (?, ?) ON CONFLICT (kind, key) DO UPDATE SET retry_at = now()`, kind, key).Error
}

type cacheApply func(context.Context, *gorm.DB, string) error

func syncCacheChange(ctx context.Context, db *gorm.DB, kind, key string, apply cacheApply) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_, _ = processCacheChange(ctx, db, func(tx *gorm.DB) *gorm.DB {
		return tx.Where("kind = ? AND key = ?", kind, key)
	}, func(tx *gorm.DB, change cacheChange) error {
		return apply(ctx, tx, change.Key)
	})
}

// Serialize publication for a key. A concurrent source transaction must also
// upsert this row before commit, so publication sees a committed snapshot.
func processCacheChange(ctx context.Context, db *gorm.DB, filter func(*gorm.DB) *gorm.DB, apply func(*gorm.DB, cacheChange) error) (bool, error) {
	var change cacheChange
	var applyErr error
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := filter(tx.Table(cachePending)).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order("retry_at, kind, key").Limit(1).Find(&change)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		target := tx.Table(cachePending).Where("kind = ? AND key = ?", change.Kind, change.Key)
		if applyErr = apply(tx, change); applyErr != nil {
			return target.Update("retry_at", gorm.Expr("now() + interval '5 seconds'")).Error
		}
		return target.Delete(&cacheChange{}).Error
	})
	if err != nil {
		return false, err
	}
	return change.Key != "", applyErr
}

type CacheSync struct {
	Parameters   Parameters
	Dictionaries Dictionaries
}

func (s CacheSync) Drain(ctx context.Context) error {
	for range 64 {
		attempt, cancel := context.WithTimeout(ctx, time.Second)
		found, err := processCacheChange(attempt, s.Parameters.DB, func(tx *gorm.DB) *gorm.DB {
			return tx.Where("retry_at <= now()")
		}, func(tx *gorm.DB, change cacheChange) error {
			switch change.Kind {
			case cacheParameter:
				return s.Parameters.publishCache(attempt, tx, change.Key)
			case cacheDict:
				return s.Dictionaries.publishCache(attempt, tx, change.Key)
			default:
				return fmt.Errorf("unknown business cache category")
			}
		})
		cancel()
		if err != nil || !found {
			return err
		}
	}
	return nil
}

// Run drains pending cache changes when the database and Redis are ready.
// report receives each completed cycle and whether it could attempt a drain.
func (s CacheSync) Run(ctx context.Context, log *slog.Logger, ready func(context.Context) error, report func(startedAt time.Time, ready bool, err error)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	paused := false
	for ctx.Err() == nil {
		startedAt := time.Now()
		probe, cancel := context.WithTimeout(ctx, time.Second)
		readyErr := ready(probe)
		cancel()
		var drainErr error
		if readyErr != nil {
			if !paused {
				log.Warn("business cache synchronization paused", "reason", readyErr)
				paused = true
			}
		} else {
			if paused {
				log.Info("business cache synchronization resumed")
				paused = false
			}
			drainErr = s.Drain(ctx)
			if drainErr != nil && ctx.Err() == nil {
				log.Warn("business cache synchronization pending", "error", drainErr)
			}
		}
		if report != nil && ctx.Err() == nil {
			report(startedAt, readyErr == nil, drainErr)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
