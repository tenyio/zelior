package monitor

import (
	"context"
	"log/slog"
	"time"

	"zelior/internal/core/cache"
)

// LogCacheStats emits cumulative, low-cardinality counters only when changed.
// Keep operational metrics out of public response schemas and request logs.
func LogCacheStats(ctx context.Context, log *slog.Logger, sources map[string]func() cache.Stats) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	last := make(map[string]cache.Stats, len(sources))
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for namespace, read := range sources {
				next := read()
				if next != last[namespace] {
					log.Info("business cache counters", "namespace", namespace, "stats", next)
					last[namespace] = next
				}
			}
		}
	}
}
