package system

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	pn "github.com/alibabacloud-go/dypnsapi-20170525/v4/client"
	ali "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencent "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms/v20210111"
	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/mail"
	"zelior/internal/settings"
	"zelior/internal/verification"
)

var (
	domestic    = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	globalPhone = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	smsRegion   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
)

func (n Notifier) validSMS(c channelKeys) bool {
	if n.Length < 4 || n.Length > 8 || n.TTL < 60 || n.TTL > 900 || c.ID == "" || c.Secret == "" || !smsRegion.MatchString(n.Region) || !validText(n.Signature, 100) || !validText(n.Template, 100) {
		return false
	}
	if n.International && (!validText(n.GlobalTemplate, 100) || !validText(n.GlobalSignature, 100)) {
		return false
	}
	switch n.Provider {
	case "aliyun":
		return true
	case "pnvs":
		return n.TTL%60 == 0 && !n.International
	case "tencent":
		return validText(n.AppID, 64)
	}
	return false
}
func NormalizePhone(raw string, international bool) (string, error) {
	s := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(raw)
	if domestic.MatchString(s) {
		return "+86" + s, nil
	}
	if national, ok := strings.CutPrefix(s, "+86"); ok {
		if !domestic.MatchString(national) {
			return "", ErrNotification
		}
		return s, nil
	}
	if international && globalPhone.MatchString(s) {
		return s, nil
	}
	return "", ErrNotification
}

func (n Notifier) deliver(ctx context.Context, c channelKeys, phone, code string) error {
	if ctx.Err() != nil {
		return ErrDelivery
	}
	sign, template := n.Signature, n.Template
	if !strings.HasPrefix(phone, "+86") {
		sign, template = n.GlobalSignature, n.GlobalTemplate
	}
	if n.Provider == "tencent" {
		p := profile.NewClientProfile()
		p.HttpProfile.ReqTimeout = 10
		client, err := tencent.NewClient(common.NewCredential(c.ID, c.Secret), n.Region, p)
		if err != nil {
			return ErrDelivery
		}
		req := tencent.NewSendSmsRequest()
		req.PhoneNumberSet = []*string{&phone}
		req.SmsSdkAppId = &n.AppID
		req.SignName = &sign
		req.TemplateId = &template
		req.TemplateParamSet = []*string{&code}
		res, err := client.SendSmsWithContext(ctx, req)
		if err != nil || res == nil || res.Response == nil || len(res.Response.SendStatusSet) != 1 {
			return ErrDelivery
		}
		status := res.Response.SendStatusSet[0]
		if status == nil || status.Code == nil || *status.Code != "Ok" {
			return ErrDelivery
		}
		return nil
	}
	timeout := 5000
	endpoint := "dysmsapi.aliyuncs.com"
	cfg := &openapi.Config{Endpoint: &endpoint, AccessKeyId: &c.ID, AccessKeySecret: &c.Secret, RegionId: &n.Region, ReadTimeout: &timeout, ConnectTimeout: &timeout}
	number := strings.TrimPrefix(phone, "+86")
	if n.Provider == "pnvs" {
		endpoint = "dypnsapi.aliyuncs.com"
		client, err := pn.NewClient(cfg)
		if err != nil {
			return ErrDelivery
		}
		params, _ := json.Marshal(map[string]string{"code": code, "min": strconv.FormatInt(n.TTL/60, 10)})
		data := string(params)
		res, err := client.SendSmsVerifyCode(&pn.SendSmsVerifyCodeRequest{PhoneNumber: &number, TemplateCode: &template, SignName: &sign, TemplateParam: &data, ValidTime: &n.TTL})
		if err != nil || res == nil || res.Body == nil || res.Body.Code == nil || *res.Body.Code != "OK" {
			return ErrDelivery
		}
		return nil
	}
	client, err := ali.NewClient(cfg)
	if err != nil {
		return ErrDelivery
	}
	params, _ := json.Marshal(map[string]string{"code": code})
	data := string(params)
	number = strings.TrimPrefix(number, "+")
	res, err := client.SendSms(&ali.SendSmsRequest{PhoneNumbers: &number, SignName: &sign, TemplateCode: &template, TemplateParam: &data})
	if err != nil || res == nil || res.Body == nil || res.Body.Code == nil || *res.Body.Code != "OK" {
		return ErrDelivery
	}
	return nil
}

