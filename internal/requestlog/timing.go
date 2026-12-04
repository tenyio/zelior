package requestlog

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type Stage int

const (
	IngressLimit Stage = iota
	LoginLimit
	Authentication
	UserLimit
	Authorization
	Handler
	stageCount
)

var stageFields = [stageCount]string{
	IngressLimit:   "ingress_limit_ms",
	LoginLimit:     "login_limit_ms",
	Authentication: "authentication_ms",
	UserLimit:      "user_limit_ms",
	Authorization:  "authorization_ms",
	Handler:        "handler_ms",
}

type timingKey struct{}

type Timings struct {
	mu            sync.Mutex
	stages        [stageCount]time.Duration
	stageRecorded [stageCount]bool
	statements    int
	dbErrors      int
	dbDuration    time.Duration
	dbMax         time.Duration
}

func WithTimings(ctx context.Context) (context.Context, *Timings) {
	timings := new(Timings)
	return context.WithValue(ctx, timingKey{}, timings), timings
}

func Record(ctx context.Context, stage Stage, start time.Time) {
	timings, ok := ctx.Value(timingKey{}).(*Timings)
	if !ok {
		return
	}
	elapsed := time.Since(start)
	timings.mu.Lock()
	timings.stages[stage] += elapsed
	timings.stageRecorded[stage] = true
	timings.mu.Unlock()
}

func (t *Timings) Attributes() []slog.Attr {
	t.mu.Lock()
	defer t.mu.Unlock()
	var attrs []slog.Attr
	if t.statements > 0 {
		attrs = append(attrs,
			slog.Int("db_statements", t.statements),
			slog.Int64("db_duration_ms", t.dbDuration.Milliseconds()),
			slog.Int64("db_max_ms", t.dbMax.Milliseconds()),
			slog.Int("db_errors", t.dbErrors),
		)
	}
	var stages []slog.Attr
	for stage, field := range stageFields {
		if t.stageRecorded[stage] {
			stages = append(stages, slog.Int64(field, t.stages[stage].Milliseconds()))
		}
	}
	if len(stages) > 0 {
		attrs = append(attrs, slog.Attr{Key: "stages", Value: slog.GroupValue(stages...)})
	}
	return attrs
}
