package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"eucli-code-factory/internal/api"
)

// testSpace 是测试用的开发空间 ID。
const testSpace = "0123456789abcdef"

func TestFlagsInterspersed(t *testing.T) {
	var timeout int
	var branch string
	define := func(fs *flag.FlagSet) {
		fs.IntVar(&timeout, "timeout", 0, "")
		fs.StringVar(&branch, "branch", "", "")
	}
	cases := []struct {
		args    []string
		pos     []string
		timeout int
		branch  string
	}{
		{[]string{"j-1", "--timeout", "60"}, []string{"j-1"}, 60, ""},
		{[]string{"--timeout", "5", "j-1"}, []string{"j-1"}, 5, ""},
		{[]string{"--branch", "001-a/x", "--", "cargo", "build", "--release"}, []string{"cargo", "build", "--release"}, 0, "001-a/x"},
		{[]string{"--", "tool", "-v"}, []string{"tool", "-v"}, 0, ""},
	}
	for _, c := range cases {
		timeout, branch = 0, ""
		pos, err := flags("t", c.args, 0, -1, define)
		if err != nil {
			t.Fatalf("%v：%v", c.args, err)
		}
		if !reflect.DeepEqual(pos, c.pos) || timeout != c.timeout || branch != c.branch {
			t.Errorf("%v：位置参数 %v、timeout %d、branch %q", c.args, pos, timeout, branch)
		}
	}
	if _, err := flags("t", []string{"a", "b"}, 1, 1, define); err == nil {
		t.Error("位置参数过多应当报错")
	}
	if _, err := flags("t", []string{"--unknown"}, 0, 0, define); err == nil {
		t.Error("未知选项应当报错")
	}
}

func TestClientConfigReady(t *testing.T) {
	if err := (ClientConfig{}).ready("c.toml"); err == nil {
		t.Error("缺少地址与 Key 时应当报错")
	}
	if err := (ClientConfig{Server: "127.0.0.1:47100", Key: "k"}).ready("c.toml"); err == nil {
		t.Error("缺少协议的地址应当报错")
	}
	if err := (ClientConfig{Server: "http://127.0.0.1:47100", Key: "k"}).ready("c.toml"); err != nil {
		t.Error(err)
	}
}

func TestQueueCommandRemoved(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	for _, args := range [][]string{
		{"queue"},
		{"queue", "add"},
		{"queue", "status"},
		{"queue", "run"},
	} {
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitFailed {
			t.Errorf("%v：退出码 %d，应为 %d", args, code, exitFailed)
		}
		var res map[string]string
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res["status"] != "failed" ||
			!strings.Contains(res["reason"], `未知命令 "queue"`) {
			t.Errorf("%v：应报告未知命令 queue，实际：%s", args, out.String())
		}
	}
}

// fakeServer 记录收到的请求，并按路径返回预设的响应；覆盖开发期数据与调试实例作业。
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
