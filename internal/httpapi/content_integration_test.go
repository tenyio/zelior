package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"zelior/internal/system"
)

func TestLegacyCleanupReservation(t *testing.T) {
	f, _ := newAdminFixture(t)
	// More unresolvable entries than one whole batch must not block local jobs.
	if err := f.db.Exec(`INSERT INTO site_object_cleanup(object_key,provider,path,due_at)
		SELECT 'old-'||n,'minio','old/'||n,now()-interval '1 day' FROM generate_series(1,51) n;
		INSERT INTO site_object_cleanup(object_key,provider,path) VALUES('local-test','local','missing-file')`).Error; err != nil {
		t.Fatal(err)
	}
	content := system.Content{DB: f.db, Storage: system.NewObjectStore(t.TempDir())}
	if err := content.CleanObjects(t.Context()); err != nil {
		t.Fatal(err)
	}
	var retained bool
	if err := f.db.Raw(`SELECT count(*)=51 AND bool_and(provider='minio' AND due_at < now())
		FROM site_object_cleanup`).Scan(&retained).Error; err != nil || !retained {
		t.Fatal("legacy jobs changed or local job was blocked", err)
	}
}

func TestSiteMenus(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const base = "/api/v1/site-menus"
	req("GET", base, nil, member, 403)
	req("GET", base, nil, "", 401)
	req("GET", "/api/v1/public/navigation", nil, "", 200)
	f.grantCreator(t, system.SiteMenuList)
	req("GET", base, nil, member, 200)
	entry := system.MenuEntry{ID: "a", Kind: "link", Name: "首页", Icon: "house", URL: "/"}
	child := system.MenuEntry{ID: "b", Parent: "a", Kind: "link", Name: "文档", URL: "https://example.org/guide", NewWindow: true}
	body := system.MenuInput{Name: "导航", Items: []system.MenuEntry{entry, child}}
	req("POST", base, body, member, 403)
	var result struct{ Data string }
	raw := req("POST", base, body, admin, 200)
	if err := json.Unmarshal(raw.Body.Bytes(), &result); err != nil || result.Data == "" {
		t.Fatal("create menu")
	}
	path := base + "/" + result.Data
	body.Version = 1
	req("POST", path+"/primary", body, member, 403)
	req("POST", path+"/primary", body, admin, 200)
	req("PUT", path, body, member, 403)
	req("DELETE", path, map[string]int{"version": 2}, member, 403)
	req("PUT", path, body, admin, 409)
	body.Version = 2
	bad := body
	bad.Items = []system.MenuEntry{child}
	req("PUT", path, bad, admin, 400)
	bad.Items = []system.MenuEntry{{ID: "c", Kind: "link", Name: "bad", URL: "javascript:void(0)"}}
	req("PUT", path, bad, admin, 400)
	for _, invalid := range []string{"<svg>", "https://example.org/icon", "a--b", strings.Repeat("a", 49)} {
		bad.Items = []system.MenuEntry{entry}
		bad.Items[0].Icon = invalid
		req("PUT", path, bad, admin, 400)
	}
	body.Items[1].Icon = "book-open"
	body.Items[1].Name = "指南"
	req("PUT", path, body, admin, 200)
	var tree struct{ Data []system.MenuEntry }
	raw = req("GET", "/api/v1/public/navigation", nil, "", 200)
	if err := json.Unmarshal(raw.Body.Bytes(), &tree); err != nil || len(tree.Data) != 2 || tree.Data[1].Parent != "a" || tree.Data[1].Name != "指南" || tree.Data[0].Icon != "house" || tree.Data[1].Icon != "book-open" {
		t.Fatalf("invalid navigation %v %s", err, raw.Body)
	}
	// Switching the public menu is atomic, including a failed stale switch.
	body.Name = "导航副本"
	body.Items = append(body.Items, system.MenuEntry{ID: "c", Parent: "b", Kind: "page", Name: "个人中心", URL: "/settings"})
	raw = req("POST", base, body, admin, 200)
	if err := json.Unmarshal(raw.Body.Bytes(), &result); err != nil || result.Data == "" {
		t.Fatal("create secondary menu")
	}
	other := base + "/" + result.Data
	setPrimary := func(path string, version, status int) {
		t.Helper()
		req("POST", path+"/primary", map[string]int{"version": version}, admin, status)
	}
	checkNavigation := func(count int) {
		t.Helper()
		raw := req("GET", "/api/v1/public/navigation", nil, "", 200)
		if err := json.Unmarshal(raw.Body.Bytes(), &tree); err != nil || len(tree.Data) != count {
			t.Fatalf("public navigation: %v %s", err, raw.Body)
		}
		for i, item := range tree.Data {
			if item != body.Items[i] {
				t.Fatalf("menu item %d changed: %+v", i, item)
			}
		}
	}
	checkNavigation(2)
	setPrimary(other, 2, 409)
	checkNavigation(2)
	setPrimary(other, 1, 200)
	checkNavigation(3)
	setPrimary(path, 3, 409)
	checkNavigation(3)
	setPrimary(path, 4, 200)
	checkNavigation(2)
	req("DELETE", path, map[string]int{"version": 5}, admin, 200)
	if r := req("GET", "/api/v1/public/navigation", nil, "", 200); !bytes.Contains(r.Body.Bytes(), []byte("[]")) {
		t.Fatal("stale primary menu")
	}
}

