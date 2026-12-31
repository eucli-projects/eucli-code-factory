package console

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eucli-repodesk/internal/api"
)

func TestServeMediaProxyStreamsAndForwardsRange(t *testing.T) {
	payload := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-key" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		if r.Header.Get(api.VersionHeader) != api.APIVersion {
			http.Error(w, "bad version", http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/v1/spaces/demo/files/raw" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("path") != "clips/demo.mp4" || r.URL.Query().Get("scope") != "space" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "demo.mp4", time.Time{}, strings.NewReader(string(payload)))
	}))
	defer upstream.Close()

	cf := NewConnectionFile(filepath.Join(t.TempDir(), "console.toml"))
	if err := cf.Save(Connection{Mode: ModeExternal, Server: upstream.URL, Key: "secret-key"}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(cf, 5*time.Second)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := &lockedBuffer{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Serve(ln, "sess-tok", svc, ready)
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	baseURL := "http://" + ln.Addr().String()
	// 1. Missing token rejected
	unauthResp, err := http.Get(baseURL + "/media?space=demo&scope=space&path=clips/demo.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	// 2. Range request returns 206 Partial Content with exact slice
	req, err := http.NewRequest(http.MethodGet, baseURL+"/media?token=sess-tok&space=demo&scope=space&path=clips/demo.mp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=10-19")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d (%s)", resp.StatusCode, string(body))
	}
	if resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("unexpected content-type: %q", resp.Header.Get("Content-Type"))
	}
	if string(body) != "abcdefghij" {
		t.Fatalf("range body mismatch: got %q want %q", string(body), "abcdefghij")
	}
}
