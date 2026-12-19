package system

import (
	"context"
	"crypto/rand"
	"time"
	"zelior/internal/mail"
)

type UserActivation struct {
	Delivery  string    `json:"delivery,omitempty"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

type CreatedUser struct {
	User
	Activation UserActivation `json:"activation"`
}

// Delivery follows commit so a transport failure leaves manual activation available.
func (u Users) notifyActivation(ctx context.Context, to string, a *UserActivation) {
	a.Delivery = "failed"
	if u.Mail.Send(ctx, mail.Message{To: to, Subject: "Zelior · 激活账号", Text: "一次性激活码：" + a.Code + "。24 小时内有效。请在登录页选择“激活账号”，使用管理员另行提供的账号和初始密码设置个人密码。"}) == nil {
		a.Delivery = "sent"
	}
}

func newUserActivation() UserActivation {
	return UserActivation{Code: rand.Text(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
}
