package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"eucli-code-factory/internal/api"
)

func TestPRArgs(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	descFile := filepath.Join(t.TempDir(), "desc.md")
	cases := [][]string{
		{"pr"},
		{"pr", "drop"},
		{"pr", "create"},
		{"pr", "create", "--title", "标题"},
		{"pr", "create", "--title", "标题", "--desc", "正文", "--desc-file", descFile},
		{"pr", "create", "--title", "标题", "--desc-file", filepath.Join(t.TempDir(), "missing.md")},
		{"pr", "update"},
		{"pr", "update", "pr-001"},
		{"pr", "show", "pr-001", "extra"},
		{"pr", "list", "--status"},
		{"pr", "merge"},
		{"pr", "merge", "pr-001", "extra"},
		{"pr", "close"},
		{"pr", "reopen"},
	}
	for _, args := range cases {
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

func TestPRDescription(t *testing.T) {
	dir := t.TempDir()
	utf8File := filepath.Join(dir, "desc.md")
	if err := os.WriteFile(utf8File, []byte("# 标题\n\n正文"), 0o600); err != nil {
		t.Fatal(err)
	}
	badFile := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(badFile, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if desc, ok, err := prDescription(optString{}, optString{}); err != nil || ok || desc != "" {
		t.Errorf("未指定时不应有描述：%q，%v，%v", desc, ok, err)
	}
	if desc, ok, err := prDescription(optString{value: "正文", set: true}, optString{}); err != nil || !ok || desc != "正文" {
		t.Errorf("--desc 应原样返回：%q，%v，%v", desc, ok, err)
	}
	if desc, ok, err := prDescription(optString{}, optString{value: utf8File, set: true}); err != nil || !ok || desc != "# 标题\n\n正文" {
		t.Errorf("--desc-file 应读取全文：%q，%v，%v", desc, ok, err)
	}
	if _, _, err := prDescription(optString{value: "正文", set: true}, optString{value: utf8File, set: true}); err == nil ||
		err.Error() != "--desc 与 --desc-file 不能同时指定" {
		t.Errorf("互斥报错不对：%v", err)
	}
	if _, _, err := prDescription(optString{}, optString{value: filepath.Join(dir, "missing.md"), set: true}); err == nil ||
		!strings.Contains(err.Error(), "读取描述文件") {
		t.Errorf("文件不存在应报错：%v", err)
	}
	if _, _, err := prDescription(optString{}, optString{value: badFile, set: true}); err == nil ||
		!strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("非 UTF-8 文件应报错：%v", err)
	}
}

// prCall 记录一次请求；query 为解析后的查询参数。
type prCall struct {
	method string
	path   string
	query  url.Values
	body   []byte
}

// prServer 模拟 eucli-cfd 的 PR 与 resolve 接口。
type prServer struct {
	mu    sync.Mutex
	calls []prCall
}

func (s *prServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.calls = append(s.calls, prCall{method: r.Method, path: r.URL.Path, query: r.URL.Query(), body: body})
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/resolve":
		_, _ = io.WriteString(w, `{"area":"branch","branch":"013-b/y","space":{"id":"`+testSpace+`","root":"E:\\demo"}}`)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/spaces/"+testSpace+"/prs":
		_, _ = io.WriteString(w, prListJSON(r.URL.Query()))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/spaces/"+testSpace+"/prs":
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, prJSON("pr-007", "open"))
	case strings.HasPrefix(r.URL.Path, "/v1/spaces/"+testSpace+"/prs/"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/spaces/"+testSpace+"/prs/")
		switch r.Method {
		case http.MethodGet:
			_, _ = io.WriteString(w, prJSON(id, "open"))
		case http.MethodPatch:
			status := "open"
			var req api.UpdatePRRequest
			if err := json.Unmarshal(body, &req); err == nil && req.Status != nil {
				status = string(*req.Status)
			}
			_, _ = io.WriteString(w, prJSON(id, status))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":"未预设的请求 %s %s"}`, r.Method, r.URL.Path)
	}
}

func (s *prServer) reset() {
	s.mu.Lock()
	s.calls = nil
	s.mu.Unlock()
}

func (s *prServer) snapshot() []prCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]prCall(nil), s.calls...)
}

func prJSON(id, status string) string {
	return fmt.Sprintf(`{"id":%q,"branch":"012-a/x","commit":"abc123","title":"标题","description":"描述","status":%q,`+
		`"createdAt":"2026-11-26T10:00:00Z","updatedAt":"2026-11-26T10:00:00Z","closedAt":null,`+
		`"note":null,"branchExists":true,"worktree":"E:\\demo","currentHead":"abc123","headMatchesPR":true}`, id, status)
}

