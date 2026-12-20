package system

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const (
	MessageRead   = "account:message:read"
	MessageUnread = "account:message:unread"
	MessageDelete = "account:message:delete"
)

var ErrMessageNotFound = errors.New("message not found")

type Message struct {
	ID        int64      `json:"id,string"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	IPAddress *string    `json:"ip_address,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

type Inbox struct {
	Items    []Message `json:"items"`
	Total    int64     `json:"total"`
	LatestID int64     `json:"latest_id,string"`
	Read     int64     `json:"read"`
	Unread   int64     `json:"unread"`
	Selected *Message  `json:"selected,omitempty"`
}

func (u Users) Messages(ctx context.Context, actor auth.Account, status string, page, size int, selected int64) (Inbox, error) {
	var out Inbox
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.CheckAccount(tx, actor); err != nil {
			return err
		}
		if err := tx.Raw(`SELECT count(*) AS total, count(*) FILTER (WHERE read_at IS NULL) AS unread, COALESCE(max(id),0) FROM sys_message WHERE user_id=?`, actor.ID).Row().Scan(&out.Total, &out.Unread, &out.LatestID); err != nil {
			return err
		}
		out.Read = out.Total - out.Unread
		messages := func() *gorm.DB {
			return tx.Table("sys_message AS m").Select("m.id,m.title,m.body,m.created_at,m.read_at,host(l.ip_address) AS ip_address").
				Joins("LEFT JOIN sys_login_log l ON l.id=m.login_log_id AND l.user_id=m.user_id").Where("m.user_id=?", actor.ID)
		}
		query := messages()
		switch status {
		case "unread":
			query = query.Where("m.read_at IS NULL")
			out.Total = out.Unread
		case "read":
			query = query.Where("m.read_at IS NOT NULL")
			out.Total = out.Read
		}
		if err := query.Order("m.id DESC").Offset((page - 1) * size).Limit(size).Find(&out.Items).Error; err != nil {
			return err
		}
		if selected != 0 {
			var msg Message
			err := messages().Where("m.id=?", selected).Take(&msg).Error
			if err == nil {
				out.Selected = &msg
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

// throughID limits "read all" to messages visible at the time of the action.
func (u Users) ChangeMessages(ctx context.Context, actor auth.Account, requestID, operation string, ids []int64, throughID int64) error {
	start := time.Now()
	return u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.CheckAccount(tx, actor); err != nil {
			return err
		}
		if throughID > 0 && operation == MessageRead && len(ids) == 0 {
			if err := tx.Exec("UPDATE sys_message SET read_at=now() WHERE user_id=? AND read_at IS NULL AND id<=?", actor.ID, throughID).Error; err != nil {
				return err
			}
			return auditWrite(tx, requestID, actor.ID, operation, "USER", actor.ID, start)
		}
		if throughID != 0 || len(ids) == 0 || len(ids) > 100 {
			return ErrMessageNotFound
		}
		query := tx.Table("sys_message").Where("user_id=? AND id IN ?", actor.ID, ids)
		var result *gorm.DB
		switch operation {
		case MessageRead:
			result = query.UpdateColumn("read_at", gorm.Expr("COALESCE(read_at,now())"))
		case MessageUnread:
			result = query.UpdateColumn("read_at", nil)
		case MessageDelete:
			result = query.Delete(&Message{})
		default:
			return auth.ErrForbidden
		}
		if result.Error != nil {
			return result.Error
		}
		// A missing or foreign ID must roll back the entire batch.
		if result.RowsAffected != int64(len(ids)) {
			return ErrMessageNotFound
		}
		if len(ids) == 1 {
			return auditWrite(tx, requestID, actor.ID, operation, "MESSAGE", ids[0], start)
		}
		return auditWrite(tx, requestID, actor.ID, operation, "USER", actor.ID, start)
	})
}
