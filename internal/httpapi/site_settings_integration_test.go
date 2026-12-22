package httpapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"zelior/internal/system"
)

func (f *integrationFixture) uploadFile(t *testing.T, user, url, name string, content []byte, status int) system.Attachment {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", url, &buf)
	r.Header.Set("Authorization", "Bearer "+user)
	r.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, r)
	if rec.Code != status {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var out struct{ Data system.Attachment }
	if err = json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Data
}

func (f *integrationFixture) checkUserAvatar(t *testing.T, admin, expected string) {
	t.Helper()
	req := f.requester(t)
	var users struct{ Data []system.User }
	if err := json.Unmarshal(req("GET", "/api/v1/users", nil, admin, 200).Body.Bytes(), &users); err != nil || len(users.Data) != 2 {
		t.Fatalf("list after avatar upload: %v, %d users", err, len(users.Data))
	}
	var found bool
	for _, row := range users.Data {
		if row.Username != "operator" {
			if row.Avatar != "" {
				t.Fatal("another user inherited the uploaded avatar")
			}
			continue
		}
		found = true
		var detail struct{ Data system.User }
		path := fmt.Sprintf("/api/v1/users/%d", row.ID)
		if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if row.Avatar != expected || detail.Data.Avatar != expected {
			t.Fatal("avatar differs between profile, user list and detail")
		}
	}
	if !found {
		t.Fatal("missing operator")
	}
}

