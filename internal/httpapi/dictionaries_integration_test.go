package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"zelior/internal/system"
)

func TestDictionaries(t *testing.T) {
	f, token := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	db, dictionaryStore := f.db, f.dictionaries
	const dictTypes = "/api/v1/dict-types"
	const dictRead = "/api/v1/dicts/order_status"
	dictInput := map[string]string{"code": "order_status", "name": "订单状态"}
	request(http.MethodPost, dictTypes, dictInput, operator, http.StatusForbidden)
	request(http.MethodGet, dictRead, nil, "", http.StatusUnauthorized)
	request(http.MethodGet, dictRead, nil, operator, http.StatusNotFound)
	typeResponse := request(http.MethodPost, dictTypes, dictInput, token, http.StatusCreated)
	var dictType struct{ Data system.DictionaryType }
	if err := json.Unmarshal(typeResponse.Body.Bytes(), &dictType); err != nil || dictType.Data.ID < 1 || dictType.Data.Version != 1 {
		t.Fatalf("unexpected dictionary type: %s", typeResponse.Body)
	}
	request(http.MethodPost, dictTypes, dictInput, token, http.StatusConflict)
	request(http.MethodGet, dictTypes+"?keyword=order", nil, token, http.StatusOK)
	typePath := fmt.Sprintf("%s/%d", dictTypes, dictType.Data.ID)
	itemsPath := typePath + "/items"
	request(http.MethodGet, typePath, nil, token, http.StatusOK)
	doneItem := request(http.MethodPost, itemsPath, map[string]any{"value": "done", "label": "完成", "sort_order": 20}, token, http.StatusCreated)
	itemResponse := request(http.MethodPost, itemsPath, map[string]any{"value": "open", "label": "待处理", "sort_order": 10}, token, http.StatusCreated)
	hiddenItem := request(http.MethodPost, itemsPath, map[string]any{"value": "hidden", "label": "停用", "status": "DISABLED"}, token, http.StatusCreated)
	request(http.MethodGet, itemsPath+"?status=ENABLED", nil, token, http.StatusOK)
	f.grantCreator(t, system.DictionaryList)
	request(http.MethodGet, typePath, nil, operator, http.StatusForbidden)
	filteredItems := request(http.MethodGet, itemsPath+"?keyword=not-found&status=ENABLED&page_size=20", nil, operator, http.StatusOK)
	var itemList dictionaryItemsPage
	if err := json.Unmarshal(filteredItems.Body.Bytes(), &itemList); err != nil ||
		itemList.Dictionary.ID != dictType.Data.ID || itemList.Dictionary.Name != dictType.Data.Name ||
		itemList.Data == nil || len(itemList.Data) != 0 || itemList.Total != 0 || itemList.PageSize != 20 {
		t.Fatalf("list-only viewer should see the dictionary name even on an empty filtered page: %s", filteredItems.Body)
	}
	hierarchy := request(http.MethodGet, itemsPath+"?view=tree&page_size=1", nil, operator, http.StatusOK)
	var treeItems dictionaryItemsPage
	if err := json.Unmarshal(hierarchy.Body.Bytes(), &treeItems); err != nil ||
		treeItems.Dictionary.ID != dictType.Data.ID || treeItems.Total != 3 || treeItems.Page != 1 ||
		treeItems.PageSize != 3 || len(treeItems.Data) != 3 || treeItems.Data[0].Value != "hidden" ||
		treeItems.Data[0].Status != "DISABLED" {
		t.Fatalf("hierarchy should return all items in the same dictionary, including disabled items: %s", hierarchy.Body)
	}
	if err := dictionaryStore.Warm(t.Context()); err != nil {
		t.Fatal(err)
	}
	readOptions := func(want []system.DictionaryOption) {
		t.Helper()
		response := request(http.MethodGet, dictRead, nil, operator, http.StatusOK)
		var payload struct{ Data []system.DictionaryOption }
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || !slices.Equal(payload.Data, want) {
			t.Fatalf("unexpected dictionary options: %s", response.Body)
		}
	}
	readOptions([]system.DictionaryOption{{Value: "open", Label: "待处理"}, {Value: "done", Label: "完成"}})
	var dictItem struct{ Data system.DictionaryItem }
	if err := json.Unmarshal(itemResponse.Body.Bytes(), &dictItem); err != nil || dictItem.Data.ID < 1 {
		t.Fatalf("unexpected dictionary item: %s", itemResponse.Body)
	}
	itemPath := fmt.Sprintf("%s/%d", itemsPath, dictItem.Data.ID)
	request(http.MethodGet, itemPath, nil, token, http.StatusOK)
	itemUpdate := map[string]any{"version": 1, "label": "处理中"}
	request(http.MethodPatch, itemPath, itemUpdate, token, http.StatusOK)
	request(http.MethodPatch, itemPath, itemUpdate, token, http.StatusConflict)
	readOptions([]system.DictionaryOption{{Value: "open", Label: "处理中"}, {Value: "done", Label: "完成"}})
	request(http.MethodPatch, typePath, map[string]any{"version": 1, "status": "DISABLED"}, token, http.StatusOK)
	request(http.MethodGet, dictRead, nil, operator, http.StatusNotFound)
	request(http.MethodDelete, typePath+"?version=2", nil, token, http.StatusConflict)
	request(http.MethodDelete, itemPath+"?version=2", nil, token, http.StatusNoContent)
	request(http.MethodPatch, typePath, map[string]any{"version": 2, "status": "ENABLED"}, token, http.StatusOK)
	readOptions([]system.DictionaryOption{{Value: "done", Label: "完成"}})
	var targets []dictionaryBatchDeleteItem
	for _, created := range []*httptest.ResponseRecorder{doneItem, hiddenItem} {
		var row struct{ Data system.DictionaryItem }
		if err := json.Unmarshal(created.Body.Bytes(), &row); err != nil || row.Data.ID < 1 {
			t.Fatal("invalid batch deletion test item")
		}
		targets = append(targets, dictionaryBatchDeleteItem{ID: strconv.FormatInt(row.Data.ID, 10), Version: row.Data.Version})
	}
	batchPath := itemsPath + "/batch-delete"
	batch := dictionaryBatchDeleteRequest{Items: targets}
	request(http.MethodPost, batchPath, batch, operator, http.StatusForbidden)
	request(http.MethodPost, batchPath, dictionaryBatchDeleteRequest{Items: []dictionaryBatchDeleteItem{targets[0], targets[0]}}, token, http.StatusBadRequest)
	stale := targets[1]
	stale.Version++
	request(http.MethodPost, batchPath, dictionaryBatchDeleteRequest{Items: []dictionaryBatchDeleteItem{targets[0], stale}}, token, http.StatusConflict)
	readOptions([]system.DictionaryOption{{Value: "done", Label: "完成"}})
	deletedBatch := request(http.MethodPost, batchPath, batch, token, http.StatusNoContent)
	readOptions(nil)
	var batchAudits int64
	if err := db.Table("sys_operation_log").Where("request_id = ? AND target_type = 'DICT_TYPE' AND target_id = ? AND result = 'SUCCESS'",
		deletedBatch.Header().Get("X-Request-ID"), dictType.Data.ID).Count(&batchAudits).Error; err != nil || batchAudits != 1 {
		t.Fatalf("expected one batch deletion audit, got %d: %v", batchAudits, err)
	}
}