func phoneChallenge(a auth.Account, number string, version int64) verification.Challenge {
	return verification.Challenge{Purpose: "bind-phone", Destination: number, Subject: fmt.Sprintf("%d:%d:%d", a.ID, a.SessionVersion, version)}
}
func (u Users) verifyPhone(ctx context.Context, tx *gorm.DB, a auth.Account, raw, code string) (string, error) {
	n, _, err := u.smsChannel(tx)
	if err != nil {
		return "", err
	}
	if !n.Enabled {
		if code != "" {
			return "", ErrSMSClosed
		}
		return "", nil
	}
	number, err := NormalizePhone(raw, n.International)
	if err != nil {
		return "", verification.ErrInvalid
	}
	return number, u.Codes.ConsumeDigits(ctx, phoneChallenge(a, number, n.Version), code, n.Length)
}
func (u Users) IssuePhone(ctx context.Context, a auth.Account, raw, ip string) error {
	n, secret, err := u.channel(u.DB.WithContext(ctx), "sms", settings.Snapshot)
	if err != nil {
		return err
	}
	if !n.Enabled {
		return auth.ErrForbidden
	}
	return u.sendSMS(ctx, n, secret, a, raw, ip, false)
}
func (u Users) sendSMS(ctx context.Context, n Notifier, secret string, a auth.Account, raw, ip string, test bool) error {
	number, err := NormalizePhone(raw, n.International)
	if err != nil {
		return err
	}
	c, err := u.openCredentials("sms", secret)
	if err != nil {
		return err
	}
	ch := phoneChallenge(a, number, n.Version)
	if test {
		ch.Purpose = "test-sms"
	}
	return u.issueSMS(ctx, n, c, ch, ip, true)
}
func (u Users) issueSMS(ctx context.Context, n Notifier, c channelKeys, ch verification.Challenge, ip string, deliver bool) error {
	number := ch.Destination
	return u.Codes.IssueDigits(ctx, ch, ip, n.TTL, 60, n.Length, func(code string) error {
		if !deliver {
			return nil
		}
		if u.SMSDelivery != nil {
			return u.SMSDelivery(ctx, number, code)
		}
		return n.deliver(ctx, c, number, code)
	})
}
func (u Users) TestNotifier(ctx context.Context, a auth.Account, req, channel, destination, ip string, version int64) error {
	start := time.Now()
	var n Notifier
	var raw string
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, a, SettingsUpdate); err != nil {
			return err
		}
		if channel != "email" && channel != "sms" {
			return ErrNotification
		}
		var err error
		n, raw, err = u.channel(tx, channel, settings.Snapshot)
		if err != nil {
			return err
		}
		if n.Version != version {
			return ErrContentVersion
		}
		if !n.Enabled {
			return ErrNotification
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	// Send outside the database transaction. The HTTP write guard audits failed
	// attempts, so only record success once the provider accepts the message.
	id := int64(1)
	if channel == "sms" {
		id = 2
		err = u.sendSMS(ctx, n, raw, a, destination, ip, true)
	} else {
		err = u.sendTestEmail(ctx, n, raw, destination)
	}
	if err != nil {
		return err
	}
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := auditWrite(u.DB.WithContext(auditCtx), req, a.ID, SettingsUpdate, "NOTIFIER_TEST_REQUEST", id, start); err != nil {
		return ErrNotifierAudit
	}
	return nil
}

func (u Users) sendTestEmail(ctx context.Context, n Notifier, raw, destination string) error {
	creds, err := u.openCredentials("email", raw)
	if err != nil {
		return err
	}
	sender, err := u.smtp(n, creds)
	if err != nil || sender == nil {
		return ErrNotification
	}
	// Use the sender from the versioned snapshot, including a deployment
	// override. Older clients may still specify an explicit test recipient.
	address := sender.FromAddress()
	if destination != "" {
		address, err = normalizeEmail(destination)
		if err != nil {
			return ErrNotification
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err = sender.Send(ctx, mail.Message{To: address, Subject: "Zelior · 测试邮件", Text: "您已成功收到 Zelior 邮件通知器发送的测试邮件。"}); err != nil {
		return ErrDelivery
	}
	return nil
}