func TestSiteSettings(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	req := f.requester(t)
	const opts = "/api/v1/settings/attachments"
	const notify = "/api/v1/settings/notifications"
	const personal = "/api/v1/me/attachment-options"
	const me = "/api/v1/me"
	const phone = "/api/v1/me/phone-code"
	f.seedProfileEmails(t)
	f.grantCreator(t, system.ParameterList, system.ParameterUpdate)
	req("GET", opts, nil, user, 403)
	req("GET", notify, nil, user, 403)
	req("GET", opts, nil, admin, 200)
	req("POST", "/api/v1/attachment-groups", map[string]string{"name": "个人上传"}, admin, 200)
	defaults := map[string]any{"version": 1, "admin_policy": "1", "admin_group": "1", "personal_policy": "1", "personal_group": "1", "avatar_policy": "1"}
	req("PUT", opts, defaults, user, 403)
	upload := func(purpose string, content []byte, status int) system.Attachment {
		return f.uploadFile(t, user, me+"/attachments?purpose="+purpose+"&policy_id=2&group_id=9", "avatar.png", content, status)
	}
	upload("personal", []byte("text"), 403)
	req("PUT", opts, defaults, admin, 204)
	req("PUT", opts, defaults, admin, 409)
	req("DELETE", "/api/v1/attachment-groups/1", map[string]int{"version": 1}, admin, 409)
	req("DELETE", "/api/v1/storage-policies/1", map[string]int{"version": 1}, admin, 409)
	upload("avatar", []byte("invalid"), 400)
	var pixel bytes.Buffer
	if err := png.Encode(&pixel, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	f.checkAttachmentCount(t, admin, 0)
	file := upload("personal", pixel.Bytes(), 200)
	f.checkAttachmentCount(t, admin, 1)
	if file.PolicyID != 1 || file.GroupID == nil || *file.GroupID != 1 {
		t.Fatal("personal default ignored")
	}
	avatar := upload("avatar", pixel.Bytes(), 200)
	f.checkAttachmentCount(t, admin, 1)
	if avatar.GroupID != nil || !strings.Contains(req("GET", personal, nil, user, 200).Body.String(), avatar.PublicPath) || strings.Contains(req("GET", personal, nil, admin, 200).Body.String(), avatar.PublicPath) {
		t.Fatal("avatar scope")
	}
	if !strings.Contains(req("GET", me, nil, user, 200).Body.String(), avatar.PublicPath) {
		t.Fatal("missing avatar on account")
	}
	f.checkUserAvatar(t, admin, avatar.PublicPath)
	req("GET", "/api/v1/public/files/"+avatar.ObjectKey, nil, "", 200)
	req("GET", "/api/v1/attachments", nil, user, 403)
	mail := map[string]any{"version": 1, "destination": "test@example.com"}
	req("POST", notify+"/email/test", mail, user, 403)
	req("POST", notify+"/email/test", mail, admin, 204)
	if f.mailbox.last.To != "test@example.com" {
		t.Fatal("mail delivery")
	}
	req("PUT", notify+"/email", map[string]any{"version": 1, "enabled": false}, admin, 204)
	if strings.Contains(req("GET", "/api/v1/auth/email-options", nil, "", 200).Body.String(), `"available":true`) {
		t.Fatal("disabled channel remained active")
	}
	custom := map[string]any{"version": 2, "enabled": true, "mode": "tls", "host": "smtp.example.test", "port": 465, "from": "me@example.test", "username": "me", "secret": "sample-password"}
	req("PUT", notify+"/email", custom, admin, 204)
	delete(custom, "secret")
	custom["version"] = 3
	custom["name"] = "发件人"
	req("PUT", notify+"/email", custom, admin, 204)
	custom["version"] = 4
	custom["host"] = "other.example.test"
	req("PUT", notify+"/email", custom, admin, 400)
	sms := map[string]any{"version": 1, "enabled": true, "provider": "aliyun", "region": "cn-hangzhou", "signature": "示例", "template": "SMS_123", "length": 8, "ttl": 300, "access_id": "sample-id", "secret": "sample-secret"}
	req("PUT", notify+"/sms", sms, user, 403)
	req("PUT", notify+"/sms", sms, admin, 204)
	req("PUT", notify+"/sms", sms, admin, 409)
	data := req("GET", notify, nil, admin, 200).Body.String()
	var plain int
	if err := f.db.Raw("SELECT count(*) FROM sys_config c LEFT JOIN sys_secret s ON s.name=c.secret_ref WHERE c.type='notification' AND (c.value::text LIKE '%sample-%' OR s.ciphertext LIKE '%sample-%')").Row().Scan(&plain); err != nil || plain > 0 || strings.Contains(data, "sample-") || strings.Count(data, `"has_secret":true`) != 2 {
		t.Fatal("credential handling", err)
	}
	req("POST", phone, map[string]string{"phone": "+85255550123"}, user, 400)
	number := "13800000000"
	change := map[string]string{"phone_number": number}
	req("PATCH", me, change, user, 400)
	req("POST", phone, map[string]string{"phone": number}, user, 204)
	if len(f.smsCode) != 8 {
		t.Fatal("code length")
	}
	req("POST", phone, map[string]string{"phone": number}, user, 429)
	change["phone_code"] = f.smsCode
	req("PATCH", me, change, admin, 400)
	req("PATCH", me, change, user, 200)
}

// An in-process loopback SMTP sink exercises the live override without delivering mail.
func (f *integrationFixture) checkNotifierAudit(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	var results []string
	err := f.db.Raw("SELECT result FROM sys_operation_log WHERE request_id=? AND target_type='NOTIFIER_TEST_REQUEST' ORDER BY id", rec.Header().Get("X-Request-ID")).Scan(&results).Error
	if err != nil || len(results) != 1 || results[0] != want {
		t.Fatalf("notification test audit: got %v, want only %s, error %v", results, want, err)
	}
}

func TestSMTPOverride(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	body := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, _ = fmt.Fprint(conn, "220 localhost\r\n")
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			switch scanner.Text() {
			case "QUIT":
				_, _ = fmt.Fprint(conn, "221 bye\r\n")
				return
			case "DATA":
				_, _ = fmt.Fprint(conn, "354 enter message\r\n")
				var msg strings.Builder
				for scanner.Scan() && scanner.Text() != "." {
					msg.WriteString(scanner.Text() + "\n")
				}
				body <- msg.String()
			}
			_, _ = fmt.Fprint(conn, "250 ok\r\n")
		}
	}()
	const url = "/api/v1/settings/notifications/email"
	settings := map[string]any{"version": 1, "enabled": true, "mode": "local", "host": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port, "from": "test@example.test", "name": "Example"}
	req("PUT", url, settings, admin, 204)
	test := map[string]any{"version": 2}
	f.checkNotifierAudit(t, req("POST", url+"/test", test, admin, 204), "SUCCESS")
	select {
	case msg := <-body:
		if !strings.Contains(msg, "Example") || !strings.Contains(msg, "To: test@example.test\n") || !strings.Contains(msg, "测试邮件") {
			t.Fatal("missing SMTP headers")
		}
	case <-time.After(time.Second):
		t.Fatal("SMTP override was not applied")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	f.checkNotifierAudit(t, req("POST", url+"/test", test, admin, 503), "FAILURE")
	req("PUT", url, map[string]any{"version": 2, "server_default": true}, admin, 204)
	req("POST", url+"/test", test, admin, 409)
	test["version"] = 3
	req("POST", url+"/test", test, admin, 204)
	if f.mailbox.last.To != f.mailbox.FromAddress() {
		t.Fatal("deployment sender not restored")
	}
}

