package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"zelior/internal/system"
)

// Exercise the URLs over HTTP without a session, including the path-style
// bucket address used by the console. Only the disposable bucket is public.
func TestAttachmentDelivery(t *testing.T) {
	f, admin := newAdminFixture(t)
	ctx := t.Context()
	const linksAPI = "/api/v1/attachments/public-links"
	req := f.requester(t)
	req("GET", linksAPI+"?id=1", nil, "", 401)
	req("GET", linksAPI+"?id=1", nil, f.loginOperator(t), 403)
	req("GET", linksAPI+"?id=-1", nil, admin, 400)
	req("GET", linksAPI+"?id=1", nil, admin, 404)
	site := httptest.NewServer(f.router)
	defer site.Close()
	edge := httptest.NewServer(http.StripPrefix("/cdn", f.router))
	defer edge.Close()
	anon := &http.Client{Timeout: 10 * time.Second}
	get := func(t *testing.T, link string, status int, want []byte) {
		t.Helper()
		res, err := anon.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		got, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status || want != nil && !bytes.Equal(got, want) {
			t.Fatalf("GET %s: status %d, length %d, want %d, length %d: %v", link, res.StatusCode, len(got), status, len(want), err)
		}
	}
	upload := func(t *testing.T, id int64, original string, data []byte) system.Attachment {
		t.Helper()
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		part, err := form.CreateFormFile("file", original)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/attachments?policy_id=%d", site.URL, id), &buf)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+admin)
		req.Header.Set("Origin", "http://localhost:8090")
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out struct{ Data system.Attachment }
		if err = json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 {
			t.Fatalf("upload status %d: %v", res.StatusCode, err)
		}
		return out.Data
	}
	for _, provider := range []string{"local", "minio"} {
		t.Run(provider, func(t *testing.T) {
			const policies = "/api/v1/storage-policies"
			var client *minio.Client
			req := f.requester(t)
			input := system.FolderInput{Provider: provider, Name: "delivery-" + provider, Prefix: "delivery"}
			base := edge.URL + "/cdn"
			bucket := "zelior-test-" + strings.ToLower(rand.Text())
			if provider == "minio" {
				ep := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT")
				if ep == "" {
					t.Skip("isolated MinIO required")
				}
				client = testBucket(t)
				if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := client.SetBucketPolicy(ctx, bucket, ""); err != nil {
						t.Error(err)
					}
				}()
				input.Connection = &system.StorageConnection{Endpoint: ep, Bucket: bucket, Style: "path", Region: "us-east-1", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY")}
				base = ep + "/" + bucket
			}
			req("POST", policies, input, admin, 200)
			var id int64
			if err := f.db.Raw("SELECT id FROM site_storage_policy WHERE name=?", input.Name).Row().Scan(&id); err != nil {
				t.Fatal(err)
			}
			var items []system.FileSelection
			if provider == "minio" {
				req("POST", "/api/v1/attachment-groups", map[string]string{"name": "ADMIN"}, admin, 200)
				clip := make([]byte, 1887437)
				copy(clip, []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"))
				video := f.uploadFile(t, admin, fmt.Sprintf("/api/v1/attachments?policy_id=%d&group_id=1", id), "11.mp4", clip, 200)
				if video.MediaType != "video/mp4" || video.GroupID == nil || *video.GroupID != 1 || video.SizeBytes != int64(len(clip)) {
					t.Fatal("wrong video properties", video)
				}
				get(t, site.URL+video.PublicPath, 200, clip)
				req("POST", "/api/v1/attachments/delete", system.FileChange{Items: []system.FileSelection{{ID: video.ID, Version: video.Version}}}, admin, 204)
			}
			var links []string
			for i, tc := range []struct{ mode, pattern string }{
				{"keep", "示例 [+]#%[?]"},
				{"origin-random", "示例 [+]#%[?]-[a-z]{6}"},
				{"custom", "photo-[0-9]{4}-[0-9]{2}-[0-9]{4}"},
				{"uuid", "[a-f0-9-]{36}"},
				{"timestamp-ms", "[0-9]{13}"},
				{"date-random", "[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z]{6}"},
				{"datetime-random", "[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}-[a-z]{6}"},
				{"alphabetic", "[a-z]{6}"},
			} {
				prefix := "/photos/${year}/${month}/"
				if i == 0 {
					prefix = "/"
				}
				opts := &system.PolicyOptions{Domain: base + "/", Rename: tc.mode, RandomLength: 6, Template: "photo-${year}-${month}-${random-num:4}", Duplicate: "alphabetic"}
				req("PUT", fmt.Sprintf("%s/%d", policies, id), system.FolderInput{Name: input.Name, Prefix: prefix, Options: opts, Version: int64(i + 1)}, admin, 200)
				data := []byte(provider + " " + tc.mode)
				file := upload(t, id, "示例 +#%?.TXT", data)
				if !regexp.MustCompile("^" + tc.pattern + "[.]TXT$").MatchString(file.Name) {
					t.Fatalf("%s: %s", tc.mode, file.Name)
				}
				dir := "/"
				if i > 0 {
					dir = file.CreatedAt.Local().Format("/photos/2006/01/")
				}
				if file.PublicPath != dir+url.PathEscape(file.Name) {
					t.Fatalf("wrong path %q", file.PublicPath)
				}
				var lib struct{ Data system.Library }
				if err := json.Unmarshal(req("GET", "/api/v1/attachments", nil, admin, 200).Body.Bytes(), &lib); err != nil {
					t.Fatal(err)
				}
				var domain string
				for _, p := range lib.Data.Policies {
					if p.ID == id {
						domain = p.Options.Domain
					}
				}
				if domain != base {
					t.Fatalf("binding %q != %q", domain, base)
				}
				get(t, site.URL+file.PublicPath, 200, data)
				link := domain + file.PublicPath
				checkLink := func(want string) {
					t.Helper()
					var result struct{ Data map[int64]string }
					response := req("GET", fmt.Sprintf("/api/v1/attachments/public-links?id=%d", file.ID), nil, admin, 200)
					if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data[file.ID] != want {
						t.Fatalf("link %q want %q: %v", result.Data[file.ID], want, err)
					}
				}
				if client != nil && i == 0 {
					get(t, link, 403, nil)
					checkLink(file.PublicPath)
					policy := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`, bucket)
					if err := client.SetBucketPolicy(ctx, bucket, policy); err != nil {
						t.Fatal(err)
					}
				}
				checkLink(link)
				get(t, link, 200, data)
				if client == nil {
					got, err := os.ReadFile(filepath.Join(f.storage.Dir, dir, file.ObjectKey))
					if err != nil || !bytes.Equal(got, data) {
						t.Fatal("local storage", err)
					}
				}
				items = append(items, system.FileSelection{ID: file.ID, Version: file.Version})
				links = append(links, link)
			}
			get(t, links[0], 200, []byte(provider+" keep"))
			var selected struct{ Data map[int64]string }
			query := url.Values{}
			for _, item := range items {
				query.Add("id", fmt.Sprint(item.ID))
			}
			res := req("GET", linksAPI+"?"+query.Encode(), nil, admin, 200)
			if err := json.Unmarshal(res.Body.Bytes(), &selected); err != nil {
				t.Fatal(err)
			}
			for i, item := range items {
				if selected.Data[item.ID] != links[i] {
					t.Fatal("wrong link in batch", item.ID)
				}
			}
			req("POST", "/api/v1/attachments/delete", system.FileChange{Items: items}, admin, 204)
			if err := (system.Content{DB: f.db, Storage: f.storage}).CleanObjects(ctx); err != nil {
				t.Fatal(err)
			}
			for _, link := range links {
				get(t, link, 404, nil)
			}
		})
	}
}
