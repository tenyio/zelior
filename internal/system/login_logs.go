package system

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const (
	LoginLogList = "system:login-log:list"
	LoginLogRead = "system:login-log:read"
)

var ErrLoginLogNotFound = errors.New("login log not found")

type LoginLogs struct{ DB *gorm.DB }

type LoginLog struct {
	ID         int64     `json:"id,string"`
	RequestID  string    `json:"request_id"`
	Username   string    `json:"username"`
	UserID     *int64    `json:"user_id,string"`
	IPAddress  *string   `json:"ip_address"`
	Result     string    `json:"result"`
	Reason     *string   `json:"reason"`
	DurationMS int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

type LoginLogQuery struct {
	Page, Size                             int
	Username, IPAddress, Result, RequestID string
	From, To                               time.Time
}

const loginLogColumns = "id, request_id, username, user_id, host(ip_address) AS ip_address, result, reason, duration_ms, created_at"

func (l LoginLogs) List(ctx context.Context, account auth.Account, filters LoginLogQuery) ([]LoginLog, int64, error) {
	rows := make([]LoginLog, 0)
	var total int64
	err := readAuthorized(l.DB, ctx, account, LoginLogList, func(tx *gorm.DB) error {
		query := tx.Table("sys_login_log")
		if filters.Username != "" {
			query = query.Where("username ILIKE ? ESCAPE '!'", literalContains(filters.Username))
		}
		if filters.IPAddress != "" {
			query = query.Where("ip_address = CAST(? AS inet)", filters.IPAddress)
		}
		if filters.Result != "" {
			query = query.Where("result = ?", filters.Result)
		}
		if filters.RequestID != "" {
			query = query.Where("request_id = ?", filters.RequestID)
		}
		if !filters.From.IsZero() {
			query = query.Where("created_at >= ?", filters.From)
		}
		if !filters.To.IsZero() {
			query = query.Where("created_at < ?", filters.To)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return query.Select(loginLogColumns).Order("created_at DESC, id DESC").
			Offset((filters.Page - 1) * filters.Size).Limit(filters.Size).Find(&rows).Error
	})
	return rows, total, err
}

func (l LoginLogs) Get(ctx context.Context, account auth.Account, id int64) (LoginLog, error) {
	var row LoginLog
	err := readAuthorized(l.DB, ctx, account, LoginLogRead, func(tx *gorm.DB) error {
		err := tx.Table("sys_login_log").Select(loginLogColumns).Where("id = ?", id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrLoginLogNotFound
		}
		return err
	})
	return row, err
}

func (l LoginLogs) Record(ctx context.Context, event LoginLog) (int64, error) {
	var id int64
	err := l.DB.WithContext(ctx).Raw(`INSERT INTO sys_login_log
		(request_id, username, user_id, ip_address, result, reason, duration_ms)
		VALUES (?, ?, ?, CAST(? AS inet), ?, ?, ?) RETURNING id`, event.RequestID, event.Username, event.UserID, event.IPAddress,
		event.Result, event.Reason, event.DurationMS).Row().Scan(&id)
	return id, err
}
