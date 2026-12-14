package httpapi

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// Measure the in-process HTTP handler with real database and session I/O.
// Use a fixed iteration count for comparable tail samples across builds.
func BenchmarkAuthorizedUserList(b *testing.B) {
	f, _ := newAdminFixture(b)
	operator := f.loginOperator(b)
	request := f.requester(b)
	const path = "/api/v1/users?page_size=1"
	request(http.MethodGet, path, nil, operator, http.StatusOK)
	samples := make([]time.Duration, 0, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		request(http.MethodGet, path, nil, operator, http.StatusOK)
		samples = append(samples, time.Since(start))
	}
	b.StopTimer()
	slices.Sort(samples)
	for name, p := range map[string]int{"p50": 50, "p95": 95, "p99": 99} {
		b.ReportMetric(float64(samples[(len(samples)*p-1)/100].Microseconds()), name+"-us")
	}
}