func prListJSON(q url.Values) string {
	switch q.Get("branch") {
	case "012-a/x":
		return `{"items":[` + prJSON("pr-003", "closed") + `,` + prJSON("pr-002", "open") + `]}`
	case "013-b/y":
		return `{"items":[` + prJSON("pr-004", "open") + `]}`
	case "099-none/x":
		return `{"items":[]}`
	default:
		return `{"items":[` + prJSON("pr-001", "open") + `]}`
	}
}

func TestPRCommands(t *testing.T) {
	fake := &prServer{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	config := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(config, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		var out bytes.Buffer
		code := Run(append([]string{"--config", config}, args...), &out)
		return code, out.String()
	}
	runOK := func(args ...string) (map[string]any, []prCall) {
		t.Helper()
		fake.reset()
		code, out := run(args...)
		if code != exitOK {
			t.Fatalf("%v：退出码 %d，输出：%s", args, code, out)
		}
		var res map[string]any
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("%v：输出不是 JSON：%s", args, out)
		}
		return res, fake.snapshot()
	}

	t.Run("create 用 --desc", func(t *testing.T) {
		res, calls := runOK("pr", "create", "--space", testSpace, "--title", "接入 PR", "--desc", "# 正文\n第二行", "012-a/x")
		if res["id"] != "pr-007" {
			t.Errorf("create 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodPost || calls[0].path != "/v1/spaces/"+testSpace+"/prs" {
			t.Fatalf("create 请求不对：%+v", calls)
		}
		var body api.CreatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Branch != "012-a/x" || body.Title != "接入 PR" || body.Description != "# 正文\n第二行" {
			t.Errorf("create 请求体不对：%+v", body)
		}
	})

	t.Run("create 用 --desc-file 并按目录定位分支", func(t *testing.T) {
		descPath := filepath.Join(t.TempDir(), "desc.md")
		if err := os.WriteFile(descPath, []byte("# 从文件读取\n\n内容"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, calls := runOK("pr", "create", "--space", testSpace, "--title", "文件描述", "--desc-file", descPath)
		if res["id"] != "pr-007" {
			t.Errorf("create 输出不对：%v", res)
		}
		if len(calls) != 2 || calls[0].path != "/v1/resolve" || calls[1].path != "/v1/spaces/"+testSpace+"/prs" {
			t.Fatalf("create 请求不对：%+v", calls)
		}
		var body api.CreatePRRequest
		if err := json.Unmarshal(calls[1].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Branch != "013-b/y" || body.Title != "文件描述" || body.Description != "# 从文件读取\n\n内容" {
			t.Errorf("create 请求体不对：%+v", body)
		}
	})

	t.Run("list 默认只看 open", func(t *testing.T) {
		res, calls := runOK("pr", "list", "--space", testSpace)
		if items, ok := res["items"].([]any); !ok || len(items) != 1 {
			t.Errorf("list 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodGet || calls[0].path != "/v1/spaces/"+testSpace+"/prs" {
			t.Fatalf("list 请求不对：%+v", calls)
		}
		if got := calls[0].query.Get("status"); got != "open" {
			t.Errorf("默认 status = %q，应为 open", got)
		}
		if _, ok := calls[0].query["branch"]; ok {
			t.Errorf("默认不应带 branch：%v", calls[0].query)
		}
	})

	t.Run("list 按状态与分支筛选", func(t *testing.T) {
		_, calls := runOK("pr", "list", "--space", testSpace, "--status", "all", "--branch", "013-b/y")
		if len(calls) != 1 {
			t.Fatalf("list 请求不对：%+v", calls)
		}
		if got := calls[0].query.Get("status"); got != "all" {
			t.Errorf("status = %q，应为 all", got)
		}
		if got := calls[0].query.Get("branch"); got != "013-b/y" {
			t.Errorf("branch = %q，应为 013-b/y", got)
		}
	})

	t.Run("show 按编号", func(t *testing.T) {
		res, calls := runOK("pr", "show", "pr-001", "--space", testSpace)
		if res["id"] != "pr-001" {
			t.Errorf("show 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodGet || calls[0].path != "/v1/spaces/"+testSpace+"/prs/pr-001" {
			t.Fatalf("show 请求不对：%+v", calls)
		}
	})

	t.Run("show 按含斜杠的分支名先查列表再按编号查", func(t *testing.T) {
		res, calls := runOK("pr", "show", "012-a/x", "--space", testSpace)
		if res["id"] != "pr-002" {
			t.Errorf("应优先取 open 的 PR：%v", res)
		}
		if len(calls) != 2 {
			t.Fatalf("show 请求不对：%+v", calls)
		}
		if calls[0].method != http.MethodGet || calls[0].path != "/v1/spaces/"+testSpace+"/prs" ||
			calls[0].query.Get("status") != "all" || calls[0].query.Get("branch") != "012-a/x" {
			t.Errorf("应先按分支查列表：%+v", calls[0])
		}
		if calls[1].path != "/v1/spaces/"+testSpace+"/prs/pr-002" {
			t.Errorf("应再按编号查询：%+v", calls[1])
		}
	})

	t.Run("show 无参时按当前目录定位", func(t *testing.T) {
		res, calls := runOK("pr", "show", "--space", testSpace)
		if res["id"] != "pr-004" {
			t.Errorf("show 输出不对：%v", res)
		}
		if len(calls) != 3 || calls[0].path != "/v1/resolve" {
			t.Fatalf("show 请求不对：%+v", calls)
		}
		var req api.PathRequest
		if err := json.Unmarshal(calls[0].body, &req); err != nil {
			t.Fatal(err)
		}
		if req.Path == "" {
			t.Error("resolve 请求应携带当前目录")
		}
		if calls[1].query.Get("branch") != "013-b/y" || calls[2].path != "/v1/spaces/"+testSpace+"/prs/pr-004" {
			t.Errorf("应按解析出的分支定位 PR：%+v", calls)
		}
	})

	t.Run("show 找不到分支的 PR", func(t *testing.T) {
		fake.reset()
		code, out := run("pr", "show", "099-none/x", "--space", testSpace)
		if code != exitFailed || !strings.Contains(out, "找不到分支 099-none/x 的 PR") {
			t.Fatalf("应报找不到 PR：code=%d out=%s", code, out)
		}
		if calls := fake.snapshot(); len(calls) != 1 || calls[0].path != "/v1/spaces/"+testSpace+"/prs" {
			t.Errorf("只应查询列表：%+v", calls)
		}
	})

	t.Run("update 只改标题", func(t *testing.T) {
		res, calls := runOK("pr", "update", "pr-001", "--space", testSpace, "--title", "新标题")
		if res["id"] != "pr-001" {
			t.Errorf("update 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodPatch || calls[0].path != "/v1/spaces/"+testSpace+"/prs/pr-001" {
			t.Fatalf("update 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Title == nil || *body.Title != "新标题" || body.Description != nil || body.Sync != nil || body.Status != nil {
			t.Errorf("update 请求体不对：%+v", body)
		}
	})

	t.Run("update 只传 --sync", func(t *testing.T) {
		_, calls := runOK("pr", "update", "pr-001", "--space", testSpace, "--sync")
		if len(calls) != 1 || calls[0].method != http.MethodPatch {
			t.Fatalf("update 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Sync == nil || !*body.Sync || body.Title != nil || body.Description != nil {
			t.Errorf("update --sync 请求体不对：%+v", body)
		}
	})

	t.Run("merge 带备注", func(t *testing.T) {
		res, calls := runOK("pr", "merge", "pr-001", "--space", testSpace, "--note", "已合并")
		if res["status"] != "merged" {
			t.Errorf("merge 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodPatch {
			t.Fatalf("merge 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Status == nil || *body.Status != api.UpdatePRRequestStatusMerged ||
			body.Note == nil || *body.Note != "已合并" {
			t.Errorf("merge 请求体不对：%+v", body)
		}
	})

	t.Run("close 不带备注并按分支定位", func(t *testing.T) {
		res, calls := runOK("pr", "close", "012-a/x", "--space", testSpace)
		if res["status"] != "closed" || res["id"] != "pr-002" {
			t.Errorf("close 输出不对：%v", res)
		}
		if len(calls) != 2 || calls[0].path != "/v1/spaces/"+testSpace+"/prs" ||
			calls[1].path != "/v1/spaces/"+testSpace+"/prs/pr-002" {
			t.Fatalf("close 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[1].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Status == nil || *body.Status != api.UpdatePRRequestStatusClosed || body.Note != nil {
			t.Errorf("close 请求体不对：%+v", body)
		}
	})

	t.Run("close 带备注", func(t *testing.T) {
		_, calls := runOK("pr", "close", "pr-005", "--space", testSpace, "--note", "放弃")
		if len(calls) != 1 {
			t.Fatalf("close 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Status == nil || *body.Status != api.UpdatePRRequestStatusClosed ||
			body.Note == nil || *body.Note != "放弃" {
			t.Errorf("close 请求体不对：%+v", body)
		}
	})

	t.Run("reopen", func(t *testing.T) {
		res, calls := runOK("pr", "reopen", "pr-006", "--space", testSpace)
		if res["status"] != "open" {
			t.Errorf("reopen 输出不对：%v", res)
		}
		if len(calls) != 1 || calls[0].method != http.MethodPatch ||
			calls[0].path != "/v1/spaces/"+testSpace+"/prs/pr-006" {
			t.Fatalf("reopen 请求不对：%+v", calls)
		}
		var body api.UpdatePRRequest
		if err := json.Unmarshal(calls[0].body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Status == nil || *body.Status != api.UpdatePRRequestStatusOpen || body.Note != nil {
			t.Errorf("reopen 请求体不对：%+v", body)
		}
	})
}
