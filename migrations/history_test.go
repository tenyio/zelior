package migrations

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Keep published migrations identical across Windows and Linux checkouts.
func TestMigrationHistory(t *testing.T) {
	entries, err := Files.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^[0-9]{5}_[a-z][a-z0-9_]*\.sql$`)
	var actual strings.Builder
	if len(entries) != 1 {
		t.Fatal("0.x must embed exactly one baseline migration")
	}
	previous := "00061"
	for _, e := range entries {
		name := e.Name()
		if !pattern.MatchString(name) || name[:5] <= previous {
			t.Fatalf("invalid or duplicate migration: %s", name)
		}
		previous = name[:5]
		data, err := Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		if bytes.Count(data, []byte("-- +goose Up")) != 1 || bytes.Count(data, []byte("-- +goose Down")) != 1 {
			t.Fatalf("expected one Up and Down in %s", name)
		}
		fmt.Fprintf(&actual, "%x  %s\n", sha256.Sum256(data), name)
	}
	want, err := os.ReadFile("checksums.sha256")
	if err != nil {
		t.Fatal(err)
	}
	if actual.String() != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Fatalf("migration history changed: verify the new numbered baseline and its checksum. Current files:\n%s", actual.String())
	}
}
