package httpapi

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"eucli-code-factory/internal/api"
)

func TestGuard(t *testing.T) {
	key := NewKey([32]byte{1, 2, 3})
	want, err := hex.DecodeString(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := guard(want, ok)

	cases := []struct {
		label   string
		auth    string
		version string
		code    int
	}{
		{"正确", "Bearer " + key, api.APIVersion, http.StatusNoContent},
		{"缺少 Key", "", api.APIVersion, http.StatusUnauthorized},
		{"Key 错误", "Bearer wrong", api.APIVersion, http.StatusUnauthorized},
		{"缺少接口版本", "Bearer " + key, "", http.StatusBadRequest},
		{"接口版本不一致", "Bearer " + key, "999", http.StatusBadRequest},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		if c.version != "" {
			req.Header.Set(api.VersionHeader, c.version)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.code {
			t.Errorf("%s：状态码 %d，应为 %d", c.label, rec.Code, c.code)
		}
		if c.code != http.StatusNoContent {
			var e api.Error
			if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Error == "" {
				t.Errorf("%s：错误响应应为 JSON 并带原因，实际：%s", c.label, rec.Body.String())
			}
		}
	}
}

func TestHandlerRejectsBadKeyHash(t *testing.T) {
	if _, err := (&Server{}).Handler("not-hex"); err == nil {
		t.Error("不合法的 key-sha256 应当报错")
	}
}

func TestValidateListen(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:47100", "[::1]:47100", "localhost:47100"} {
		if err := ValidateListen(ok); err != nil {
			t.Errorf("%s 应当允许：%v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:47100", ":47100", "192.168.1.2:47100", "127.0.0.1", "example.com:80"} {
		if err := ValidateListen(bad); err == nil {
			t.Errorf("%s 应当拒绝", bad)
		}
	}
}
