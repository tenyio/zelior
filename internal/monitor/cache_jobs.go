package monitor

import (
	"sync/atomic"
	"time"
)

type JobStatus string

const (
	JobSucceeded JobStatus = "SUCCEEDED"
	JobFailed    JobStatus = "FAILED"
	JobSkipped   JobStatus = "SKIPPED"
)

type JobRun struct {
	Status     JobStatus `json:"status"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
}

type Job struct {
	lastRun atomic.Pointer[JobRun]
}

func (j *Job) Record(startedAt time.Time, status JobStatus) {
	finishedAt := time.Now()
	j.lastRun.Store(&JobRun{
		Status: status, FinishedAt: finishedAt.UTC(), DurationMS: finishedAt.Sub(startedAt).Milliseconds(),
	})
}

type CacheJobs struct {
	Warmup Job
	Sync   Job
}

type CacheJobSnapshot struct {
	Warmup *JobRun     `json:"warmup"`
	Sync   *JobRun     `json:"sync"`
	Queue  *CacheQueue `json:"queue"`
}

type CacheQueue struct {
	Parameters   int64 `json:"parameters"`
	Dictionaries int64 `json:"dictionaries"`
	WaitingRetry int64 `json:"waiting_retry"`
}

func (j *CacheJobs) snapshot() *CacheJobSnapshot {
	if j == nil {
		return nil
	}
	return &CacheJobSnapshot{Warmup: j.Warmup.lastRun.Load(), Sync: j.Sync.lastRun.Load()}
}
