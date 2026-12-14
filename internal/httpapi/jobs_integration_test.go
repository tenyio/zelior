package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"zelior/internal/monitor"
	"zelior/internal/system"
)

func (f *integrationFixture) testJobs(t *testing.T, token, operator string) {
	request := f.requester(t)
	db, jobsStore := f.db, f.jobs
	const jobsAPI = "/api/v1/jobs"
	request(http.MethodGet, jobsAPI, nil, operator, http.StatusForbidden)
	f.grantCreator(t, system.JobList)
	listedJobs := request(http.MethodGet, jobsAPI, nil, operator, http.StatusOK)
	var jobList struct{ Data []system.ScheduledJob }
	if err := json.Unmarshal(listedJobs.Body.Bytes(), &jobList); err != nil || len(jobList.Data) != 2 {
		t.Fatalf("expected two scheduled tasks: %s", listedJobs.Body)
	}
	loginJob := jobList.Data[0]
	if loginJob.Code != "audit.login.cleanup" || loginJob.Name == "" || loginJob.RetentionDays != 90 || loginJob.NextRunAt == nil {
		t.Fatalf("unexpected login task: %+v", loginJob)
	}
	jobPath := fmt.Sprintf("%s/%d", jobsAPI, loginJob.ID)
	patch := map[string]any{"enabled": false, "version": loginJob.Version, "cron": "0 3 * * *"}
	request(http.MethodPatch, jobPath, patch, operator, http.StatusForbidden)
	f.grantCreator(t, system.JobUpdate)
	patch["cron"] = "0 3 31 2 *"
	request(http.MethodPatch, jobPath, patch, operator, http.StatusBadRequest)
	patch["cron"] = "0 3 * * *"
	updatedJob := request(http.MethodPatch, jobPath, patch, operator, http.StatusOK)
	var jobResult struct{ Data system.ScheduledJob }
	if err := json.Unmarshal(updatedJob.Body.Bytes(), &jobResult); err != nil ||
		jobResult.Data.Enabled || jobResult.Data.NextRunAt != nil ||
		jobResult.Data.Cron != "0 3 * * *" || jobResult.Data.Version != loginJob.Version+1 {
		t.Fatalf("unexpected disabled task: %s", updatedJob.Body)
	}
	request(http.MethodPatch, jobPath, patch, operator, http.StatusConflict)
	patch["enabled"], patch["version"] = true, jobResult.Data.Version
	updatedJob = request(http.MethodPatch, jobPath, patch, operator, http.StatusOK)
	if err := json.Unmarshal(updatedJob.Body.Bytes(), &jobResult); err != nil || jobResult.Data.NextRunAt == nil ||
		jobResult.Data.NextRunAt.In(time.FixedZone("UTC+08:00", 8*60*60)).Hour() != 3 {
		t.Fatalf("expected next run at 03:00 UTC+08:00: %s", updatedJob.Body)
	}
	if err := db.Exec(`INSERT INTO sys_login_log (request_id, username, result, duration_ms, created_at)
		SELECT 'retention-fixture', 'retention-fixture', 'SUCCESS', 0, now() - interval '100 days'
		FROM generate_series(1, 1001)
		UNION ALL SELECT 'retention-fixture', 'retention-fixture', 'SUCCESS', 0, now()`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO sys_operation_log (request_id, actor_id, operation_code, target_type, result, duration_ms, created_at)
		VALUES ('retention-fixture', 1, 'retention-fixture', 'JOB', 'SUCCESS', 0, now() - interval '181 days'),
		       ('retention-fixture', 1, 'retention-fixture', 'JOB', 'SUCCESS', 0, now() - interval '100 days')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE sys_job SET next_run_at = now() - interval '1 minute'").Error; err != nil {
		t.Fatal(err)
	}
	type jobAttempt struct {
		ran bool
		err error
	}
	attempts := make(chan jobAttempt, 2)
	for range 2 {
		go func() {
			ran, err := jobsStore.RunNext(t.Context())
			attempts <- jobAttempt{ran: ran, err: err}
		}()
	}
	for range 2 {
		attempt := <-attempts
		if attempt.err != nil || !attempt.ran {
			t.Fatalf("expected each concurrent worker to claim a different job: %+v", attempt)
		}
	}
	if ran, err := jobsStore.RunNext(t.Context()); err != nil || ran {
		t.Fatalf("expected completed schedules to advance: %t, %v", ran, err)
	}
	for table, want := range map[string]int64{"sys_login_log": 2, "sys_operation_log": 1} {
		var count int64
		if err := db.Table(table).Where("request_id = ?", "retention-fixture").Count(&count).Error; err != nil || count != want {
			t.Fatalf("%s retained %d records, expected %d: %v", table, count, want, err)
		}
	}
	var monitorResult struct{ Data monitor.Snapshot }
	cleanupResponse := request(http.MethodGet, monitorAPI, nil, operator, http.StatusOK)
	if err := json.Unmarshal(cleanupResponse.Body.Bytes(), &monitorResult); err != nil {
		t.Fatal(err)
	}
	cleanup := monitorResult.Data.AuditCleanup
	if len(cleanup) != 2 || cleanup[0].LastStatus == nil || *cleanup[0].LastStatus != monitor.JobSucceeded ||
		cleanup[0].LastRunAt == nil || cleanup[0].LastDeleted != 1000 || cleanup[1].LastDeleted != 1 {
		t.Fatalf("unexpected cleanup results: %s", cleanupResponse.Body)
	}
	runAPI, runsAPI := jobPath+"/run", jobPath+"/runs"
	request(http.MethodPost, runAPI, nil, operator, http.StatusForbidden)
	request(http.MethodGet, runsAPI, nil, operator, http.StatusForbidden)
	f.grantCreator(t, system.JobExecute)
	f.grantCreator(t, system.JobRunList)

	var nextBefore, nextAfter time.Time
	if err := db.Raw("SELECT next_run_at FROM sys_job WHERE id = ?", loginJob.ID).Scan(&nextBefore).Error; err != nil {
		t.Fatal(err)
	}
	dbLock := db.Begin()
	if dbLock.Error != nil {
		t.Fatal(dbLock.Error)
	}
	defer dbLock.Rollback()
	if err := dbLock.Exec("SELECT id FROM sys_job WHERE id = ? FOR UPDATE", loginJob.ID).Error; err != nil {
		t.Fatal(err)
	}
	busyRun := request(http.MethodPost, runAPI, nil, operator, http.StatusConflict)
	if !strings.Contains(busyRun.Body.String(), "JOB_BUSY") {
		t.Fatalf("expected job lock conflict: %s", busyRun.Body)
	}
	if err := dbLock.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	manual := request(http.MethodPost, runAPI, nil, operator, http.StatusCreated)
	var manuallyRun struct{ Data system.JobRun }
	if err := json.Unmarshal(manual.Body.Bytes(), &manuallyRun); err != nil ||
		manuallyRun.Data.ID < 1 || manuallyRun.Data.Source != system.JobManual ||
		manuallyRun.Data.Status != monitor.JobSucceeded || manuallyRun.Data.DeletedRows != 1 ||
		manuallyRun.Data.ActorUsername == nil || *manuallyRun.Data.ActorUsername != "operator" ||
		manuallyRun.Data.RequestID == nil || *manuallyRun.Data.RequestID != manual.Header().Get("X-Request-ID") {
		t.Fatalf("unexpected manual execution: %s", manual.Body)
	}
	if err := db.Raw("SELECT next_run_at FROM sys_job WHERE id = ?", loginJob.ID).Scan(&nextAfter).Error; err != nil || !nextAfter.Equal(nextBefore) {
		t.Fatalf("manual trigger changed the scheduled time: %v -> %v, %v", nextBefore, nextAfter, err)
	}
	runs := request(http.MethodGet, runsAPI+"?page_size=1", nil, operator, http.StatusOK)
	var runHistory struct {
		Data  []system.JobRun
		Total int
	}
	if err := json.Unmarshal(runs.Body.Bytes(), &runHistory); err != nil || runHistory.Total != 2 ||
		len(runHistory.Data) != 1 || runHistory.Data[0].ID != manuallyRun.Data.ID {
		t.Fatalf("expected newest execution on first page: %s", runs.Body)
	}
	runs = request(http.MethodGet, runsAPI+"?source=SCHEDULED&status=SUCCEEDED", nil, operator, http.StatusOK)
	if err := json.Unmarshal(runs.Body.Bytes(), &runHistory); err != nil || runHistory.Total != 1 ||
		len(runHistory.Data) != 1 || runHistory.Data[0].Source != system.JobScheduled ||
		runHistory.Data[0].ActorID != nil || runHistory.Data[0].DeletedRows != 1000 {
		t.Fatalf("unexpected scheduled execution history: %s", runs.Body)
	}
	request(http.MethodGet, runsAPI+"?source=other", nil, operator, http.StatusBadRequest)
	// A failed cleanup must roll back its deletes and still record the outcome.
	if err := db.Exec(`CREATE FUNCTION fail_test_login_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'cleanup test failure'; END; $$`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER fail_test_login_cleanup BEFORE DELETE ON sys_login_log
		FOR EACH STATEMENT EXECUTE FUNCTION fail_test_login_cleanup()`).Error; err != nil {
		t.Fatal(err)
	}
	failedRun := request(http.MethodPost, runAPI, nil, operator, http.StatusCreated)
	if err := db.Exec("DROP TRIGGER fail_test_login_cleanup ON sys_login_log").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DROP FUNCTION fail_test_login_cleanup()").Error; err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(failedRun.Body.Bytes(), &manuallyRun); err != nil ||
		manuallyRun.Data.Status != monitor.JobFailed || manuallyRun.Data.DeletedRows != 0 ||
		manuallyRun.Data.ResultCode == nil || *manuallyRun.Data.ResultCode != "CLEANUP_FAILED" ||
		strings.Contains(failedRun.Body.String(), "cleanup test failure") {
		t.Fatalf("expected redacted execution failure: %s", failedRun.Body)
	}
	runs = request(http.MethodGet, runsAPI+"?source=MANUAL&status=FAILED", nil, operator, http.StatusOK)
	if err := json.Unmarshal(runs.Body.Bytes(), &runHistory); err != nil || runHistory.Total != 1 ||
		len(runHistory.Data) != 1 || runHistory.Data[0].ID != manuallyRun.Data.ID {
		t.Fatalf("expected a durable failure record: %s", runs.Body)
	}
}