func testBucket(t *testing.T) *minio.Client {
	t.Helper()
	ep := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT")
	bucket := os.Getenv("ZELIOR_TEST_MINIO_BUCKET")
	key, secret := os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY")
	if !strings.HasPrefix(ep, "http://127.0.0.1:") || bucket != "zelior-test" {
		t.Fatal("requires isolated MinIO")
	}
	client, err := minio.New(strings.TrimPrefix(ep, "http://"), &minio.Options{Creds: credentials.NewStaticV4(key, secret, "")})
	if err != nil {
		t.Fatal(err)
	}
	if exists, err := client.BucketExists(t.Context(), bucket); err != nil {
		t.Fatal(err)
	} else if !exists {
		if err := client.MakeBucket(t.Context(), bucket, minio.MakeBucketOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func TestAttachmentLibrary(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const base = "/api/v1/attachments"
	req("GET", base, nil, member, 403)
	f.grantCreator(t, system.AttachmentList)
	list := func(query string) system.Library {
		var result struct{ Data system.Library }
		raw := req("GET", base+query, nil, member, 200)
		if err := json.Unmarshal(raw.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	empty := list("")
	if len(empty.Policies) != 1 || empty.Policies[0].Provider != "local" || !empty.Policies[0].Builtin || empty.Minio || empty.Total != 0 {
		t.Fatalf("bad defaults: %+v", empty)
	}
	const groups = "/api/v1/attachment-groups"
	const policies = "/api/v1/storage-policies"
	req("PUT", policies+"/1", system.FolderInput{Name: "本机文件", Version: 1}, admin, 200)
	req("DELETE", policies+"/1", map[string]int{"version": 2}, member, 403)
	rejected := req("DELETE", policies+"/1", map[string]int{"version": 2}, admin, 409)
	if !strings.Contains(rejected.Body.String(), "BUILTIN_POLICY") {
		t.Fatal("renamed built-in policy must remain protected")
	}
	if p := list("").Policies[0]; !p.Builtin || p.Name != "本机文件" || p.Version != 2 {
		t.Fatal("built-in policy must remain editable and retain its version on rejected deletion")
	}
	remote := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") != ""
	req("POST", policies+"/verify", map[string]any{}, admin, 400)
	for _, conn := range []*system.StorageConnection{nil, {}, {Bucket: "example"}} {
		req("POST", policies, system.FolderInput{Name: "未配置", Prefix: "missing", Provider: "minio", Connection: conn}, admin, 400)
	}
	// A legacy policy is unavailable until its first explicit connection is saved.
	if err := f.db.Exec("INSERT INTO site_storage_policy(name, provider, prefix) VALUES ('旧策略','minio','zelior')").Error; err != nil {
		t.Fatal(err)
	}
	if list("").Policies[1].Configured {
		t.Fatal("legacy S3 fallback")
	}
	req("PUT", policies+"/2", system.FolderInput{Name: "未配置", Version: 1}, admin, 400)
	req("POST", groups, map[string]string{"name": "图片"}, member, 403)
	req("POST", groups, map[string]string{"name": "图片"}, admin, 200)
	req("POST", policies, map[string]string{"name": "archive", "provider": "local", "prefix": "../invalid"}, admin, 400)
	req("POST", policies, map[string]string{"name": "archive", "provider": "local", "prefix": "archive/2026"}, admin, 200)
	req("PUT", policies+"/3", map[string]any{"name": "本地存储", "version": 1}, admin, 200)
	if list("").Policies[2].Builtin {
		t.Fatal("custom local policy must not be protected by name")
	}
	req("DELETE", policies+"/3", map[string]int{"version": 2}, admin, 200)
	req("POST", policies+"/verify", map[string]any{}, member, 403)
	req("POST", policies, map[string]any{"name": "限制", "provider": "local", "prefix": "limit", "options": system.PolicyOptions{Hidden: true, Priority: 4}}, admin, 200)
	req("PUT", policies+"/4", system.FolderInput{Name: "模板错误", Version: 1, Options: &system.PolicyOptions{Rename: "custom", Template: "${unknown}"}}, admin, 400)
	if err := f.db.Exec("UPDATE site_storage_policy SET options=options||'{\"max_bytes\":1,\"allowed\":[\"image\"]}'::jsonb WHERE id=4").Error; err != nil {
		t.Fatal(err)
	}

	content := []byte("<html>test</html>")
	upload := func(token string, policy, status int) system.Attachment {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, err := w.CreateFormFile("file", "测试.html")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", fmt.Sprintf("%s?policy_id=%d&group_id=1", base, policy), &buf)
		r.Header.Set("Origin", "http://localhost:8090")
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		f.router.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("upload: %d %s", rec.Code, rec.Body)
		}
		var out struct{ Data system.Attachment }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Data
	}
	upload(member, 1, 403)
	legacy := upload(admin, 4, 200)
	req("POST", base+"/delete", system.FileChange{Items: []system.FileSelection{{ID: legacy.ID, Version: 1}}}, admin, 204)
	req("PUT", policies+"/4", system.FolderInput{Name: "命名", Version: 1, Options: &system.PolicyOptions{Rename: "custom", Template: "${origin-filename}-${random-num:4}", Duplicate: "alphabetic"}}, admin, 200)
	customName := upload(admin, 4, 200)
	if !strings.HasPrefix(customName.Name, "测试-") || len(customName.Name) != len("测试-1234.html") {
		t.Fatal(customName.Name)
	}
	req("POST", base+"/delete", system.FileChange{Items: []system.FileSelection{{ID: customName.ID, Version: 1}}}, admin, 204)
	req("PUT", policies+"/4", map[string]any{"name": "归档", "version": 2, "options": system.PolicyOptions{Rename: "random", Hidden: true, Priority: 4}}, admin, 200)
	renamed := upload(admin, 4, 200)
	if renamed.Name == "测试.html" || !strings.HasSuffix(renamed.Name, ".html") {
		t.Fatal("file not renamed")
	}
	if got := list(""); !got.Policies[2].Options.Hidden || got.Policies[2].Options.Priority != 4 {
		t.Fatalf("bad policy options %+v", got.Policies)
	}
	req("PUT", policies+"/4", map[string]any{"name": "归档", "version": 3, "prefix": "bad/${unknown}"}, admin, 400)
	req("POST", base+"/delete", system.FileChange{Items: []system.FileSelection{{ID: renamed.ID, Version: 1}}}, admin, 204)
	for i, mode := range []string{"alphabetic", "alphanumeric"} {
		req("PUT", policies+"/4", system.FolderInput{Name: "重复测试", Version: int64(3 + i), Options: &system.PolicyOptions{Duplicate: mode}}, admin, 200)
		first, second := upload(admin, 4, 200), upload(admin, 4, 200)
		if first.Name != "测试.html" || !strings.HasPrefix(second.Name, "测试_") || !strings.HasSuffix(second.Name, ".html") || len(second.Name) != len("测试_abcd.html") {
			t.Fatalf("bad duplicate suffix: %s", second.Name)
		}
		req("POST", base+"/delete", system.FileChange{Items: []system.FileSelection{{ID: first.ID, Version: 1}, {ID: second.ID, Version: 1}}}, admin, 204)
	}
	req("DELETE", policies+"/4", map[string]int{"version": 5}, admin, 200)

	if remote {
		testBucket(t)
		ep := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT")
		bucket := os.Getenv("ZELIOR_TEST_MINIO_BUCKET")
		key, secret := os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY")
		req("POST", policies+"/verify", map[string]any{}, admin, 400)
		req("POST", policies+"/verify", map[string]any{"connection": map[string]any{"endpoint": "https://invalid.example/path"}}, admin, 400)
		conn := system.StorageConnection{Bucket: bucket, Endpoint: ep, Style: "path", AccessKey: key, SecretKey: secret, Region: "us-east-1", Agent: "Zelior/1.0"}
		conn.Endpoint += "/"
		req("POST", policies+"/verify", map[string]any{"connection": conn}, admin, 204)
		req("PUT", policies+"/2", system.FolderInput{Name: "已配置", Version: 1, Connection: &conn}, admin, 200)
		if !list("").Policies[1].Configured {
			t.Fatal("configured S3 policy unavailable")
		}
		req("PUT", policies+"/2", system.FolderInput{Name: "清空", Version: 2, Connection: &system.StorageConnection{}}, admin, 400)
		req("POST", policies, system.FolderInput{Name: "对象存储", Prefix: "custom", Provider: "minio", Connection: &conn, Options: &system.PolicyOptions{Duplicate: "reject"}}, admin, 200)
		res := req("GET", base, nil, admin, 200)
		if strings.Contains(res.Body.String(), secret) || strings.Contains(res.Body.String(), `"access_key"`) || !strings.Contains(res.Body.String(), ep) || strings.Contains(res.Body.String(), "\"endpoints\"") || strings.Contains(res.Body.String(), `"default_bucket"`) {
			t.Fatal("connection not properly masked")
		}
		if strings.Contains(req("GET", base, nil, member, 200).Body.String(), ep) {
			t.Fatal("leaked storage settings")
		}
		conn.AccessKey = ""
		conn.SecretKey = ""
		changed := conn
		changed.Endpoint = "https://storage.example.com"
		req("POST", policies+"/verify", map[string]any{"id": "5", "version": 1, "connection": changed}, admin, 400)
		req("POST", policies+"/verify", map[string]any{"id": "5", "version": 1, "connection": conn}, admin, 204)
		req("PUT", policies+"/5", system.FolderInput{Name: "自定义", Version: 1, Connection: &conn}, admin, 200)
		custom := upload(admin, 5, 200)
		upload(admin, 5, 409)
		req("GET", "/api/v1/public/files/"+custom.ObjectKey, nil, "", 200)
		req("POST", base+"/delete", system.FileChange{Items: []system.FileSelection{{ID: custom.ID, Version: 1}}}, admin, 204)
		req("DELETE", policies+"/5", map[string]int{"version": 2}, admin, 200)

	} else {
		upload(admin, 2, 503)
	}
	items := []system.Attachment{upload(admin, 1, 200)}
	if remote {
		items = append(items, upload(admin, 2, 200))
	} else {
		items = append(items, upload(admin, 1, 200))
	}
	for _, it := range items {
		if !strings.HasPrefix(it.PublicPath, "/"+map[int64]string{1: "uploads", 2: "zelior"}[it.PolicyID]+"/"+url.PathEscape("测试")) || !strings.HasSuffix(it.PublicPath, ".html") || !bytes.Equal(req("GET", it.PublicPath, nil, "", 200).Body.Bytes(), content) {
			t.Fatal("invalid public path", it.PublicPath)
		}
		if it.ObjectKey == "" {
			t.Fatal("no object key")
		}
		r := req("GET", "/api/v1/public/files/"+it.ObjectKey, nil, "", 200)
		if !bytes.Equal(r.Body.Bytes(), content) || r.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("bad download %v", r.Header())
		}
	}
	f.grantCreator(t, system.AttachmentGroupManage)
	cascade := map[string]any{"version": 1, "delete_files": true, "file_count": 2}
	req("DELETE", groups+"/1", cascade, member, 403)
	req("DELETE", groups+"/1", map[string]any{"version": 1, "delete_files": true, "file_count": 1}, admin, 409)
	if got := list("?group=1&type=other&q=测试&sort=largest"); got.Total != 2 || len(got.Files) != 2 || got.Groups[0].Count != 2 {
		t.Fatalf("library %+v", got)
	}
	req("DELETE", policies+"/1", map[string]int{"version": 2}, admin, 409)
	edit := system.FileChange{Items: []system.FileSelection{{ID: items[0].ID, Version: 1}}, Name: "updated.html"}
	req("POST", base+"/move", edit, admin, 204)
	req("GET", items[0].PublicPath, nil, "", 200)
	req("GET", items[0].PublicPath+".png", nil, "", 404)
	edit.Items = append(edit.Items, system.FileSelection{ID: items[1].ID, Version: 1})
	edit.Name = ""
	req("POST", base+"/delete", edit, admin, 409)
	edit.Items[0].Version++
	req("POST", base+"/move", edit, member, 403)
	req("POST", base+"/move", edit, admin, 204)
	if list("?group=0").Total != 2 {
		t.Fatal("move failed")
	}
	for i := range edit.Items {
		edit.Items[i].Version++
	}
	req("POST", base+"/delete", edit, member, 403)
	req("POST", base+"/delete", edit, admin, 204)
	for _, it := range items {
		req("GET", it.PublicPath, nil, "", 404)
		req("GET", "/api/v1/public/files/"+it.ObjectKey, nil, "", 404)
	}
	content = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 2<<20)...)
	backend := 1
	if remote {
		backend = 2
	}
	large := upload(admin, backend, 200)
	filePath := large.PublicPath
	r := httptest.NewRequest("GET", filePath, nil)
	r.Header.Set("Range", "bytes=0-7")
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, r)
	if rr.Code != 206 || !bytes.Equal(rr.Body.Bytes(), content[:8]) || rr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("range %d %v", rr.Code, rr.Header())
	}
	cascade["file_count"] = 1
	req("DELETE", groups+"/1", cascade, admin, 200)
	req("GET", filePath, nil, "", 404)
	if err := (system.Content{DB: f.db, Storage: f.storage}).CleanObjects(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left int64
	if err := f.db.Table("site_object_cleanup").Count(&left).Error; err != nil || left != 0 {
		t.Fatalf("cleanup %v %d", err, left)
	}
	req("POST", groups, map[string]string{"name": "待移除"}, member, 200)
	req("DELETE", groups+"/2", map[string]int{"version": 1}, member, 200)
	if list("").Total != 0 {
		t.Fatal("delete failed")
	}
}

