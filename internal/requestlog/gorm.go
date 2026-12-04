package requestlog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type databaseLogger struct {
	logger.Interface
}

func DatabaseLogger() logger.Interface {
	return databaseLogger{Interface: logger.Default.LogMode(logger.Silent)}
}

func (l databaseLogger) LogMode(logger.LogLevel) logger.Interface {
	return l
}

// Trace observes the duration without evaluating GORM's SQL formatter.
func (l databaseLogger) Trace(ctx context.Context, start time.Time, _ func() (string, int64), err error) {
	timings, ok := ctx.Value(timingKey{}).(*Timings)
	if !ok {
		return
	}
	elapsed := time.Since(start)
	timings.mu.Lock()
	timings.statements++
	timings.dbDuration += elapsed
	timings.dbMax = max(timings.dbMax, elapsed)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && !errors.Is(err, sql.ErrNoRows) {
		timings.dbErrors++
	}
	timings.mu.Unlock()
}
