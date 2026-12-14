package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"zelior/internal/monitor"
)

const monitorAPI = "/api/v1/system/monitor"

func TestMonitorAndJobs(t *testing.T) {
	f, token := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	cacheJobs := f.cacheJobs
	request(http.MethodGet, monitorAPI, nil, "", http.StatusUnauthorized)
	request(http.MethodGet, monitorAPI, nil, operator, http.StatusForbidden)
	f.grantCreator(t, monitor.Read)
	monitorResponse := request(http.MethodGet, monitorAPI, nil, operator, http.StatusOK)
	var monitorResult struct{ Data monitor.Snapshot }
	if err := json.Unmarshal(monitorResponse.Body.Bytes(), &monitorResult); err != nil ||
		monitorResult.Data.Status != "HEALTHY" || !monitorResult.Data.PostgreSQL.Available || !monitorResult.Data.Redis.Available ||
		monitorResult.Data.UptimeSeconds < 90 || monitorResult.Data.Version != "test-build" ||
		monitorResult.Data.Memory.HeapAllocatedBytes == 0 || monitorResult.Data.PostgreSQL.OpenConnections < 1 {
		t.Fatalf("unexpected monitor snapshot: %s", monitorResponse.Body)
	}
	if jobs := monitorResult.Data.CacheJobs; jobs == nil || jobs.Warmup != nil {
		t.Fatalf("expected no completed cache jobs at startup: %s", monitorResponse.Body)
	}
	cacheJobs.Warmup.Record(time.Now().Add(-10*time.Millisecond), monitor.JobSucceeded)
	f.redisProbeUnavailable = true
	monitorResponse = request(http.MethodGet, monitorAPI, nil, operator, http.StatusOK)
	if err := json.Unmarshal(monitorResponse.Body.Bytes(), &monitorResult); err != nil ||
		monitorResult.Data.Status != "DEGRADED" || !monitorResult.Data.PostgreSQL.Available || monitorResult.Data.Redis.Available ||
		strings.Contains(monitorResponse.Body.String(), "simulated") {
		t.Fatalf("expected a redacted degraded snapshot: %s", monitorResponse.Body)
	}
	jobs := monitorResult.Data.CacheJobs
	if jobs == nil || jobs.Warmup == nil || jobs.Warmup.Status != monitor.JobSucceeded ||
		jobs.Warmup.FinishedAt.IsZero() || jobs.Warmup.DurationMS < 10 {
		t.Fatalf("unexpected cache job results: %s", monitorResponse.Body)
	}
	f.testJobs(t, token, operator)
}
