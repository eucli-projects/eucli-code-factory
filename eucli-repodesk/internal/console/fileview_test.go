package console

import (
	"context"
	"net/http"
	"testing"
)

func TestFileViewMethodsForwardRequestsAndValidateParams(t *testing.T) {
	f := newFakeServer(t)
	const treeBody = `{"scope":"target","target":"main","source":"disk","path":"src","includeIgnored":true,"hiddenIgnoredCount":0,"entries":[]}`
	const contentBody = `{"scope":"space","source":"disk","path":"README.md","entryKind":"file","size":5,"content":{"kind":"text","text":"hello","size":5}}`
	const changesBody = `{"version":7}`
	f.handle("/v1/spaces/sp1/files/tree", http.StatusOK, treeBody)
	f.handle("/v1/spaces/sp1/files/content", http.StatusOK, contentBody)
	f.handle("/v1/spaces/sp1/files/changes", http.StatusOK, changesBody)

	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "secretkey1234")

	include := true
	treeRes, err := callJSON(t, s, "files.tree", filesTreeParams{
		Space:          "sp1",
		Scope:          "target",
		Target:         "main",
		Path:           "src",
		IncludeIgnored: &include,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if req.Method != http.MethodGet || req.Path != "/v1/spaces/sp1/files/tree" {
		t.Fatalf("files.tree 路径不对：%s %s", req.Method, req.Path)
	}
	if req.Query.Get("scope") != "target" || req.Query.Get("target") != "main" || req.Query.Get("path") != "src" || req.Query.Get("includeIgnored") != "true" {
		t.Fatalf("files.tree 查询参数不对：%v", req.Query)
	}
	if !sameJSON(t, treeRes, treeBody) {
		t.Fatalf("files.tree 返回体不对：%s", treeRes)
	}

	contentRes, err := callJSON(t, s, "files.content", filesContentParams{
		Space: "sp1",
		Scope: "space",
		Path:  "README.md",
	})
	if err != nil {
		t.Fatal(err)
	}
	req = f.last(t)
	if req.Method != http.MethodGet || req.Path != "/v1/spaces/sp1/files/content" {
		t.Fatalf("files.content 路径不对：%s %s", req.Method, req.Path)
	}
	if req.Query.Get("scope") != "space" || req.Query.Get("path") != "README.md" || req.Query.Get("target") != "" {
		t.Fatalf("files.content 查询参数不对：%v", req.Query)
	}
	if !sameJSON(t, contentRes, contentBody) {
		t.Fatalf("files.content 返回体不对：%s", contentRes)
	}

	since := int64(3)
	changesRes, err := callJSON(t, s, "files.changes", filesChangesParams{
		Space: "sp1",
		Scope: "space",
		Since: &since,
	})
	if err != nil {
		t.Fatal(err)
	}
	req = f.last(t)
	if req.Method != http.MethodGet || req.Path != "/v1/spaces/sp1/files/changes" {
		t.Fatalf("files.changes 路径不对：%s %s", req.Method, req.Path)
	}
	if req.Query.Get("scope") != "space" || req.Query.Get("since") != "3" {
		t.Fatalf("files.changes 查询参数不对：%v", req.Query)
	}
	if !sameJSON(t, changesRes, changesBody) {
		t.Fatalf("files.changes 返回体不对：%s", changesRes)
	}

	// 缺少必填参数或含未知字段应返回 bad-params。
	for _, tc := range []struct {
		method string
		params any
	}{
		{"files.tree", map[string]any{"scope": "space"}},
		{"files.tree", map[string]any{"space": "sp1"}},
		{"files.tree", map[string]any{"space": "sp1", "scope": "space", "extra": 1}},
		{"files.content", map[string]any{"space": "sp1", "scope": "space"}},
		{"files.content", map[string]any{"space": "sp1", "path": "a.txt"}},
		{"files.changes", map[string]any{"scope": "space"}},
		{"files.changes", map[string]any{"space": "sp1"}},
	} {
		if _, err := callJSON(t, s, tc.method, tc.params); ErrorCode(err) != "bad-params" {
			t.Errorf("%s(%v) 应返回 bad-params，实际 %s：%v", tc.method, tc.params, ErrorCode(err), err)
		}
	}

	// 确认未配置外部连接时同样遵循 not-configured。
	unconfigured := newTestService(t)
	if _, err := unconfigured.Call(context.Background(), "files.tree", []byte(`{"space":"sp1","scope":"space"}`)); ErrorCode(err) != "not-configured" {
		t.Fatalf("未配置时应为 not-configured：%v", err)
	}
}
