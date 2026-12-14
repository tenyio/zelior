package cache

import "sync/atomic"

type counters struct {
	hits, misses, loads, shared, errors, duration, rejected, evictions, backend, invalidations atomic.Uint64
}

// Stats is a cumulative process-local snapshot. No user-supplied key labels.
type Stats struct {
	Hits               uint64 `json:"hits"`
	Misses             uint64 `json:"misses"`
	Loads              uint64 `json:"loads"`
	SharedLoads        uint64 `json:"shared_loads"`
	LoadErrors         uint64 `json:"load_errors"`
	LoadDurationNS     uint64 `json:"load_duration_ns"`
	Rejected           uint64 `json:"rejected"`
	Evictions          uint64 `json:"evictions"`
	BackendErrors      uint64 `json:"backend_errors"`
	InvalidationErrors uint64 `json:"invalidation_errors"`
}

func (c *Cache[K, V]) Stats() Stats {
	s := &c.stats
	return Stats{Hits: s.hits.Load(), Misses: s.misses.Load(), Loads: s.loads.Load(), SharedLoads: s.shared.Load(), LoadErrors: s.errors.Load(), LoadDurationNS: s.duration.Load(), Rejected: s.rejected.Load(), Evictions: s.evictions.Load(), BackendErrors: s.backend.Load(), InvalidationErrors: s.invalidations.Load()}
}
