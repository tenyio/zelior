package system

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/monitor"
)

const (
	JobExecute   = "system:job:run"
	JobRunList   = "system:job:log:list"
	JobScheduled = "SCHEDULED"
	JobManual    = "MANUAL"
)

var ErrJobBusy = errors.New("job is currently locked")

type JobRun struct {
	ID            int64             `json:"id,string"`
	JobID         int64             `json:"job_id,string"`
	Source        string            `json:"source"`
	Status        monitor.JobStatus `json:"status"`
	ActorID       *int64            `json:"actor_id,string"`
	ActorUsername *string           `json:"actor_username"`
	RequestID     *string           `json:"request_id"`
	StartedAt     time.Time         `json:"started_at"`
	FinishedAt    time.Time         `json:"finished_at"`
	DurationMS    int64             `json:"duration_ms"`
	DeletedRows   int64             `json:"deleted_rows"`
	ResultCode    *string           `json:"result_code"`
}

func (JobRun) TableName() string { return "sys_job_run" }

type JobRunQuery struct {
	Page, Size     int
	Source, Status string
}

func (j Jobs) Runs(ctx context.Context, account auth.Account, id int64, filters JobRunQuery) ([]JobRun, int64, error) {
	rows := make([]JobRun, 0)
	var total int64
	err := readAuthorized(j.DB, ctx, account, JobRunList, func(tx *gorm.DB) error {
		var job ScheduledJob
		if err := tx.Select("id").Take(&job, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrJobMissing
			}
			return err
		}
		query := tx.Model(&JobRun{}).Where("job_id = ?", id)
		if filters.Source != "" {
			query = query.Where("source = ?", filters.Source)
		}
		if filters.Status != "" {
			query = query.Where("status = ?", filters.Status)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return query.Order("id DESC").Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(&rows).Error
	})
	return rows, total, err
}

// RunOnce executes a task without advancing its Cron schedule. The worker and
// manual path use the same row lock and commit the cleanup and run record together.
func (j Jobs) RunOnce(ctx context.Context, account auth.Account, requestID string, id int64) (JobRun, error, error) {
	run := JobRun{JobID: id, Source: JobManual, RequestID: &requestID}
	var runErr error
	err := j.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, JobExecute); err != nil {
			return err
		}
		var row ScheduledJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).Take(&row, id).Error
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return ErrJobMissing
		case errors.As(err, &pgErr) && pgErr.Code == "55P03":
			return ErrJobBusy
		case err != nil:
			return err
		}
		run.ActorID, run.ActorUsername = &account.ID, &account.Username
		runErr = j.execute(tx, row, &run)
		if err := saveJobRun(tx, row, &run, nil); err != nil {
			return err
		}
		return auditWrite(tx, requestID, account.ID, JobExecute, "JOB", id, run.StartedAt)
	})
	return run, runErr, err
}

func (j Jobs) execute(tx *gorm.DB, row ScheduledJob, run *JobRun) error {
	run.StartedAt = time.Now().UTC()
	days := j.retentionDays(row.Code)
	var runErr error
	run.Status = monitor.JobSkipped
	if days == 0 {
		code := "RETENTION_DISABLED"
		run.ResultCode = &code
	} else {
		run.Status = monitor.JobSucceeded
		// Roll back a failed batch while retaining the task lock and result.
		runErr = tx.Transaction(func(batch *gorm.DB) error {
			if err := batch.Exec("SET LOCAL statement_timeout = '5s'").Error; err != nil {
				return err
			}
			result := deleteAuditBatch(batch, row.Code, run.StartedAt.AddDate(0, 0, -days))
			run.DeletedRows = result.RowsAffected
			return result.Error
		})
		if runErr != nil {
			code := "CLEANUP_FAILED"
			run.Status, run.DeletedRows, run.ResultCode = monitor.JobFailed, 0, &code
		}
	}
	run.FinishedAt = time.Now().UTC()
	run.DurationMS = run.FinishedAt.Sub(run.StartedAt).Milliseconds()
	return runErr
}

func saveJobRun(tx *gorm.DB, job ScheduledJob, run *JobRun, next *time.Time) error {
	if err := tx.Create(run).Error; err != nil {
		return err
	}
	updates := map[string]any{"last_run_at": run.FinishedAt, "last_status": run.Status, "last_deleted": run.DeletedRows}
	if next != nil {
		updates["next_run_at"] = *next
	}
	return tx.Model(&job).Updates(updates).Error
}
