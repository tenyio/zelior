package system

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/mail"
)

var (
	ErrNotification = errors.New("invalid notification configuration")
	ErrDelivery     = errors.New("notification delivery failed")
)

type Notifier struct {
	Version         int64  `json:"version"`
	Enabled         bool   `json:"enabled"`
	ServerDefault   bool   `json:"server_default"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Mode            string `json:"mode"`
	From            string `json:"from"`
	Name            string `json:"name"`
	Username        string `json:"username"`
	Provider        string `json:"provider"`
	Region          string `json:"region"`
	AppID           string `json:"app_id"`
	Signature       string `json:"signature"`
	Template        string `json:"template"`
	International   bool   `json:"international"`
	GlobalSignature string `json:"global_signature"`
	GlobalTemplate  string `json:"global_template"`
	TTL             int64  `json:"ttl"`
	Length          int    `json:"length"`
	HasSecret       bool   `json:"has_secret"`
}
type NotifierInput struct {
	Notifier
	Secret      string `json:"secret"`
	AccessID    string `json:"access_id"`
	ClearSecret bool   `json:"clear_secret"`
}
type NotificationSettings struct {
	Email        Notifier `json:"email"`
	SMS          Notifier `json:"sms"`
	Local        bool     `json:"local"`
	CanStoreKeys bool     `json:"can_store_keys"`
	Fallback     bool     `json:"fallback"`
}
type channelKeys struct{ ID, Secret string }
type channelRow struct {
	Settings, Credentials string
	Version               int64
}

func (u Users) channel(tx *gorm.DB, channel string, lock bool) (Notifier, string, error) {
	var row channelRow
	q := `SELECT c.value AS settings,coalesce(s.ciphertext,'') AS credentials,c.version
        FROM sys_config c LEFT JOIN sys_secret s ON s.name=c.secret_ref
        WHERE c.type='notification' AND c.key=?`
	if lock {
		q += " FOR UPDATE OF c"
	}
	if err := affected(tx.Raw(q, channel).Scan(&row)); err != nil {
		return Notifier{}, "", err
	}
	n := Notifier{Port: 465, Mode: "tls", Provider: "aliyun", Region: "cn-hangzhou", TTL: 300, Length: 6, ServerDefault: channel == "email"}
	if err := json.Unmarshal([]byte(row.Settings), &n); err != nil {
		return Notifier{}, "", err
	}
	if n.ServerDefault {
		n.Enabled = u.Mail != nil
	}
	n.HasSecret = row.Credentials != ""
	n.Version = row.Version
	return n, row.Credentials, nil
}

func (u Users) Notifications(ctx context.Context, a auth.Account) (NotificationSettings, error) {
	out := NotificationSettings{Local: u.Development, CanStoreKeys: u.Storage.vault != nil, Fallback: u.Mail != nil}
	err := readAuthorized(u.DB, ctx, a, SettingsRead, func(tx *gorm.DB) error {
		var err error
		if out.Email, _, err = u.channel(tx, "email", false); err != nil {
			return err
		}
		out.SMS, _, err = u.channel(tx, "sms", false)
		return err
	})
	return out, err
}
func (u Users) openCredentials(channel, raw string) (channelKeys, error) {
	var creds channelKeys
	if raw == "" {
		return creds, nil
	}
	if u.Storage.vault == nil {
		return creds, ErrStorageKey
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return creds, ErrStorageKey
	}
	plain, err := u.Storage.vault.Open(nil, nil, data, []byte("zelior/notifier/v1/"+channel))
	if err != nil || json.Unmarshal(plain, &creds) != nil {
		return creds, ErrStorageKey
	}
	return creds, nil
}
func (u Users) smtp(n Notifier, creds channelKeys) (mail.Sender, error) {
	if n.ServerDefault {
		return u.Mail, nil
	}
	if n.Port < 1 || n.Port > 65535 || !validText(n.Host, 253) || strings.ContainsAny(n.Host, " /?#@") || len(n.Name) > 128 || strings.ContainsAny(n.Name+n.Username, "\r\n") {
		return nil, ErrNotification
	}
	sender, err := mail.New(mail.SMTP{Address: net.JoinHostPort(n.Host, strconv.Itoa(n.Port)), From: n.From, Name: n.Name, Mode: n.Mode, Username: n.Username, Password: creds.Secret}, u.Development)
	if err != nil {
		return nil, ErrNotification
	}
	return sender, nil
}
func (u Users) SaveNotifier(ctx context.Context, a auth.Account, req, channel string, in NotifierInput) error {
	return (Content{DB: u.DB}).write(ctx, a, req, SettingsUpdate, "NOTIFIER", func(tx *gorm.DB) (int64, error) {
		if channel != "email" && channel != "sms" {
			return 0, ErrNotification
		}
		old, raw, err := u.channel(tx, channel, true)
		if err != nil {
			return 0, err
		}
		n := in.Notifier
		if n.Version != old.Version {
			return 0, ErrContentVersion
		}
		if channel == "sms" && n.ServerDefault {
			return 0, ErrNotification
		}
		if n.ServerDefault {
			n = Notifier{ServerDefault: true, Mode: "tls", Port: 465}
			raw = ""
		} else if in.ClearSecret {
			raw = ""
		} else if in.Secret != "" || in.AccessID != "" {
			if u.Storage.vault == nil {
				return 0, ErrStorageKey
			}
			if !validText(in.Secret, 1024) || channel == "sms" && !validText(in.AccessID, 256) || channel == "email" && in.AccessID != "" {
				return 0, ErrNotification
			}
			plain, _ := json.Marshal(channelKeys{in.AccessID, in.Secret})
			raw = base64.StdEncoding.EncodeToString(u.Storage.vault.Seal(nil, nil, plain, []byte("zelior/notifier/v1/"+channel)))
		} else if raw != "" && (channel == "email" && (n.Host != old.Host || n.Username != old.Username || n.Port != old.Port || n.Mode != old.Mode) || channel == "sms" && n.Provider != old.Provider) {
			return 0, ErrNotification
		}
		if n.Enabled {
			creds, err := u.openCredentials(channel, raw)
			if err != nil {
				return 0, err
			}
			if channel == "email" {
				if _, err = u.smtp(n, creds); err != nil {
					return 0, err
				}
			} else if !n.validSMS(creds) {
				return 0, ErrNotification
			}
		}
		id := int64(1)
		if channel == "sms" {
			id = 2
		}
		return id, saveConfig(tx, "notification", channel, in.Version, struct {
			Notifier
			Version   *int64 `json:"version,omitempty"`
			HasSecret *bool  `json:"has_secret,omitempty"`
		}{Notifier: n}, raw)
	})
}

func (u Users) sender(tx *gorm.DB) mail.Sender {
	n, raw, err := u.channel(tx, "email", false)
	if err != nil || !n.Enabled {
		return nil
	}
	creds, err := u.openCredentials("email", raw)
	if err != nil {
		return nil
	}
	sender, _ := u.smtp(n, creds)
	return sender
}
func (u Users) MailAvailable(ctx context.Context) bool { return u.sender(u.DB.WithContext(ctx)) != nil }
func (u Users) sendMail(ctx context.Context, msg mail.Message) error {
	sender := u.sender(u.DB.WithContext(ctx))
	if sender == nil {
		return ErrMailUnavailable
	}
	return sender.Send(ctx, msg)
}
