package httpapi

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"zelior/internal/system"
)

func putBucketSample(t *testing.T, client *minio.Client, key, payload string) {
	t.Helper()
	if _, err := client.PutObject(t.Context(), "zelior-test", key, strings.NewReader(payload), int64(len(payload)), minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestS3Associations(t *testing.T) {
	if os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT") == "" {
		t.Skip("isolated MinIO required")
	}
	client := testBucket(t)
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const files = "/api/v1/attachments"
	const associations = "/api/v1/s3-associations"
	const restore = associations + "/associate"
	const detach = files + "/detach"
	const groups = "/api/v1/attachment-groups"
	req("POST", groups, map[string]string{"name": "分组甲"}, admin, 200)
	req("POST", groups, map[string]string{"name": "分组乙"}, admin, 200)
	req("POST", "/api/v1/storage-policies", system.FolderInput{Name: "S3 test", Provider: "minio", Prefix: "/files/${year}/${month}", Connection: &system.StorageConnection{Bucket: "zelior-test", Endpoint: os.Getenv("ZELIOR_TEST_MINIO_ENDPOINT"), Style: "path", AccessKey: os.Getenv("ZELIOR_TEST_MINIO_ACCESS_KEY"), SecretKey: os.Getenv("ZELIOR_TEST_MINIO_SECRET_KEY"), Region: "us-east-1"}}, admin, 200)
	const payload = "S3 association sample"
	upload := func(q, name string) system.Attachment {
		return f.uploadFile(t, admin, files+q, name, []byte(payload), 200)
	}
	local := upload("?policy_id=1", "local.txt")
	a := upload("?policy_id=2&group_id=1", "one.txt")
	b := upload("?policy_id=2&group_id=2", "two.txt")
	change := func(items ...system.Attachment) system.FileChange {
		in := system.FileChange{}
		for _, file := range items {
			in.Items = append(in.Items, system.FileSelection{ID: file.ID, Version: file.Version})
		}
		return in
	}
	read := func(path, token string, want int64) system.Library {
		t.Helper()
		var out struct{ Data system.Library }
		data := req("GET", path, nil, token, 200).Body
		if err := json.Unmarshal(data.Bytes(), &out); err != nil || out.Data.Total != want {
			t.Fatalf("%s expected %d: %s, %v", path, want, data, err)
		}
		return out.Data
	}
	req("GET", associations, nil, member, 403)
	f.grantCreator(t, system.AttachmentList, system.S3List)
	req("GET", associations+"?month=2024-13", nil, member, 400)
	req("GET", associations+"?month=9999-12", nil, member, 400)
	first := read(associations, member, 2)
	if first.Month != a.CreatedAt.Local().Format("2006-01") || len(first.Policies) != 1 || len(first.Files) != 2 || first.Files[0].S3Detached || first.Files[0].S3Path == "" {
		t.Fatal(first)
	}
	read(associations+"?state=linked&group=1&policy=2", member, 1)
	req("POST", detach, change(a), member, 403)
	req("POST", restore, change(a), admin, 409)
	req("POST", detach, change(a, local), admin, 409)
	read(files, member, 3)
	f.grantCreator(t, system.AttachmentDetach)
	f.checkAttachmentCount(t, member, 3)
	operation := req("POST", detach, change(a, b), member, 204)
	f.checkAttachmentCount(t, member, 1)
	req("POST", detach, change(a, b), member, 409)
	if visible := read(files, member, 1); visible.Files[0].ID != local.ID || visible.Groups[0].Count != 0 || visible.Policies[1].Count != 0 {
		t.Fatal(visible)
	}
	for _, item := range []system.Attachment{a, b} {
		if got := req("GET", item.PublicPath, nil, "", 200).Body.String(); got != payload {
			t.Fatal(got)
		}
		if _, err := client.StatObject(t.Context(), "zelior-test", strings.TrimPrefix(item.PublicPath, "/"), minio.StatObjectOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	if err := f.db.Raw("SELECT count(*) FROM site_object_cleanup WHERE object_key IN ?", []string{a.ObjectKey, b.ObjectKey}).Scan(&count).Error; err != nil || count != 0 {
		t.Fatal("unexpected cleanup", count, err)
	}
	if err := f.db.Raw("SELECT count(*) FROM sys_operation_log WHERE request_id=? AND operation_code=? AND result='SUCCESS'", operation.Header().Get("X-Request-ID"), system.AttachmentDetach).Scan(&count).Error; err != nil || count != 2 {
		t.Fatal("missing audit", count, err)
	}
	detached := read(associations+"?state=detached&group=1", member, 1).Files[0]
	if !detached.S3Detached || detached.Version != a.Version+1 {
		t.Fatal(detached)
	}
	req("POST", files+"/delete", change(detached), admin, 409)
	req("POST", files+"/move", change(detached), admin, 409)
	req("POST", restore, change(detached), member, 403)
	req("POST", restore, system.S3Change{Month: first.Month, Objects: []system.S3Object{{PolicyID: 2, PolicyVersion: 1, Path: "test.txt", ETag: "test"}}}, member, 403)
	f.grantCreator(t, system.S3Associate)
	invalid := change(detached)
	invalid.GroupID = b.GroupID
	req("POST", restore, invalid, member, 400)
	req("POST", restore, change(detached, b), member, 409)
	read(associations+"?state=detached", member, 2)
	req("POST", restore, change(detached), member, 204)
	f.checkAttachmentCount(t, member, 2)
	restored := read(files+"?group=1", member, 1).Files[0]
	if restored.ID != a.ID || restored.PublicPath != a.PublicPath || restored.Version != a.Version+2 || restored.S3Detached {
		t.Fatal(restored)
	}
	req("POST", restore, change(restored), admin, 409)
	// A registration without a matching object must not appear.
	prior := time.Now().AddDate(-1, 0, 0)
	if err := f.db.Exec("UPDATE site_attachment SET created_at=? WHERE id=?", prior, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	read(associations+"?group=1", member, 1)
	read(associations+"?month="+prior.Format("2006-01"), member, 0)
	if err := f.db.Exec("UPDATE site_attachment SET storage_path=?,created_at=? WHERE id=?", prior.Format("files/2006/01/")+"old.txt", time.Now(), a.ID).Error; err != nil {
		t.Fatal(err)
	}
	read(associations+"?month="+prior.Format("2006-01")+"&group=1", member, 0)
	putBucketSample(t, client, prior.Format("files/2006/01/")+"old.txt", payload)
	read(associations+"?month="+prior.Format("2006-01")+"&group=1", member, 1)
	read(associations+"?group=1&state=linked", member, 0)
	req("DELETE", groups+"/2", map[string]any{"version": 1, "delete_files": true, "file_count": 0}, admin, 200)
	remaining := read(associations+"?group=0&state=detached&q=two.txt", member, 1).Files[0]
	if remaining.ID != b.ID || remaining.GroupID != nil {
		t.Fatal(remaining)
	}
	if got := req("GET", b.PublicPath, nil, "", 200).Body.String(); got != payload {
		t.Fatal(got)
	}
	// A bucket-only file in a nested folder should be visible before import,
	// without a Zelior URL. A forged prefix or a stale object must not publish.
	prefix := time.Now().Format("files/2006/01/")
	key := prefix + "raw/外部 文件.txt"
	putBucketSample(t, client, key, payload)
	putBucketSample(t, client, prefix+"raw/other.txt", "another")
	putBucketSample(t, client, prefix+"raw/empty.txt", "")
	putBucketSample(t, client, "not-"+key, payload)
	putBucketSample(t, client, prior.Format("files/2006/01/")+"raw/history.txt", payload)
	read(associations+"?month="+prior.Format("2006-01")+"&state=new&q=history", member, 1)
	read(associations+"?state=new&q=history", member, 0)
	read(associations+"?state=new&group=1&q=外部", member, 1)
	read(associations+"?state=linked&group=1&q=外部", member, 0)
	read(associations+"?state=new&q=other&page_size=1", member, 1)
	if empty := read(associations+"?state=new&q=empty", member, 1).Files[0]; empty.S3Problem == "" {
		t.Fatal(empty)
	}
	page := read(associations+"?state=new&group=0&policy=2&q=外部", member, 1)
	newFile := page.Files[0]
	if !newFile.S3New || newFile.S3ETag == "" || newFile.S3Path != key || newFile.PublicPath != "" || newFile.ID != 0 || newFile.S3Problem != "" {
		t.Fatal(newFile)
	}
	read(files+"?q=外部", member, 0)
	object := system.S3Object{PolicyID: newFile.PolicyID, PolicyVersion: page.Policies[0].Version, Path: key, ETag: newFile.S3ETag}
	batch := system.S3Change{Items: change(remaining).Items, Month: page.Month, Objects: []system.S3Object{object}}
	// Group 2 was deleted above. Do not silently import into the default group.
	batch.GroupID = b.GroupID
	req("POST", restore, batch, member, 409)
	batch.GroupID = nil
	batch.Objects[0].Path = "not-" + key
	req("POST", restore, batch, member, 400)
	batch.Objects[0].Path = prefix + "../bad.txt"
	req("POST", restore, batch, member, 400)
	batch.Objects[0] = object
	batch.Objects[0].PolicyVersion++
	req("POST", restore, batch, member, 409)
	batch.Objects[0] = object
	putBucketSample(t, client, key, "new content")
	req("POST", restore, batch, member, 409)
	read(files+"?group=0", member, 1)
	batch.Objects[0].ETag = read(associations+"?state=detached&q=外部", member, 1).Files[0].S3ETag
	// A pending deletion must stay hidden and prevent the entire mixed
	// operation from committing, including the restore processed first.
	if err := f.db.Exec("INSERT INTO site_object_cleanup(object_key,provider,path,due_at) VALUES('sample-reservation','minio',?,now()+interval '1 hour')", key).Error; err != nil {
		t.Fatal(err)
	}
	read(associations+"?q=外部", member, 0)
	req("POST", restore, batch, member, 409)
	read(files+"?group=0", member, 1)
	if err := f.db.Exec("DELETE FROM site_object_cleanup WHERE object_key='sample-reservation'").Error; err != nil {
		t.Fatal(err)
	}
	linked := req("POST", restore, batch, member, 204)
	if err := f.db.Raw("SELECT count(*) FROM sys_operation_log WHERE request_id=? AND operation_code=? AND result='SUCCESS'", linked.Header().Get("X-Request-ID"), system.S3Associate).Scan(&count).Error; err != nil || count != 2 {
		t.Fatal(err, count)
	}
	read(files+"?group=0", member, 3)
	imported := read(files+"?q=外部", member, 1).Files[0]
	if imported.GroupID != nil || imported.Name != "外部 文件.txt" || imported.SizeBytes != 11 || imported.PublicPath != system.PublicAttachmentPath("/"+key) {
		t.Fatal(imported)
	}
	if got := req("GET", imported.PublicPath, nil, "", 200).Body.String(); got != "new content" {
		t.Fatal(got)
	}
	read(associations+"?state=linked&q=外部", member, 1)
	read(associations+"?state=new&q=外部", member, 0)
	batch.Items = nil
	req("POST", restore, batch, member, 409)
	req("POST", detach, change(imported), member, 204)
	req("POST", restore, batch, member, 409)
	if got := read(associations+"?state=detached&q=外部", member, 1).Files[0]; got.ID != imported.ID || got.S3New {
		t.Fatal(got)
	}
	// A selected group applies only to new objects, even in a mixed batch.
	grouped := read(associations+"?state=new&group=1&q=other", member, 1).Files[0]
	batch.Objects[0].Path = grouped.S3Path
	batch.Objects[0].ETag = grouped.S3ETag
	batch.GroupID = a.GroupID
	batch.Items = change(read(associations+"?state=detached&q=外部", member, 1).Files[0]).Items
	req("POST", restore, batch, member, 204)
	read(files+"?group=1&q=other", member, 1)
	read(files+"?group=0&q=外部", member, 1)
	read(associations+"?group=1&state=linked&q=other", member, 1)
	read(associations+"?group=1&q=外部", member, 0)
	read(associations+"?group=0&q=other", member, 0)
	if err := f.db.Exec("UPDATE site_attachment SET is_avatar=true WHERE id=?", b.ID).Error; err != nil {
		t.Fatal(err)
	}
	read(associations+"?q=two.txt", member, 0)
}