func TestExistingAttachmentOnAccountPage(t *testing.T) {
	f, admin := newAdminFixture(t)
	file := f.uploadFile(t, admin, "/api/v1/attachments?policy_id=1", "old.png", []byte("historical"), 200)
	router := gin.New()
	if err := registerFrontend(router, fstest.MapFS{"index.html": {Data: []byte("page")}}, system.Content{DB: f.db, Storage: f.storage}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/console", "/console/users", "/uc", "/uc/messages"} {
		if err := f.db.Exec("UPDATE site_attachment SET public_path=? WHERE id=?", path, file.ID).Error; err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ method, accept, suffix, want string }{
			{"GET", "*/*", "", "historical"}, {"GET", "image/png", "", "historical"}, {"HEAD", "*/*", "", ""},
			{"GET", "text/html", "?attachment=1", "historical"}, {"GET", "text/html", "?id=1", "page"},
		} {
			r := httptest.NewRequest(tc.method, path+tc.suffix, nil)
			r.Header.Set("Accept", tc.accept)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != 200 || w.Body.String() != tc.want || w.Header().Get("Vary") != "Accept" || (tc.method == "HEAD" && w.Header().Get("Content-Length") != "10") {
				t.Fatalf("%s %+v: %d %q %v", path, tc, w.Code, w.Body.String(), w.Header())
			}
		}
		res := f.requester(t)("GET", fmt.Sprintf("/api/v1/attachments/public-links?id=%d", file.ID), nil, admin, 200)
		if !strings.Contains(res.Body.String(), path+"?attachment=1") {
			t.Fatalf("ambiguous share: %s", res.Body)
		}
	}
}

