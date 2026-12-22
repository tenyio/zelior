package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"zelior/internal/core/cache"
	"zelior/internal/system"
)

// Run with -benchtime=256x. One cold wave followed by warm reads.
// Count GORM SELECTs, excluding BEGIN/COMMIT and fixture setup.
func BenchmarkBusinessCache(b *testing.B) {
	f := newIntegrationFixture(b)
	pool, err := f.db.DB()
	if err != nil {
		b.Fatal(err)
	}
	pool.SetMaxOpenConns(24)
	pool.SetMaxIdleConns(24)
	var queries atomic.Int64
	count := func(*gorm.DB) { queries.Add(1) }
	if err := f.db.Callback().Query().Before("gorm:query").Register("benchmark:count", count); err != nil {
		b.Fatal(err)
	}
	// Raw(...).Row() for grouped settings uses a different GORM callback from Find.
	if err := f.db.Callback().Row().Before("gorm:row").Register("benchmark:count", count); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"postgres", "memory", "redis"} {
		for _, key := range []string{"ui.app_name", "ui.default_page_size", "sys_yes_no", "sys_email_domain", "sys_user_location"} {
			for _, workers := range []int{1, 32, 128} {
				b.Run(fmt.Sprintf("%s/%s/%d", mode, key, workers), func(b *testing.B) {
					ctx := b.Context()
					backend := cache.Backend{}
					if mode == "redis" {
						// The two UI fields share one document. Every sample must start cold.
						backend = cache.Backend{Redis: f.client, Prefix: f.prefix + ":" + rand.Text()}
					}
					settings := system.NewSettingsService(ctx, f.db, backend)
					d := system.NewDictionaries(ctx, f.db, backend)
					read := func() (any, error) {
						if mode == "postgres" {
							return benchmarkDirect(ctx, f.db, key)
						}
						if strings.HasPrefix(key, "ui.") {
							v, err := settings.Basic(ctx)
							if key == system.UIAppNameKey {
								return v.AppName, err
							}
							return strconv.Itoa(v.DefaultPageSize), err
						}
						return d.Options(ctx, key)
					}
					elapsed := make([]time.Duration, b.N)
					var sample any
					var wg sync.WaitGroup
					start := make(chan struct{})
					queries.Store(0)
					before := f.client.PoolStats()
					b.ReportAllocs()
					for w := 0; w < min(workers, b.N); w++ {
						wg.Go(func() {
							<-start
							for i := w; i < b.N; i += workers {
								t := time.Now()
								v, err := read()
								elapsed[i] = time.Since(t)
								if err != nil {
									b.Error(err)
									return
								}
								if i == 0 {
									sample = v
								}
							}
						})
					}
					b.ResetTimer()
					close(start)
					wg.Wait()
					b.StopTimer()
					if queries.Load() == 0 {
						b.Fatal("no SELECT observed for a cold sample")
					}
					after := f.client.PoolStats()
					b.ReportMetric(float64(after.Hits+after.Misses-before.Hits-before.Misses), "redis-checkouts")
					b.ReportMetric(float64(queries.Load()), "selects")
					slices.Sort(elapsed)
					for _, p := range []int{50, 95, 99} {
						b.ReportMetric(float64(elapsed[(len(elapsed)*p-1)/100].Nanoseconds())/1000, fmt.Sprintf("p%d-us", p))
					}
					data, err := json.Marshal(map[string]any{"data": sample})
					if err != nil {
						b.Fatal(err)
					}
					b.ReportMetric(float64(len(data)), "json-B")
				})
			}
		}
	}
}

func benchmarkDirect(ctx context.Context, db *gorm.DB, key string) (any, error) {
	db = db.WithContext(ctx)
	if strings.HasPrefix(key, "ui.") {
		var raw []byte
		if err := db.Raw("SELECT value FROM sys_config WHERE type=? AND key=?", "console", "basic").Row().Scan(&raw); err != nil {
			return nil, err
		}
		var settings system.UISettings
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, err
		}
		if key == system.UIAppNameKey {
			return settings.AppName, nil
		}
		return strconv.Itoa(settings.DefaultPageSize), nil
	}
	// Match Dictionaries.readOptions: one statement for the type and its items.
	var rows []system.DictionaryOption
	err := db.Raw(`SELECT coalesce(i.value, '') AS value, coalesce(i.label, '') AS label
		FROM sys_dict_type t
		LEFT JOIN sys_dict_item i ON i.type_id = t.id AND i.status = 'ENABLED'
		WHERE t.code = ? AND t.status = 'ENABLED'
		ORDER BY i.sort_order, i.id`, key).Scan(&rows).Error
	if len(rows) == 1 && rows[0].Value == "" {
		rows = rows[:0]
	}
	return rows, err
}
