package httpapi

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadTempFallback(t *testing.T) {
	root := t.TempDir()
	unavailable := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(unavailable, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(key, unavailable)
	}
	request := func(payloads ...[]byte) *http.Request {
		t.Helper()
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		for _, payload := range payloads {
			part, err := form.CreateFormFile("file", "11.mp4")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = part.Write(payload); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/v1/attachments", &buf)
		req.Header.Set("Content-Type", form.FormDataContentType())
		return req
	}
	payload := bytes.Repeat([]byte("sample-video-"), 145264)
	file, err := readUpload(request(payload), root)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".tmp")
	if file.temp == nil || filepath.Dir(file.temp.Name()) != dir {
		t.Fatal("expected application temp file")
	}
	got, err := io.ReadAll(file)
	file.close()
	if err != nil || !bytes.Equal(got, payload) || file.size != int64(len(payload)) {
		t.Fatal("temporary upload changed bytes", err)
	}
	if _, err = readUpload(request(payload, payload), root); !errors.Is(err, errUploadCount) {
		t.Fatal("duplicate files", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("temporary files not removed", err)
	}
	if _, err = readUpload(request(nil), root); !errors.Is(err, errUploadEmpty) {
		t.Fatal("expected empty upload error", err)
	}
	small, err := readUpload(request(payload[:uploadMemoryLimit]), unavailable)
	if err != nil || small.temp != nil || small.size != uploadMemoryLimit {
		t.Fatal("expected in-memory upload", err)
	}
	if _, err = readUpload(request(payload), unavailable); err == nil {
		t.Fatal("expected failure when neither directory works")
	}
}