func TestAttachmentPublicLinks(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	const api = "/api/v1/attachments"
	const policy = "/api/v1/storage-policies/1"
	options := &system.PolicyOptions{Duplicate: "alphanumeric"}
	req("PUT", policy, system.FolderInput{Name: "根目录", Prefix: "/", Version: 1, Options: options}, admin, 200)
	name := "照片 #1? 50%.PNG"
	first := f.uploadFile(t, admin, api+"?policy_id=1", name, []byte("first"), 200)
	second := f.uploadFile(t, admin, api+"?policy_id=1", name, []byte("second"), 200)
	if first.PublicPath != "/"+url.PathEscape(name) || second.PublicPath != "/"+url.PathEscape(second.Name) || first.Name == second.Name {
		t.Fatal(first, second)
	}
	for link, want := range map[string]string{first.PublicPath: "first", second.PublicPath: "second"} {
		if res := req("GET", link+"?width=320", nil, "", 200); res.Body.String() != want {
			t.Fatal(link)
		}
		req("HEAD", link, nil, "", 200)
	}
	legacy := "/files/2026/03/2026-03-01-legacy.png"
	if err := f.db.Exec("UPDATE site_attachment SET public_path=? WHERE id=?", legacy, first.ID).Error; err != nil {
		t.Fatal(err)
	}
	if req("GET", legacy, nil, "", 200).Body.String() != "first" {
		t.Fatal("legacy path")
	}
	req("PUT", policy, system.FolderInput{Name: "自定义", Prefix: "gallery", Version: 2, Options: &system.PolicyOptions{Rename: "custom", Template: "cover", Duplicate: "reject"}}, admin, 200)
	custom := f.uploadFile(t, admin, api+"?policy_id=1", "original.png", []byte("custom"), 200)
	if custom.PublicPath != "/gallery/cover.png" {
		t.Fatal(custom)
	}
	f.uploadFile(t, admin, api+"?policy_id=1", "other.png", []byte("duplicate"), 409)
	req("GET", custom.PublicPath, nil, "", 200)
}

