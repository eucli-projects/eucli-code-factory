package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eucli-code-factory/internal/api"
)

func TestDevLoopRoutesRejectBadSpaceID(t *testing.T) {
	key := NewKey([32]byte{7, 8, 9})
	h, err := (&Server{}).Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ path, body string }{
		{"/v1/spaces/bad-id/branches/data/seed", `{"branch":"012-a/x"}`},
		{"/v1/spaces/bad-id/branches/instance/start", `{"branch":"012-a/x","seed":true}`},
		{"/v1/spaces/bad-id/branches/instance/stop", `{"branch":"012-a/x"}`},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set(api.VersionHeader, api.APIVersion)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var e api.Error
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &e) != nil || !strings.Contains(e.Error, "bad-id") {
			t.Errorf("POST %s：不合法的开发空间 ID 应返回 400 并说明原因，实际 %d：%s", c.path, rec.Code, rec.Body.String())
		}
	}
}
