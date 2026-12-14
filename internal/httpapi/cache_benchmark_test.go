package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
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
	if err := f.db.Callback().Query().Before("gorm:query").Register("benchmark:count", func(*gorm.DB) { queries.Add(1) }); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"postgres", "memory", "redis"} {
		for _, key := range []string{"ui.app_name", "ui.default_page_size", "sys_yes_no", "sys_email_domain", "sys_user_location"} {
			for _, workers := range []int{1, 32, 128} {
				b.Run(fmt.Sprintf("%s/%s/%d", mode, key, workers), func(b *testing.B) {
					ctx := b.Context()
					backend := cache.Backend{}
					if mode == "redis" {
						backend = cache.Backend{Redis: f.client, Prefix: fmt.Sprintf("%s:%d:%d", f.prefix, workers, b.N)}
					}
					p, d := system.NewParameters(ctx, f.db, backend), system.NewDictionaries(ctx, f.db, backend)
					read := func() (any, error) {
						if mode == "postgres" {
							return benchmarkDirect(ctx, f.db, key)
						}
						if strings.HasPrefix(key, "ui.") {
							v, _, err := p.Value(ctx, key)
							return v, err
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
		var row system.Parameter
		err := db.Table("sys_parameter").Select("value", "value_type").Where("key = ?", key).Take(&row).Error
		return row.Value, err
	}
	rows := []system.DictionaryOption{}
	err := db.Transaction(func(tx *gorm.DB) error {
		var kind system.DictionaryType
		if err := tx.Table("sys_dict_type").Where("code = ? AND status = 'ENABLED'", key).Take(&kind).Error; err != nil {
			return err
		}
		return tx.Table("sys_dict_item").Select("value, label").Where("type_id = ? AND status = 'ENABLED'", kind.ID).Order("sort_order, id").Find(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, err
}