func TestAttachmentBucketConflict(t *testing.T) {
	if os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") == "" {
		t.Skip("isolated MinIO required")
	}
	f, admin := newAdminFixture(t)
	client := testBucket(t)
	ctx := t.Context()
	const existing = "external/preserved.txt"
	const bucket = "zelior-test"
	if _, err := client.PutObject(ctx, bucket, existing, strings.NewReader("outside"), 7, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	policy := system.FolderInput{Name: "对象存储", Provider: "minio", Prefix: "external", Connection: &system.StorageConnection{Bucket: bucket, Endpoint: os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT"), Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY"), Region: "us-east-1"}}
	f.requester(t)("POST", "/api/v1/storage-policies", policy, admin, 200)
	f.uploadFile(t, admin, "/api/v1/attachments?policy_id=2", "preserved.txt", []byte("other"), 409)
	if err := (system.Content{DB: f.db, Storage: f.storage}).CleanObjects(ctx); err != nil {
		t.Fatal(err)
	}
	if stat, err := client.StatObject(ctx, bucket, existing, minio.StatObjectOptions{}); err != nil || stat.Size != 7 {
		t.Fatal("external object changed", err)
	}
}

func TestAttachmentUploadDirectories(t *testing.T) {
	f, admin := newAdminFixture(t)
	ctx, req := t.Context(), f.requester(t)
	const policies = "/api/v1/storage-policies"
	const files = "/api/v1/attachments"
	const template = "/files/${year}/${month}/"
	data := []byte("sample data")
	for _, provider := range []string{"local", "minio"} {
		t.Run(provider, func(t *testing.T) {
			var client *minio.Client
			policy := system.FolderInput{Name: provider + "-dates", Provider: provider, Prefix: template, Options: &system.PolicyOptions{Rename: "date-random", RandomLength: 6}}
			if provider == "minio" {
				if os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") == "" {
					t.Skip("isolated MinIO required")
				}
				client = testBucket(t)
				policy.Options.Domain = "http://localhost:9000/zelior/"
				policy.Connection = &system.StorageConnection{Bucket: "zelior-test", Endpoint: os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT"), Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY"), Region: "us-east-1"}
			}
			req("POST", policies, policy, admin, 200)
			var id int64
			if err := f.db.Raw("SELECT id FROM site_storage_policy WHERE name=?", policy.Name).Row().Scan(&id); err != nil {
				t.Fatal(err)
			}
			upload := func() system.Attachment {
				return f.uploadFile(t, admin, fmt.Sprintf("%s?policy_id=%d", files, id), "example.txt", data, 200)
			}
			first := upload()
			dir := first.CreatedAt.Local().Format("files/2006/01/")
			if first.PublicPath != "/"+dir+first.Name || !regexp.MustCompile("^[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z]{6}[.]txt$").MatchString(first.Name) {
				t.Fatal(first)
			}
			path1 := dir + first.ObjectKey
			if client != nil {
				path1 = dir + first.Name
				var base string
				if err := f.db.Raw("SELECT options->>'domain' FROM site_storage_policy WHERE id=?", id).Row().Scan(&base); err != nil || base != "http://localhost:9000/zelior" {
					t.Fatal(base, err)
				}
			}
			req("PUT", fmt.Sprintf("%s/%d", policies, id), system.FolderInput{Name: policy.Name, Prefix: "next/${uuid-no-dash}/${random-num:4}", Version: 1, Options: &system.PolicyOptions{Rename: "custom", Template: "${origin-filename}-${month}"}}, admin, 200)
			second := upload()
			var path2 string
			leaf := second.ObjectKey
			if client != nil {
				leaf = second.Name
			}
			if second.Name != second.CreatedAt.Local().Format("example-01.txt") {
				t.Fatal(second)
			}
			if err := f.db.Raw("SELECT storage_path FROM site_attachment WHERE id=?", second.ID).Row().Scan(&path2); err != nil || !regexp.MustCompile("^next/[0-9a-f]{32}/[0-9]{4}/"+regexp.QuoteMeta(leaf)+"$").MatchString(path2) || second.PublicPath != "/"+filepath.ToSlash(filepath.Dir(path2))+"/"+second.Name {
				t.Fatal("directory not resolved", path2, err)
			}
			paths := []string{path1, path2}
			var selected []system.FileSelection
			for i, file := range []system.Attachment{first, second} {
				selected = append(selected, system.FileSelection{ID: file.ID, Version: file.Version})
				if client == nil {
					got, err := os.ReadFile(filepath.Join(f.storage.Dir, paths[i]))
					if err != nil || !bytes.Equal(got, data) {
						t.Fatal("local path", paths[i], err)
					}
				} else if _, err := client.StatObject(ctx, "zelior-test", paths[i], minio.StatObjectOptions{}); err != nil {
					t.Fatal("MinIO path", paths[i], err)
				}
				for _, url := range []string{file.PublicPath, "/api/v1/public/files/" + file.ObjectKey} {
					if !bytes.Equal(req("GET", url, nil, "", 200).Body.Bytes(), data) {
						t.Fatal("public content changed")
					}
				}
			}
			req("POST", files+"/delete", system.FileChange{Items: selected}, admin, 204)
			if err := (system.Content{DB: f.db, Storage: f.storage}).CleanObjects(ctx); err != nil {
				t.Fatal(err)
			}
			for _, path := range paths {
				if client == nil {
					if _, err := os.Stat(filepath.Join(f.storage.Dir, path)); !os.IsNotExist(err) {
						t.Fatal("local file not removed", err)
					}
				} else if _, err := client.StatObject(ctx, "zelior-test", path, minio.StatObjectOptions{}); minio.ToErrorResponse(err).Code != "NoSuchKey" {
					t.Fatal("MinIO object not removed", err)
				}
			}
		})
	}
}