func TestPersonalLinkIcons(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	req := f.requester(t)
	const upload = "/api/v1/me/attachments?purpose=link-icon"
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	f.uploadFile(t, user, upload, "link.png", img.Bytes(), 403)
	req("PUT", "/api/v1/settings/attachments", map[string]any{"version": 1, "personal_policy": "1"}, admin, 204)
	f.uploadFile(t, user, upload, "bad.png", []byte("not an image"), 400)
	picture := f.uploadFile(t, user, upload, "link.png", img.Bytes(), 200)
	if err := f.db.Exec("UPDATE sys_user SET email='demo@example.org' WHERE username='operator'").Error; err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"profile_links": []string{"https://example.org"}, "profile_link_icons": []string{picture.PublicPath}}
	req("PATCH", "/api/v1/me", body, admin, 400)
	req("PATCH", "/api/v1/me", body, user, 200)
	var saved struct {
		Data struct {
			Icons  []string `json:"profile_link_icons"`
			Avatar string   `json:"avatar"`
		}
	}
	if err := json.Unmarshal(req("GET", "/api/v1/me", nil, user, 200).Body.Bytes(), &saved); err != nil || len(saved.Data.Icons) != 1 || saved.Data.Icons[0] != picture.PublicPath || saved.Data.Avatar != "" {
		t.Fatalf("profile icon did not persist: %+v %v", saved, err)
	}
	if !bytes.Equal(req("GET", picture.PublicPath, nil, "", 200).Body.Bytes(), img.Bytes()) {
		t.Fatal("icon content mismatch")
	}
	body["profile_link_icons"] = []string{""}
	req("PATCH", "/api/v1/me", body, user, 200)
}

