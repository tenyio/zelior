package system

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestS3MonthPrefix(t *testing.T) {
	month := time.Date(2026, 3, 1, 0, 0, 0, 0, time.Local)
	for pattern, want := range map[string]string{
		"/files/${year}/${month}/":        "files/2026/03/",
		"archive/${year}-${month}/images": "archive/2026-03/images/",
		"photos/${year}/${month}/${day}":  "photos/2026/03/",
		"assets/${year}/${month}/${day}":  "",
		"photos/${day}/${year}/${month}":  "",
		"files/${year}":                   "",
		"/":                               "",
		"static":                          "",
	} {
		if got := s3MonthPrefix(pattern, month); got != want {
			t.Errorf("%q got %q, want %q", pattern, got, want)
		}
	}
}

func TestStoragePolicyNaming(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 8, 7, 654000000, time.UTC)
	for mode, pattern := range map[string]string{
		"keep": "照片", "origin-random": "照片-[a-z]{5}", "alphabetic": "[a-z]{5}",
		"date-random": "2026-12-20-[a-z]{5}", "datetime-random": "2026-12-20T09:08:07-[a-z]{5}",
		"uuid": "[0-9a-f-]{36}", "timestamp-ms": "[0-9]{10}654",
		"random": "[A-Z2-7]+", "timestamp": "20261220-090807[.]654",
		"custom": "照片-20261220-7-090807654-[0-9]{10}-[0-9]{13}-[0-9a-f-]{36}-[0-9a-f]{32}-[a-z]{3}-[0-9]{3}-[0-9a-z]{4}",
	} {
		opts := PolicyOptions{Rename: mode, RandomLength: 5, Template: "${origin-filename}-${year}${month}${day}-${weekday}-${hour}${minute}${second}${millisecond}-${timestamp-sec}-${timestamp-ms}-${uuid-with-dash}-${uuid-no-dash}-${random-alphabetic:3}-${random-num:3}-${random-alphanumeric:4}"}
		name, err := opts.renamed("照片.JPG", ".JPG", now)
		if !opts.validNaming() || err != nil || !regexp.MustCompile("^"+pattern+"[.]JPG$").MatchString(name) {
			t.Errorf("%s: %q %v", mode, name, err)
		}
	}
	for _, pattern := range []string{"", "../test", "..", "a\\b", "${unknown}", "${year", "${random-num:0}", "${random-num:256}", "${random-num:255}x"} {
		if (PolicyOptions{Rename: "custom", Template: pattern}).validNaming() {
			t.Error("invalid pattern accepted", pattern)
		}
	}
	got, ok := expandName("${origin-filename}", "${year}", now)
	if !ok || got != "${year}" {
		t.Fatal("nested expansion")
	}
	long := withSuffix(strings.Repeat("图", 250), "-abcdef", ".jpeg")
	if !fileNameOK(long) || !strings.HasSuffix(long, "-abcdef.jpeg") {
		t.Error(long)
	}
}

func TestExistingPageNamedIcon(t *testing.T) {
	for _, path := range []string{"/console", "/uc", "/console/users", "/uc/messages"} {
		if !validFooterIcon(path) || PublicAttachmentPath(path) != "" {
			t.Error(path)
		}
	}
}

func TestPublicAttachmentAddress(t *testing.T) {
	for _, base := range []string{"http://localhost:9000/zelior", "https://cdn.example.com/prefix/bucket", "https://static.example.org"} {
		if !validPublicBase(base) {
			t.Error(base)
		}
	}
	for _, bad := range []string{"https://user@host/bucket", "http://host:70000", "https://host/../bucket", "https://host/%2e%2e/bucket", "http://host/?token=test", "https://host/bucket#frag", "data:text/plain,test", "//host/foo"} {
		if validPublicBase(bad) {
			t.Error(bad)
		}
	}
	for _, raw := range []string{"/api/v1/config", "/assets/app.js", "/settings/security", "/console", "/console/users", "/console/system-settings", "/uc", "/uc/messages", "/index.html", "/console/parameters", "/console/s3-associations", "/../x", "//example.org/file", "/docs/.."} {
		if PublicAttachmentPath(raw) != "" {
			t.Error(raw)
		}
	}
}

func TestPolicyOnlyEndpoint(t *testing.T) {
	for _, address := range []string{"https://storage.example.com", "http://127.0.0.1:9000", "http://[::1]:9000", "http://minio:9000"} {
		if !validEndpoint(address) {
			t.Error("valid address rejected", address)
		}
	}
	for _, address := range []string{"", "https://", "ftp://example.com", "http://foo@bar", "https://example.com/path", "http://example.com?x=1", "http://host:99999", "http://host:0", "https://host#fragment", "http://169.254.169.254"} {
		if validEndpoint(address) {
			t.Error("invalid address accepted", address)
		}
	}
	secret := bytes.Repeat([]byte{1}, 32)
	var store ObjectStore
	if err := store.ConfigureCredentials(secret); err != nil {
		t.Fatal(err)
	}
	conn := StorageConnection{Endpoint: "https://storage.example.com", Bucket: "files", Style: "path", AccessKey: "access", SecretKey: "secret"}
	raw, err := store.connection(&conn, "", false)
	if err != nil || !strings.HasPrefix(raw, derivedPrefix) {
		t.Fatal("automatic storage key", err)
	}
	var next ObjectStore
	if err := next.ConfigureCredentials(secret); err != nil {
		t.Fatal(err)
	}
	recovered, err := next.decode(raw)
	if err != nil || recovered != conn {
		t.Fatal("cannot read existing policy", err)
	}
	changed := StorageConnection{Endpoint: "https://other.example.com", Bucket: "files", Style: "path"}
	if _, err := next.connection(&changed, raw, false); !errors.Is(err, ErrContentInput) {
		t.Fatal("reused credentials for a different endpoint")
	}
	if _, err = next.decode(strings.TrimPrefix(raw, derivedPrefix)); !errors.Is(err, ErrStorageKey) {
		t.Fatal("accepted unversioned credentials")
	}
	if err = next.ConfigureCredentials(bytes.Repeat([]byte{2}, 32)); err != nil {
		t.Fatal(err)
	}
	if _, err = next.decode(raw); !errors.Is(err, ErrStorageKey) {
		t.Fatal("accepted policy encrypted with a different application secret")
	}
}

func TestUploadDirectory(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 123000000, time.UTC)
	for pattern, want := range map[string]string{"/files/${year}/${month}": "files/2026/01", "uploads": "uploads", "/": "", "files/${day}-${hour}-${minute}-${second}/": "files/02-03-04-05"} {
		got, err := uploadDirectory(normalizeDirectory(pattern), now)
		if err != nil || got != want {
			t.Errorf("%q -> %q, want %q: %v", pattern, got, want, err)
		}
	}
	for _, pattern := range []string{"../abc", "dir//other", "dir/..", "a\\b", "files/${origin-filename}", "files/${year", "files/${unknown}", "dir/${random-num:0}", strings.Repeat("a", 129)} {
		if _, err := uploadDirectory(pattern, now); err == nil {
			t.Errorf("invalid directory accepted: %s", pattern)
		}
	}
}
