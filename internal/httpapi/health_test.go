package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCanceledReadLog(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		var logs bytes.Buffer
		router := newEngine(slog.New(slog.NewJSONHandler(&logs, nil)), func(context.Context) error {
			return context.DeadlineExceeded
		})
		ctx, cancel := context.WithCancel(t.Context())
		if canceled {
			cancel()
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequestWithContext(ctx, http.MethodGet, "/health/ready", nil))
		cancel()
		var entry struct {
			Canceled bool `json:"client_canceled"`
			Status   int
			Level    string
		}
		if err := json.Unmarshal(logs.Bytes(), &entry); err != nil || entry.Canceled != canceled ||
			entry.Status != http.StatusServiceUnavailable || res.Code != entry.Status || entry.Level != "ERROR" {
			t.Fatalf("canceled=%t, unexpected log: %s (%v)", canceled, logs.String(), err)
		}
	}
}