func TestUploadSettingsMatrix(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	req := f.requester(t)
	const adminFiles = "/api/v1/attachments"
	const personal = "/api/v1/me/attachments?purpose=personal"
	const avatar = "/api/v1/me/attachments?purpose=avatar"
	const options = "/api/v1/me/attachment-options"
	const defaults = "/api/v1/settings/attachments"
	const policies = "/api/v1/storage-policies"
	const groups = "/api/v1/attachment-groups"
	const public = "/api/v1/public/files/"
	req("GET", defaults, nil, "", 401)
	req("GET", options, nil, "", 401)
	req("POST", groups, map[string]string{"name": "管理端"}, admin, 200)
	req("POST", groups, map[string]string{"name": "会员"}, admin, 200)
	remote := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") != ""
	if remote {
		conn := system.StorageConnection{Bucket: "zelior-test", Endpoint: os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT"), Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY"), Region: "us-east-1"}
		req("POST", policies, system.FolderInput{Name: "已配置", Prefix: "zelior", Provider: "minio", Connection: &conn}, admin, 200)
	} else {
		req("POST", policies, system.FolderInput{Name: "备用", Prefix: "reserve", Provider: "local"}, admin, 200)
	}
	req("POST", policies, system.FolderInput{Name: "头像专用", Provider: "local", Prefix: "members/images"}, admin, 200)
	req("POST", policies, system.FolderInput{Name: "文档专用", Provider: "local", Prefix: "members/docs"}, admin, 200)
	req("POST", policies, system.FolderInput{Name: "已隐藏", Provider: "local", Prefix: "hidden", Options: &system.PolicyOptions{Hidden: true}}, admin, 200)
	var client *minio.Client
	target := "1"
	if remote {
		client = testBucket(t)
		target = "2"
	}
	config := map[string]any{"version": 1, "admin_policy": "1", "admin_group": "1", "personal_policy": target, "personal_group": "2", "avatar_policy": "3"}
	req("PUT", defaults, config, admin, 204)
	library := func(token string) system.Library {
		var result struct{ Data system.Library }
		if err := json.Unmarshal(req("GET", adminFiles, nil, token, 200).Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	checkDefaults := func(list system.Library, p, g int64) {
		t.Helper()
		if list.AdminPolicy == nil || *list.AdminPolicy != p || list.AdminGroup == nil || *list.AdminGroup != g {
			t.Fatalf("wrong library defaults: %v %v", list.AdminPolicy, list.AdminGroup)
		}
	}
	checkDefaults(library(admin), 1, 1)
	f.grantCreator(t, system.AttachmentList, system.AttachmentUpload, system.AttachmentPolicyManage, system.AttachmentGroupManage)
	checkDefaults(library(user), 1, 1)
	req("GET", defaults, nil, user, 403)
	req("PUT", defaults, config, user, 403)
	req("DELETE", groups+"/2", map[string]any{"version": 1, "delete_files": true}, user, 409)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	verify := func(item system.Attachment, policy string, group int64, prefix string, content []byte) {
		t.Helper()
		if strconv.FormatInt(item.PolicyID, 10) != policy || group == 0 && item.GroupID != nil || group != 0 && (item.GroupID == nil || *item.GroupID != group) {
			t.Fatalf("wrong policy/group: %+v", item)
		}
		if !strings.HasPrefix(item.PublicPath, "/"+prefix+"/") || !bytes.Equal(req("GET", item.PublicPath, nil, "", 200).Body.Bytes(), content) || !bytes.Equal(req("GET", public+item.ObjectKey, nil, "", 200).Body.Bytes(), content) {
			t.Fatal("public content mismatch")
		}
		if policy == "2" {
			stat, err := client.StatObject(t.Context(), "zelior-test", prefix+"/"+item.Name, minio.StatObjectOptions{})
			if err != nil || stat.Size != int64(len(content)) {
				t.Fatalf("MinIO object: %v (%d)", err, stat.Size)
			}
		} else {
			b, err := os.ReadFile(filepath.Join(f.storage.Dir, prefix, item.ObjectKey))
			if err != nil || !bytes.Equal(b, content) {
				t.Fatalf("local content: %v", err)
			}
		}
	}
	managed := f.uploadFile(t, user, adminFiles+"?policy_id=1&group_id=1", "管理端.png", img.Bytes(), 200)
	verify(managed, "1", 1, "uploads", img.Bytes())
	// The same account now has only a personal role.
	if err := f.db.Exec("UPDATE sys_role SET disallow_console=true WHERE code IN ('creator','reader')").Error; err != nil {
		t.Fatal(err)
	}
	if f.readAccess(t, user).CanAccessConsole {
		t.Fatal("personal role still has console")
	}
	req("GET", adminFiles, nil, user, 403)
	f.uploadFile(t, user, adminFiles+"?policy_id=1", "文件.png", img.Bytes(), 403)
	file := f.uploadFile(t, user, personal+"&group_id=1&policy_id=3", "个人.png", img.Bytes(), 200)
	prefix := map[string]string{"1": "uploads", "2": "zelior"}[target]
	verify(file, target, 2, prefix, img.Bytes())
	first := f.uploadFile(t, user, avatar, "头像.png", img.Bytes(), 200)
	verify(first, "3", 0, "members/images", img.Bytes())
	f.checkUserAvatar(t, admin, first.PublicPath)
	config["version"] = 2
	config["personal_policy"] = "4"
	config["personal_group"] = nil
	config["avatar_policy"] = target
	config["admin_policy"] = target
	config["admin_group"] = "2"
	req("PUT", defaults, config, admin, 204)
	p, _ := strconv.ParseInt(target, 10, 64)
	checkDefaults(library(admin), p, 2)
	verify(f.uploadFile(t, user, personal, "跨类型.png", img.Bytes(), 200), "4", 0, "members/docs", img.Bytes())
	doc := []byte("public document")
	verify(f.uploadFile(t, user, personal, "新文件.txt", doc, 200), "4", 0, "members/docs", doc)
	next := f.uploadFile(t, user, avatar, "新头像.png", img.Bytes(), 200)
	verify(next, target, 0, prefix, img.Bytes())
	f.checkUserAvatar(t, admin, next.PublicPath)
	profile := func() string { return req("GET", "/api/v1/me", nil, user, 200).Body.String() }
	if got := profile(); !strings.Contains(got, next.PublicPath) || strings.Contains(got, first.PublicPath) {
		t.Fatal("avatar replacement not reflected")
	}
	f.uploadFile(t, user, avatar, "invalid.png", []byte("invalid"), 400)
	if !strings.Contains(profile(), next.PublicPath) {
		t.Fatal("failed upload changed avatar")
	}
	f.checkUserAvatar(t, admin, next.PublicPath)
	req("PUT", defaults, map[string]any{"version": 3, "personal_policy": "5"}, admin, 503)
	req("PUT", defaults, map[string]any{"version": 3, "personal_group": "1"}, admin, 400)
	req("PUT", defaults, map[string]any{"version": 3, "admin_group": "789"}, admin, 409)
	req("PUT", defaults, map[string]any{"version": 3}, admin, 204)
	f.uploadFile(t, user, personal, "关闭.png", img.Bytes(), 403)
	f.uploadFile(t, user, avatar, "关闭.png", img.Bytes(), 403)
	if !strings.Contains(profile(), next.PublicPath) {
		t.Fatal("closing upload removed avatar")
	}
	for _, avatarFile := range []system.Attachment{first, next} {
		for _, item := range library(admin).Files {
			if item.ID == avatarFile.ID {
				t.Fatal("avatar listed")
			}
		}
		req("POST", adminFiles+"/delete", system.FileChange{Items: []system.FileSelection{{ID: avatarFile.ID, Version: avatarFile.Version}}}, admin, 409)
		req("GET", public+avatarFile.ObjectKey, nil, "", 200)
	}
	if !strings.Contains(profile(), next.PublicPath) {
		t.Fatal("missing avatar")
	}
	t.Run("any available policy can store avatars", func(t *testing.T) {
		req := f.requester(t)
		req("PUT", defaults, map[string]any{"version": 4, "avatar_policy": "4"}, admin, 204)
	})
}

func TestDefaultPolicyEdits(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	const policies = "/api/v1/storage-policies"
	const defaults = "/api/v1/settings/attachments"
	req("PUT", defaults, map[string]any{"version": 1, "avatar_policy": "1"}, admin, 204)
	t.Run("protect the default policy from hiding", func(t *testing.T) {
		f.requester(t)("PUT", policies+"/1", system.FolderInput{Name: "图片", Version: 1, Options: &system.PolicyOptions{Hidden: true}}, admin, 409)
	})
	if os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") == "" {
		return
	}
	testBucket(t)
	conn := system.StorageConnection{Bucket: "zelior-test", Endpoint: os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT"), Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY"), Region: "us-east-1"}
	req("POST", policies, system.FolderInput{Name: "独立连接", Prefix: "independent", Provider: "minio", Connection: &conn}, admin, 200)
	req("PUT", defaults, map[string]any{"version": 2, "personal_policy": "2"}, admin, 204)
	conn.AccessKey = ""
	conn.SecretKey = ""
	change := system.FolderInput{Name: "独立连接", Version: 1, Connection: &conn, Options: &system.PolicyOptions{Rename: "uuid"}}
	req("PUT", policies+"/2", change, admin, 200)
	change.Version = 2
	conn.Bucket = "different-bucket"
	req("PUT", policies+"/2", change, admin, 409)
}

