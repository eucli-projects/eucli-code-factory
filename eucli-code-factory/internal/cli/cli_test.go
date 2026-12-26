package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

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
		{[]string{"--branch", "feat/x", "--", "cargo", "build", "--release"}, []string{"cargo", "build", "--release"}, 0, "feat/x"},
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

func TestRemovedLegacyCommandsRejected(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	for _, args := range [][]string{
		{"init", "repo"},
		{"branch", "new", "001-a/b"},
		{"branch", "retire", "001-a/b"},
		{"ports", "refresh"},
		{"pr", "list"},
		{"task", "list"},
		{"guide"},
		{"feedback", "list"},
		{"queue"},
	} {
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitFailed {
			t.Errorf("%v：退出码 %d，应为 %d", args, code, exitFailed)
		}
		var res map[string]string
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res["status"] != "failed" ||
			!strings.Contains(res["reason"], "未知命令") {
			t.Errorf("%v：应报告未知命令，实际：%s", args, out.String())
		}
	}
}

func TestGitReadOnlySubcommands(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/spaces/" + testSpace + "/gitview/targets":
			_, _ = w.Write([]byte(`{"targets":[{"name":"main","main":true,"checkedOut":true,"worktree":"/repo","head":"` + strings.Repeat("a", 40) + `"}]}`))
		case "/v1/spaces/" + testSpace + "/gitview/log":
			_, _ = w.Write([]byte(`{"commits":[],"hasMore":false}`))
		case "/v1/spaces/" + testSpace + "/gitview/commits/" + strings.Repeat("a", 40):
			_, _ = w.Write([]byte(`{"id":"` + strings.Repeat("a", 40) + `","parents":[],"author":"t","email":"t@t","time":1,"message":"init","files":[]}`))
		case "/v1/spaces/" + testSpace + "/gitview/status":
			_, _ = w.Write([]byte(`{"staged":[],"unstaged":[]}`))
		case "/v1/spaces/" + testSpace + "/gitview/file":
			_, _ = w.Write([]byte(`{"before":{"kind":"absent"},"after":{"kind":"text","text":"hi\n"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	defer srv.Close()

	cfg := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(cfg, ClientConfig{Server: srv.URL, Key: "secret"}); err != nil {
		t.Fatal(err)
	}

	commit := strings.Repeat("a", 40)
	calls := [][]string{
		{"git", "targets", "--space", testSpace},
		{"git", "log", "--space", testSpace, "--target", "main", "--limit", "10"},
		{"git", "commit", commit, "--space", testSpace},
		{"git", "status", "--space", testSpace, "--target", "main"},
		{"git", "file", "--space", testSpace, "--side", "commit", "--commit", commit, "--path", "README.md"},
	}
	for _, args := range calls {
		var out bytes.Buffer
		if code := Run(append([]string{"--config", cfg}, args...), &out); code != exitOK {
			t.Fatalf("%v 失败（退出码 %d）：%s", args, code, out.String())
		}
	}
	if len(seen) != len(calls) {
		t.Fatalf("期望 %d 次请求，实际：%v", len(calls), seen)
	}
}
