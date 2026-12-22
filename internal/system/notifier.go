package system

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/mail"
	"zelior/internal/settings"
)

var (
	ErrNotification  = errors.New("invalid notification configuration")
	ErrNotifierAudit = errors.New("test notification accepted but audit unavailable")
	ErrDelivery      = errors.New("notification delivery failed")
)

type Notifier settings.Notification

type NotifierInput struct {
	Notifier
	Secret      string `json:"secret"`
	AccessID    string `json:"access_id"`
	ClearSecret bool   `json:"clear_secret"`
}
type NotifierStatus struct {
	Notifier
	SecretUnavailable bool `json:"secret_unavailable,omitempty"`
}
type NotificationSettings struct {
	Email        NotifierStatus `json:"email"`
	SMS          NotifierStatus `json:"sms"`
	Local        bool           `json:"local"`
	CanStoreKeys bool           `json:"can_store_keys"`
	Fallback     bool           `json:"fallback"`
}
type channelKeys struct{ ID, Secret string }

func (u Users) channel(tx *gorm.DB, channel string, lock settings.Lock) (Notifier, string, error) {
	config, raw, err := settings.In(tx).Notification(channel, lock)
	if config.ServerDefault {
		config.Enabled = u.Mail != nil
	}
	return Notifier(config), raw, err
}

func (u Users) Notifications(ctx context.Context, a auth.Account) (NotificationSettings, error) {
	out := NotificationSettings{Local: u.Development, CanStoreKeys: u.Storage.notifications.available(), Fallback: u.Mail != nil}
	err := readAuthorized(u.DB, ctx, a, SettingsRead, func(tx *gorm.DB) error {
		for _, channel := range []string{"email", "sms"} {
			n, raw, err := u.channel(tx, channel, settings.Snapshot)
			if err != nil {
				return err
			}
			_, err = u.openCredentials(channel, raw)
			status := NotifierStatus{Notifier: n, SecretUnavailable: err != nil}
			if channel == "email" {
				out.Email = status
			} else {
				out.SMS = status
			}
		}
		return nil
	})
	return out, err
}

const notifierContext = "zelior/notifier/v1/"

func (u Users) openCredentials(channel, raw string) (channelKeys, error) {
	var creds channelKeys
	err := u.Storage.notifications.open(notifierContext+channel, raw, &creds)
	return creds, err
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
		old, raw, err := u.channel(tx, channel, settings.Update)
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
			if !validText(in.Secret, 1024) || channel == "sms" && !validText(in.AccessID, 256) || channel == "email" && in.AccessID != "" {
				return 0, ErrNotification
			}
			raw, err = u.Storage.notifications.seal(notifierContext+channel, channelKeys{in.AccessID, in.Secret})
			if err != nil {
				return 0, err
			}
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
		return id, settings.In(tx).SaveNotification(channel, in.Version, settings.Notification(n), raw)
	})
}

func (u Users) sender(tx *gorm.DB) mail.Sender {
	n, raw, err := u.channel(tx, "email", settings.Snapshot)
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
