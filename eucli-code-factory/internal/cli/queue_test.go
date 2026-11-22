package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"eucli-code-factory/internal/api"
)

const testSpace = "0123456789abcdef"

func TestQueueArgs(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	for _, args := range [][]string{
		{"queue"},
		{"queue", "drop"},
		{"queue", "add", "012-a/x", "013-b/y"},
		{"queue", "status", "extra"},
		{"queue", "run", "--unknown"},
	} {
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitFailed {
			t.Errorf("%v：退出码 %d，应为 %d", args, code, exitFailed)
		}
		var res map[string]string
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res["status"] != "failed" || res["reason"] == "" {
			t.Errorf("%v：应输出失败原因，实际：%s", args, out.String())
		}
	}
}

// fakeServer 记录收到的请求，并按路径返回预设的响应。
type fakeServer struct {
	mu       sync.Mutex
	requests []string
	bodies   []string
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.bodies = append(f.bodies, strings.TrimSpace(string(body)))
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer k" || r.Header.Get(api.VersionHeader) != api.APIVersion {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/spaces/" + testSpace + "/queue":
		_, _ = io.WriteString(w, `{"branch":"012-a/x","commit":"abc","position":1}`)
	case "GET /v1/spaces/" + testSpace + "/queue":
		_, _ = io.WriteString(w, `{"main":"def","items":[],"rounds":[],"rejections":[]}`)
	case "POST /v1/spaces/" + testSpace + "/queue/run":
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"j-1","kind":"round","space":"`+testSpace+`","state":"queued","created":"2026-11-19T09:00:00Z"}`)
	case "POST /v1/spaces/" + testSpace + "/branches/data/seed":
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"j-2","kind":"data-seed","space":"`+testSpace+`","target":"012-a/x","state":"queued","created":"2026-11-19T09:00:00Z"}`)
	case "POST /v1/spaces/" + testSpace + "/branches/instance/start":
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"j-3","kind":"instance-start","space":"`+testSpace+`","target":"012-a/x","state":"queued","created":"2026-11-19T09:00:00Z"}`)
	case "POST /v1/spaces/" + testSpace + "/branches/instance/stop":
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"j-4","kind":"instance-stop","space":"`+testSpace+`","target":"012-a/x","state":"queued","created":"2026-11-19T09:00:00Z"}`)
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"未预设的请求"}`)
	}
}

func TestQueueCommands(t *testing.T) {
	fake := &fakeServer{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	config := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(config, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitOK {
			t.Fatalf("%v：退出码 %d，输出：%s", args, code, out.String())
		}
		var res map[string]any
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("%v：输出不是 JSON：%s", args, out.String())
		}
		return res
	}

	if res := run("queue", "add", "012-a/x", "--space", testSpace); res["position"] != float64(1) {
		t.Errorf("queue add 输出不对：%v", res)
	}
	if res := run("queue", "status", "--space", testSpace); res["main"] != "def" {
		t.Errorf("queue status 输出不对：%v", res)
	}
	if res := run("queue", "run", "--space", testSpace); res["id"] != "j-1" || res["kind"] != "round" {
		t.Errorf("queue run 输出不对：%v", res)
	}
	want := []string{
		"POST /v1/spaces/" + testSpace + "/queue",
		"GET /v1/spaces/" + testSpace + "/queue",
		"POST /v1/spaces/" + testSpace + "/queue/run",
	}
	if strings.Join(fake.requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("请求不对：%v", fake.requests)
	}
	if fake.bodies[0] != `{"branch":"012-a/x"}` {
		t.Errorf("排队请求体不对：%s", fake.bodies[0])
	}
}
