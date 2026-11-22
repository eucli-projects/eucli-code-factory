package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eucli-code-factory/internal/api"
)

// TestListJobsRejectsBadParams 覆盖参数非法的情况；成功路径由端到端测试覆盖。
func TestListJobsRejectsBadParams(t *testing.T) {
	key := NewKey([32]byte{7, 8, 9})
	h, err := (&Server{}).Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"state=bad", "limit=0", "limit=201"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/jobs?"+query, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set(api.VersionHeader, api.APIVersion)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var e api.Error
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &e) != nil || strings.TrimSpace(e.Error) == "" {
			t.Errorf("%s：应返回 400 并说明原因，实际 %d：%s", query, rec.Code, rec.Body.String())
		}
	}
}
