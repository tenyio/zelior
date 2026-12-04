package requestlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDatabaseLoggerRecordsTimingWithoutFormattingSQL(t *testing.T) {
	ctx, timings := WithTimings(context.Background())
	dbLogger := DatabaseLogger().LogMode(logger.Info)
	sql := func() (string, int64) {
		t.Fatal("SQL formatter should never be evaluated")
		return "", 0
	}
	dbLogger.Trace(ctx, time.Now().Add(-5*time.Millisecond), sql, nil)
	dbLogger.Trace(ctx, time.Now().Add(-10*time.Millisecond), sql, gorm.ErrRecordNotFound)
	dbLogger.Trace(ctx, time.Now().Add(-20*time.Millisecond), sql, errors.New("database failure"))
	dbLogger.Trace(context.Background(), time.Now(), sql, nil)

	fields := make(map[string]int64)
	for _, attr := range timings.Attributes() {
		fields[attr.Key] = attr.Value.Int64()
	}
	if fields["db_statements"] != 3 || fields["db_errors"] != 1 ||
		fields["db_duration_ms"] < 35 || fields["db_max_ms"] < 20 {
		t.Fatalf("unexpected database timing: %v", fields)
	}
}
