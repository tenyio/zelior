package auth

import (
	"context"
	"strings"
	"time"
)

type deviceKey struct{}
type browserInfo struct {
	platform, browser string
	ip                *string
}

// WithDevice retains only recognized client labels and the normalized address.
func WithDevice(ctx context.Context, agent string, ip *string) context.Context {
	platform := "其他设备"
	for _, os := range []struct{ signature, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Macintosh", "macOS"}, {"Linux", "Linux"},
	} {
		if strings.Contains(agent, os.signature) {
			platform = os.name
			break
		}
	}
	return context.WithValue(ctx, deviceKey{}, browserInfo{platform, Browser(agent), ip})
}

func Browser(agent string) string {
	for _, client := range []struct{ signature, name string }{
		{"Edg/", "Edge"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	} {
		if strings.Contains(agent, client.signature) {
			return client.name
		}
	}
	return ""
}

func (s *Service) registerDevice(ctx context.Context, user Account, sid string, issued, expires time.Time) error {
	info, _ := ctx.Value(deviceKey{}).(browserInfo)
	db := s.DB.WithContext(ctx)
	if err := db.Exec("DELETE FROM sys_login_device WHERE expires_at<=now()").Error; err != nil {
		return err
	}
	return db.Exec(`INSERT INTO sys_login_device(user_id,session_id,session_version,platform,browser,ip_address,created_at,expires_at)
 VALUES(?,?,?,?,?,CAST(? AS inet),?,?) ON CONFLICT(session_id) DO NOTHING`, user.ID, sid, user.SessionVersion, info.platform, info.browser, info.ip, issued, expires).Error
}
