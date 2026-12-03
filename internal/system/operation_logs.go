package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const (
	OperationLogList = "system:operation-log:list"
	OperationLogRead = "system:operation-log:read"
)

var ErrOperationLogNotFound = errors.New("operation log not found")

type OperationLogs struct{ DB *gorm.DB }

type OperationLog struct {
	ID            int64     `json:"id,string"`
	RequestID     string    `json:"request_id"`
	ActorID       int64     `json:"actor_id,string"`
	ActorUsername *string   `json:"actor_username"`
	OperationCode string    `json:"operation_code"`
	TargetType    string    `json:"target_type"`
	TargetID      *int64    `json:"target_id,string"`
	Result        string    `json:"result"`
	ErrorCode     *string   `json:"error_code"`
	DurationMS    int64     `json:"duration_ms"`
	CreatedAt     time.Time `json:"created_at"`
}

type OperationLogQuery struct {
	Page, Size                              int
	Actor, OperationCode, Result, RequestID string
	From, To                                time.Time
}

func (l OperationLogs) List(ctx context.Context, account auth.Account, filters OperationLogQuery) ([]OperationLog, int64, error) {
	rows := make([]OperationLog, 0)
	var total int64
	err := readAuthorized(l.DB, ctx, account, OperationLogList, func(tx *gorm.DB) error {
		query := operationLogQuery(tx)
		if filters.Actor != "" {
			query = query.Where("(u.username ILIKE ? ESCAPE '!' OR log.actor_id::text = ?)", literalContains(filters.Actor), filters.Actor)
		}
		if filters.OperationCode != "" {
			query = query.Where("log.operation_code = ?", filters.OperationCode)
		}
		if filters.Result != "" {
			query = query.Where("log.result = ?", filters.Result)
		}
		if filters.RequestID != "" {
			query = query.Where("log.request_id = ?", filters.RequestID)
		}
		if !filters.From.IsZero() {
			query = query.Where("log.created_at >= ?", filters.From)
		}
		if !filters.To.IsZero() {
			query = query.Where("log.created_at < ?", filters.To)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return query.Select("log.*, u.username AS actor_username").Order("log.created_at DESC, log.id DESC").
			Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(&rows).Error
	})
	return rows, total, err
}

func (l OperationLogs) Get(ctx context.Context, account auth.Account, id int64) (OperationLog, error) {
	var row OperationLog
	err := readAuthorized(l.DB, ctx, account, OperationLogRead, func(tx *gorm.DB) error {
		err := operationLogQuery(tx).Select("log.*, u.username AS actor_username").Where("log.id = ?", id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOperationLogNotFound
		}
		return err
	})
	return row, err
}

func operationLogQuery(tx *gorm.DB) *gorm.DB {
	return tx.Table("sys_operation_log AS log").Joins("LEFT JOIN sys_user u ON u.id = log.actor_id")
}

func (l OperationLogs) RecordFailure(ctx context.Context, event OperationLog) error {
	return l.DB.WithContext(ctx).Exec(`INSERT INTO sys_operation_log
		(request_id, actor_id, operation_code, target_type, target_id, result, error_code, duration_ms)
		VALUES (?, ?, ?, ?, ?, 'FAILURE', ?, ?)`, event.RequestID, event.ActorID, event.OperationCode, event.TargetType,
		event.TargetID, event.ErrorCode, event.DurationMS).Error
}
