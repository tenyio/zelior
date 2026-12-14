package monitor

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"zelior/internal/core/cache"
)

func TestCacheCountersOnlyLogChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var out bytes.Buffer
		log := slog.New(slog.NewJSONHandler(&out, nil))
		go LogCacheStats(ctx, log, map[string]func() cache.Stats{
			"dict":      func() cache.Stats { return cache.Stats{Hits: 5} },
			"parameter": func() cache.Stats { return cache.Stats{} },
		})
		time.Sleep(11 * time.Minute)
		synctest.Wait()
		if s := out.String(); strings.Count(s, "business cache counters") != 1 || !strings.Contains(s, `"hits":5`) || strings.Contains(s, "parameter") {
			t.Fatal(s)
		}
	})
}
