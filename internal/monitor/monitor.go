package monitor

import (
	"context"
	"database/sql"
	"runtime"
	"sync"
	"time"
)

const Read = "system:monitor:read"

type Monitor struct {
	Version            string
	StartedAt          time.Time
	DB                 *sql.DB
	RedisPing          func(context.Context) error
	CacheJobs          *CacheJobs
	ReadCacheQueue     func(context.Context) (CacheQueue, error)
	ReadCleanupResults func(context.Context) ([]CleanupResult, error)
}

type Snapshot struct {
	Version       string            `json:"version"`
	GoVersion     string            `json:"go_version"`
	StartedAt     time.Time         `json:"started_at"`
	CheckedAt     time.Time         `json:"checked_at"`
	UptimeSeconds int64             `json:"uptime_seconds"`
	Status        string            `json:"status"`
	Memory        Memory            `json:"memory"`
	PostgreSQL    PostgreSQL        `json:"postgresql"`
	Redis         Probe             `json:"redis"`
	CacheJobs     *CacheJobSnapshot `json:"cache_jobs,omitempty"`
	AuditCleanup  []CleanupResult   `json:"audit_cleanup,omitempty"`
}

type CleanupResult struct {
	Name          string     `json:"name,omitempty" gorm:"-"`
	RetentionDays int        `json:"retention_days" gorm:"-"`
	LastRunAt     *time.Time `json:"last_run_at"`
	LastStatus    *JobStatus `json:"last_status"`
	LastDeleted   int64      `json:"last_deleted"`
}

type Memory struct {
	HeapAllocatedBytes uint64 `json:"heap_allocated_bytes"`
	RuntimeBytes       uint64 `json:"runtime_bytes"`
	Goroutines         int    `json:"goroutines"`
}

type Probe struct {
	Available bool  `json:"available"`
	LatencyMS int64 `json:"latency_ms"`
}

type PostgreSQL struct {
	Probe
	OpenConnections    int   `json:"open_connections"`
	InUse              int   `json:"in_use"`
	Idle               int   `json:"idle"`
	MaxOpenConnections int   `json:"max_open_connections"`
	WaitCount          int64 `json:"wait_count"`
	WaitDurationMS     int64 `json:"wait_duration_ms"`
}

func (m Monitor) Snapshot(ctx context.Context) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	cacheJobs := m.CacheJobs.snapshot()
	var cleanupResults []CleanupResult
	var postgres, redis Probe
	var probes sync.WaitGroup
	probes.Go(func() { postgres = measure(ctx, m.DB.PingContext) })
	probes.Go(func() { redis = measure(ctx, m.RedisPing) })
	if m.ReadCleanupResults != nil {
		probes.Go(func() {
			cleanupResults, _ = m.ReadCleanupResults(ctx)
		})
	}
	if cacheJobs != nil && m.ReadCacheQueue != nil {
		probes.Go(func() {
			if queue, err := m.ReadCacheQueue(ctx); err == nil {
				cacheJobs.Queue = &queue
			}
		})
	}
	probes.Wait()

	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	stats := m.DB.Stats()
	now := time.Now()
	status := "HEALTHY"
	if !postgres.Available || !redis.Available {
		status = "DEGRADED"
	}
	return Snapshot{
		Version: m.Version, GoVersion: runtime.Version(), StartedAt: m.StartedAt.UTC(), CheckedAt: now.UTC(),
		UptimeSeconds: int64(now.Sub(m.StartedAt) / time.Second), Status: status,
		Memory: Memory{HeapAllocatedBytes: memory.HeapAlloc, RuntimeBytes: memory.Sys, Goroutines: runtime.NumGoroutine()},
		PostgreSQL: PostgreSQL{
			Probe: postgres, OpenConnections: stats.OpenConnections, InUse: stats.InUse, Idle: stats.Idle,
			MaxOpenConnections: stats.MaxOpenConnections, WaitCount: stats.WaitCount, WaitDurationMS: stats.WaitDuration.Milliseconds(),
		},
		Redis: redis, CacheJobs: cacheJobs, AuditCleanup: cleanupResults,
	}
}

func measure(ctx context.Context, probe func(context.Context) error) Probe {
	start := time.Now()
	err := probe(ctx)
	return Probe{Available: err == nil, LatencyMS: time.Since(start).Milliseconds()}
}