func TestNotificationSettingsMatrix(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	req := f.requester(t)
	const base = "/api/v1/settings/notifications"
	const sms = base + "/sms"
	const email = base + "/email"
	const phone = "/api/v1/me/phone-code"
	f.seedProfileEmails(t)
	const options = "/api/v1/me/attachment-options"
	const me = "/api/v1/me"
	read := func() system.NotificationSettings {
		t.Helper()
		var out struct{ Data system.NotificationSettings }
		res := req("GET", base, nil, admin, 200)
		if strings.Contains(res.Body.String(), "sample-key") || strings.Contains(res.Body.String(), "sample-secret") {
			t.Fatal("credential returned in response")
		}
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Data
	}
	enabled := func(want bool) {
		t.Helper()
		var out struct{ Data system.PersonalOptions }
		if err := json.Unmarshal(req("GET", options, nil, user, 200).Body.Bytes(), &out); err != nil || out.Data.SMS != want {
			t.Fatalf("profile SMS state %v, want %v (err=%v)", out.Data.SMS, want, err)
		}
	}
	enabled(false)
	f.grantCreator(t, system.ParameterList, system.ParameterUpdate, system.AttachmentList, system.AttachmentPolicyManage)
	mail := map[string]any{"version": 1, "enabled": true, "mode": "starttls", "host": "smtp.example.test", "port": 587, "from": "from@example.test", "name": "测试通知", "username": "test", "secret": "sample-secret"}
	message := map[string]any{"version": 1, "enabled": true, "provider": "tencent", "app_id": "12345", "region": "ap-guangzhou", "signature": "示例", "template": "123", "length": 4, "ttl": 120, "access_id": "sample-key", "secret": "sample-secret", "international": true, "global_template": "201", "global_signature": "Example"}
	destination := map[string]any{"version": 1, "destination": "+85255550123"}
	for _, role := range []string{"delegated", "personal"} {
		if role == "personal" {
			if err := f.db.Exec("UPDATE sys_role SET disallow_console=true WHERE code IN ('reader','creator')").Error; err != nil {
				t.Fatal(err)
			}
		}
		req("GET", base, nil, user, 403)
		req("PUT", sms, message, user, 403)
		req("PUT", email, mail, user, 403)
		req("POST", sms+"/test", destination, user, 403)
		req("POST", email+"/test", map[string]int{"version": 1}, user, 403)
		req("GET", "/api/v1/settings/attachments", nil, user, 403)
		req("PUT", "/api/v1/settings/attachments", map[string]int{"version": 1}, user, 403)
	}
	if n := read(); n.SMS.Version != 1 || n.Email.Version != 1 || f.smsCode != "" {
		t.Fatal("forbidden request mutated settings")
	}
	req("GET", base, nil, "", 401)
	req("POST", phone, map[string]any{"phone": "13800000123"}, user, 403)
	req("PUT", sms, message, admin, 204)
	enabled(true)
	req("PUT", email, mail, admin, 204)
	n := read()
	if n.Email.Version != 2 || n.Email.Name != "测试通知" || !n.Email.HasSecret || n.Email.Mode != "starttls" || n.SMS.Provider != "tencent" || n.SMS.AppID != "12345" || !n.SMS.HasSecret || !n.SMS.International || n.SMS.GlobalTemplate != "201" {
		t.Fatal("settings round trip")
	}
	req("POST", sms+"/test", map[string]int{"version": 2}, admin, 400)
	req("POST", sms+"/test", destination, admin, 409)
	destination["version"] = 2
	f.checkNotifierAudit(t, req("POST", sms+"/test", map[string]any{"version": 2, "destination": "bad"}, admin, 400), "FAILURE")
	f.checkNotifierAudit(t, req("POST", sms+"/test", destination, admin, 204), "SUCCESS")
	f.checkNotifierAudit(t, req("POST", sms+"/test", destination, admin, 429), "FAILURE")
	if len(f.smsCode) != 4 {
		t.Fatal("test message length")
	}
	req("PATCH", me, map[string]string{"phone_number": "+85255550123", "phone_code": f.smsCode}, admin, 400)
	delete(message, "access_id")
	delete(message, "secret")
	message["version"] = 2
	message["length"] = 6
	req("PUT", sms, message, admin, 204)
	req("POST", phone, map[string]string{"phone": "13800000123"}, user, 204)
	pending := f.smsCode
	if len(pending) != 6 {
		t.Fatal("configuration change did not apply")
	}
	message["provider"] = "pnvs"
	message["region"] = "cn-hangzhou"
	message["version"] = 3
	message["international"] = false
	req("PUT", sms, message, admin, 400)
	message["access_id"] = "sample-key"
	message["secret"] = "sample-secret"
	message["ttl"] = 119
	req("PUT", sms, message, admin, 400)
	message["ttl"] = 120
	req("PUT", sms, message, admin, 204)
	req("PATCH", me, map[string]string{"phone_number": "13800000123", "phone_code": pending}, user, 400)
	req("POST", phone, map[string]string{"phone": "13800000124"}, user, 204)
	req("PATCH", me, map[string]string{"phone_number": "13800000124", "phone_code": f.smsCode}, user, 200)
	if n := read(); n.SMS.Provider != "pnvs" || n.Email.Version != 2 || n.SMS.Version != 4 {
		t.Fatal("independent channel versions")
	}
	req("PUT", sms, map[string]any{"version": 4, "enabled": false, "clear_secret": true}, admin, 204)
	enabled(false)
	req("PUT", email, map[string]any{"version": 2, "enabled": false, "clear_secret": true}, admin, 204)
	if n := read(); n.Email.Enabled || n.Email.HasSecret || n.SMS.Enabled || n.SMS.HasSecret {
		t.Fatal("clearing credentials")
	}
	var remaining int
	if err := f.db.Raw("SELECT count(*) FROM sys_secret WHERE name IN ('notification.sms','notification.email')").Row().Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("cleared credentials still present", remaining, err)
	}
	req("POST", sms+"/test", map[string]any{"version": 5, "destination": "13800000234"}, admin, 400)
	req("POST", email+"/test", map[string]any{"version": 3, "destination": "sink@example.test"}, admin, 400)
}
