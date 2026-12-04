package serverlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyLogsRotateAndPrune(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{
		"server-2026-12-01.log", "error-2026-12-01.log",
		"server-2026-12-02.log", "error-2026-12-02.log",
		"server-2026-02-30.log", "other-2026-12-01.log",
	} {
		if err := os.WriteFile(filepath.Join(directory, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 3, 15, 59, 59, 0, time.UTC)
	logger, closeLogs, err := open(directory, 2, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeLogs() })

	logger.WithGroup("job").With("id", 1).Info("server started")
	logger.Error("job failed")
	assertLogMessage(t, directory, "server-2026-12-03.log", "server started")
	assertLogMessage(t, directory, "error-2026-12-03.log", "job failed")
	for _, name := range []string{"server-2026-12-01.log", "error-2026-12-01.log"} {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Fatalf("expired file %s still exists or cannot be checked: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, "server-2026-12-02.log")); err != nil {
		t.Fatal(err)
	}

	now = now.Add(time.Second)
	logger.Warn("new day")
	logger.Error("new error")
	assertLogMessage(t, directory, "server-2026-12-04.log", "new day")
	assertLogMessage(t, directory, "error-2026-12-04.log", "new error")
	for _, name := range []string{"server-2026-12-02.log", "error-2026-12-02.log"} {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Fatalf("expired file %s still exists or cannot be checked: %v", name, err)
		}
	}
	for _, name := range []string{"server-2026-02-30.log", "other-2026-12-01.log"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Fatal(err)
		}
	}

	if err := closeLogs(); err != nil {
		t.Fatal(err)
	}
	logger, closeAgain, err := open(directory, 0, func() time.Time { return now.AddDate(0, 0, 10) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeAgain() })
	logger.Info("cleanup disabled")
	assertLogMessage(t, directory, "server-2026-12-04.log", "new day")
}

func assertLogMessage(t *testing.T, directory, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		t.Fatal(err)
	}
	// Each test file contains exactly one JSON record, from the expected stream.
	var entry struct {
		Message string `json:"msg"`
		Time    string `json:"time"`
	}
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Message != want || !strings.HasSuffix(entry.Time, "+08:00") {
		t.Fatalf("%s contains unexpected record: %s", name, data)
	}
}
