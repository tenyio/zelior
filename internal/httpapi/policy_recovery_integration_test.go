package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"zelior/internal/system"
)

type policyResponse struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (r *policyResponse) SetWriteDeadline(deadline time.Time) error {
	r.deadline = deadline
	return nil
}

func TestS3PolicyRecovery(t *testing.T) {
	ep := os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT")
	if ep == "" {
		t.Skip("isolated MinIO required")
	}
	testBucket(t)
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	ctx := t.Context()
	actor, _, err := f.service.Authenticate(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	const policies = "/api/v1/storage-policies"
	conn := system.StorageConnection{Endpoint: ep, Bucket: "zelior-test", Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY")}
	in := system.FolderInput{Name: "MinIO", Provider: "minio", Prefix: "recovery", Connection: &conn, Options: &system.PolicyOptions{Domain: ep + "/zelior-test", Rename: "uuid"}}
	req("POST", policies, in, admin, 200)
	req("PUT", "/api/v1/settings/attachments", map[string]any{"version": 1, "avatar_policy": "2"}, admin, 204)
	var pixel bytes.Buffer
	if err := png.Encode(&pixel, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	avatar := f.uploadFile(t, admin, "/api/v1/me/attachments?purpose=avatar", "avatar.png", pixel.Bytes(), 200)

	// Restart with a different application key and the same database and bucket.
	store := system.NewObjectStore(t.TempDir())
	content := system.Content{DB: f.db, Storage: store}
	probe := system.ProbeInput{ID: 2, Version: 1, Connection: &conn}
	if err := content.Probe(ctx, actor, probe); err != nil {
		t.Fatal(err)
	}
	probe.Version++
	if err := content.Probe(ctx, actor, probe); !errors.Is(err, system.ErrContentVersion) {
		t.Fatal("stale probe", err)
	}
	probe.Version--
	if err := content.Storage.ConfigurePolicies("", bytes.Repeat([]byte{9}, 32)); err != nil {
		t.Fatal(err)
	}
	in.Version = 1
	save := func(want error) {
		t.Helper()
		_, err := content.Folder(ctx, actor, "recover-policy", system.AttachmentPolicyManage, 2, in, false)
		if !errors.Is(err, want) {
			t.Fatalf("save: got %v, want %v", err, want)
		}
	}
	sk := conn.SecretKey
	conn.SecretKey = ""
	save(system.ErrPolicyCredentials)
	conn.SecretKey = sk
	conn.Bucket = "wrong-bucket"
	in.Options.Domain = ep + "/wrong-bucket"
	save(system.ErrPolicyRecovery)
	conn.Bucket = "zelior-test"
	in.Options.Domain = ep + "/zelior-test"
	// Even an accessible bucket cannot replace an existing avatar if its
	// upload identity doesn't match the database.
	changeID := func(key string) {
		if err := f.db.Exec("UPDATE site_attachment SET object_key=? WHERE id=?", key, avatar.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	changeID("aaaaaaaaaaaaaaaaaaaaaaaaaa")
	save(system.ErrPolicyRecovery)
	changeID(avatar.ObjectKey)
	save(nil)
	save(system.ErrContentVersion)
	probe.Version = 2
	probe.Connection = &system.StorageConnection{Endpoint: ep, Bucket: "zelior-test", Style: "path"}
	if err := content.Probe(ctx, actor, probe); err != nil {
		t.Fatal(err)
	}
	_, file, err := content.PublicFile(ctx, avatar.ObjectKey)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || !bytes.Equal(data, pixel.Bytes()) {
		t.Fatal("avatar changed", err)
	}

	// The HTTP fixture still has the first key. Recover the policy back through
	// the real route and leave time to send the result after the 15s check.
	in.Version = 2
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("PUT", policies+"/2", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+admin)
	request.Header.Set("Content-Type", "application/json")
	rec := &policyResponse{ResponseRecorder: httptest.NewRecorder()}
	start := time.Now()
	f.router.ServeHTTP(rec, request)
	if rec.Code != 200 || !rec.deadline.After(start.Add(15*time.Second)) {
		t.Fatalf("recovery response: status %d, deadline %v", rec.Code, rec.deadline)
	}
	probe.Version = 3
	req("POST", policies+"/verify", probe, admin, 204)
}
