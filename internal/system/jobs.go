package system

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/monitor"
)

const (
	JobList   = "system:job:list"
	JobUpdate = "system:job:update"

	loginCleanup     = "audit.login.cleanup"
	operationCleanup = "audit.operation.cleanup"
	auditBatchSize   = 1000
)

var (
	ErrJobCron    = errors.New("invalid cron schedule")
	ErrJobMissing = errors.New("job not found")
	ErrJobVersion = errors.New("job version conflict")
	jobTimezone   = time.FixedZone("UTC+08:00", 8*60*60)
	jobParser     = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
)

type Jobs struct {
	Stats                  cache.Backend
	DB                     *gorm.DB
	LoginRetentionDays     int
	OperationRetentionDays int
}

type ScheduledJob struct {
	ID        int64      `json:"id,string"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Cron      string     `json:"cron"`
	Enabled   bool       `json:"enabled"`
	Version   int64      `json:"version"`
	NextRunAt *time.Time `json:"next_run_at"`
	monitor.CleanupResult
}

func (ScheduledJob) TableName() string { return "sys_job" }

type JobPatch struct {
	Version int64  `json:"version" binding:"required,min=1"`
	Cron    string `json:"cron" binding:"required,max=100"`
	Enabled *bool  `json:"enabled" binding:"required"`
}

func nextJobRun(expression string, now time.Time) (time.Time, error) {
	if len(expression) > 100 || len(strings.Fields(expression)) != 5 {
		return time.Time{}, ErrJobCron
	}
	schedule, err := jobParser.Parse(expression)
	if err != nil {
		return time.Time{}, ErrJobCron
	}
	next := schedule.Next(now.In(jobTimezone))
	if next.IsZero() {
		return time.Time{}, ErrJobCron
	}
	return next.UTC(), nil
}

func (j Jobs) List(ctx context.Context, account auth.Account) ([]ScheduledJob, error) {
	rows := make([]ScheduledJob, 0)
	err := readAuthorized(j.DB, ctx, account, JobList, func(tx *gorm.DB) error {
		return tx.Order("id").Find(&rows).Error
	})
	for i := range rows {
		rows[i].RetentionDays = j.retentionDays(rows[i].Code)
	}
	return rows, err
}

func (j Jobs) Update(ctx context.Context, account auth.Account, requestID string, id int64, patch JobPatch) (ScheduledJob, error) {
	var row ScheduledJob
	start := time.Now()
	err := batchWrite(ctx, j.DB, account, JobUpdate, map[int64]int64{id: patch.Version}, func(tx *gorm.DB, id, version int64) error {
		return changeJob(tx, account, requestID, id, patch, &row, start, false)
	})
	row.RetentionDays = j.retentionDays(row.Code)
	return row, err
}

func (j Jobs) BatchStatus(ctx context.Context, account auth.Account, requestID string, versions map[int64]int64, status string) error {
	enabled := status == "ENABLED"
	start := time.Now()
	return batchWrite(ctx, j.DB, account, JobUpdate, versions, func(tx *gorm.DB, id, version int64) error {
		return changeJob(tx, account, requestID, id, JobPatch{Version: version, Enabled: &enabled}, &ScheduledJob{}, start, true)
	})
}

func changeJob(tx *gorm.DB, account auth.Account, requestID string, id int64, patch JobPatch, row *ScheduledJob, start time.Time, statusOnly bool) error {
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrJobMissing
	}
	if err != nil {
		return err
	}
	if row.Version != patch.Version {
		return ErrJobVersion
	}
	expression := strings.Join(strings.Fields(patch.Cron), " ")
	if statusOnly {
		expression = row.Cron
	}
	next, err := nextJobRun(expression, time.Now())
	if err != nil {
		return err
	}
	if patch.Enabled == nil {
		return ErrJobCron
	}
	if row.Cron == expression && row.Enabled == *patch.Enabled {
		return nil
	}
	row.Cron, row.Enabled = expression, *patch.Enabled
	row.NextRunAt = nil
	if row.Enabled {
		row.NextRunAt = &next
	}
	row.Version++
	if err := tx.Model(row).Updates(map[string]any{
		"cron": row.Cron, "enabled": row.Enabled, "version": row.Version, "next_run_at": row.NextRunAt,
	}).Error; err != nil {
		return err
	}
	return auditWrite(tx, requestID, account.ID, JobUpdate, "JOB", id, start)
}

func (j Jobs) CleanupResults(ctx context.Context) ([]monitor.CleanupResult, error) {
	var rows []ScheduledJob
	if err := j.DB.WithContext(ctx).Where("code IN ?", []string{loginCleanup, operationCleanup}).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	results := make([]monitor.CleanupResult, 0, len(rows))
	for _, row := range rows {
		result := row.CleanupResult
		result.Name = row.Name
		result.RetentionDays = j.retentionDays(row.Code)
		results = append(results, result)
	}
	return results, nil
}

func (j Jobs) retentionDays(code string) int {
	switch code {
	case loginCleanup:
		return j.LoginRetentionDays
	case operationCleanup:
		return j.OperationRetentionDays
	default:
		return 0
	}
}

// RunNext claims one due job. Its work and next execution date commit together.
func (j Jobs) RunNext(ctx context.Context) (bool, error) {
	var row ScheduledJob
	var runErr error
	err := j.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Where("enabled AND next_run_at <= CURRENT_TIMESTAMP").
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order("next_run_at, id").Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		run := JobRun{JobID: row.ID, Source: JobScheduled}
		runErr = j.execute(tx, row, &run)
		next, err := nextJobRun(row.Cron, run.FinishedAt)
		if err != nil {
			return err
		}
		return saveJobRun(tx, row, &run, &next)
	})
	if err != nil {
		return false, err
	}
	if row.Code == operationCleanup {
		j.Stats.InvalidateCounts(ctx, statsNamespace, "logs")
	}
	return row.ID != 0, runErr
}

func deleteAuditBatch(tx *gorm.DB, code string, cutoff time.Time) *gorm.DB {
	table := "sys_login_log"
	if code == operationCleanup {
		table = "sys_operation_log"
	}
	ids := tx.Table(table).Select("id").Where("created_at < ?", cutoff).Order("created_at, id").Limit(auditBatchSize)
	return tx.Exec("DELETE FROM "+table+" WHERE id IN (?)", ids)
}
