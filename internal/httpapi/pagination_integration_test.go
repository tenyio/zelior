package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"

	"zelior/internal/system"
)

func TestOperationLogPages(t *testing.T) {
	f, token := newAdminFixture(t)
	request := f.requester(t)
	if err := f.db.Exec(`INSERT INTO sys_operation_log
		(request_id, actor_id, operation_code, target_type, target_id, result, duration_ms)
		SELECT 'page-test', 1, 'system:user:update', 'USER', n, 'SUCCESS', 1
		FROM generate_series(1, 3) AS n ORDER BY n`).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		requestID   string
		page, total int
		targets     []int64
	}{
		{"page-test", 1, 3, []int64{3, 2}},
		{"page-test", 2, 3, []int64{1}},
		{"page-test", 3, 3, nil},
		{"missing", 1, 0, nil},
	} {
		path := fmt.Sprintf("/api/v1/operation-logs?request_id=%s&page_size=2&page=%d", tc.requestID, tc.page)
		response := request("GET", path, nil, token, 200)
		var got struct {
			Data  []system.OperationLog
			Total int
		}
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got.Total != tc.total || got.Data == nil || len(got.Data) != len(tc.targets) {
			t.Fatalf("%s: %s (%v)", path, response.Body, err)
		}
		for i, want := range tc.targets {
			if id := got.Data[i].TargetID; id == nil || *id != want {
				t.Fatalf("%s: unexpected order: %s", path, response.Body)
			}
		}
	}
}
