package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuideAndFeedbackCommands(t *testing.T) {
	type captured struct {
		method string
		path   string
		query  string
		body   string
	}
	var last captured
	var nextStatus int
	var nextBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		last = captured{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(raw)}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(nextStatus)
		_, _ = w.Write([]byte(nextBody))
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(cfgPath, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		var out bytes.Buffer
		full := append([]string{"--config", cfgPath}, args...)
		code := Run(full, &out)
		return code, out.String()
	}

	// 1. guide 列表默认输出原始 Markdown
	nextStatus = http.StatusOK
	nextBody = `{"guides":[{"name":"mindset","title":"体系心智与原理解析","summary":"讲清 What 和 Why","when":"首次进入"}]}`
	code, out := run("guide")
	if code != exitOK {
		t.Fatalf("guide 退出码 %d：%s", code, out)
	}
	if !strings.HasPrefix(out, "# 可用指南目录") || !strings.Contains(out, "eucli-cf guide mindset") {
		t.Fatalf("guide 默认应输出 Markdown 目录，实际：%q", out)
	}

	// 2. guide <name> 默认直接输出原始 Markdown 原文
	nextStatus = http.StatusOK
	nextBody = `{"name":"usage","title":"AI 使用指南","summary":"日常手册","when":"日常","content":"# AI 使用指南\n\n正文字段"}`
	code, out = run("guide", "usage")
	if code != exitOK {
		t.Fatalf("guide usage 退出码 %d：%s", code, out)
	}
	if out != "# AI 使用指南\n\n正文字段\n" {
		t.Fatalf("guide usage 应直接输出原始 Markdown，实际：%q", out)
	}

	// 3. guide show <name> --json 输出 JSON
	nextStatus = http.StatusOK
	nextBody = `{"name":"usage","title":"AI 使用指南","summary":"日常手册","when":"日常","content":"# 原文"}`
	code, out = run("guide", "show", "usage", "--json")
	if code != exitOK {
		t.Fatalf("guide show --json 退出码 %d：%s", code, out)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil || parsed["name"] != "usage" {
		t.Fatalf("guide --json 应输出 JSON，实际：%q", out)
	}

	// 4. feedback add 自动携带 cwd 并请求 POST /v1/feedback
	nextStatus = http.StatusCreated
	nextBody = `{"id":"fb-0001","createdAt":"2026-11-22T11:00:00Z","kind":"pain","title":"卡顿","detail":"详情","status":"open"}`
	code, out = run("feedback", "add", "--kind", "pain", "--title", "卡顿", "--detail", "详情")
	if code != exitOK {
		t.Fatalf("feedback add 退出码 %d：%s", code, out)
	}
	if last.method != http.MethodPost || last.path != "/v1/feedback" || !strings.Contains(last.body, `"cwd"`) {
		t.Fatalf("feedback add 请求异常：%+v", last)
	}

	// 5. feedback list 默认查询 status=open
	nextStatus = http.StatusOK
	nextBody = `{"items":[]}`
	code, out = run("feedback", "list")
	if code != exitOK {
		t.Fatalf("feedback list 退出码 %d：%s", code, out)
	}
	if last.method != http.MethodGet || last.path != "/v1/feedback" || last.query != "status=open" {
		t.Fatalf("feedback list 请求异常：%+v", last)
	}

	// 6. feedback resolve 发送 PATCH
	nextStatus = http.StatusOK
	nextBody = `{"id":"fb-0001","createdAt":"2026-11-22T11:00:00Z","kind":"pain","title":"卡顿","detail":"详情","status":"resolved","note":"已修"}`
	code, out = run("feedback", "resolve", "fb-0001", "--note", "已修")
	if code != exitOK {
		t.Fatalf("feedback resolve 退出码 %d：%s", code, out)
	}
	if last.method != http.MethodPatch || last.path != "/v1/feedback/fb-0001" || !strings.Contains(last.body, `"resolved"`) {
		t.Fatalf("feedback resolve 请求异常：%+v", last)
	}
}
