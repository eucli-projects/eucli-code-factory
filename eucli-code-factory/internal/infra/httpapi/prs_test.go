package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/store"
	prapp "eucli-code-factory/internal/pr/app"
	pr "eucli-code-factory/internal/pr/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const prSpaceID space.ID = "0123456789abcdef"

// prFakeSpaces 用内存模拟开发空间：Open 校验 ID，Serialize 直接执行。
type prFakeSpaces struct {
	sp spaceapp.Space
}

func (f prFakeSpaces) Open(id space.ID) (spaceapp.Space, error) {
	if id != f.sp.Config.ID {
		return spaceapp.Space{}, fmt.Errorf("开发空间 %s 未登记", id)
	}
	return f.sp, nil
}

func (f prFakeSpaces) Serialize(_ space.ID, fn func() error) error { return fn() }

// prFakeBranches 用内存模拟分支侧能力：可提交的提交号与实时快照。
type prFakeBranches struct {
	commits map[string]string
	snaps   map[string]prapp.BranchSnapshot
}

func (f *prFakeBranches) CheckSubmittable(_ context.Context, _ space.ID, rawBranch string) (string, error) {
	commit, ok := f.commits[rawBranch]
	if !ok {
		return "", fmt.Errorf("分支 %s 的当前提交没有自测通过记录", rawBranch)
	}
	return commit, nil
}

func (f *prFakeBranches) Snapshot(_ context.Context, _ space.ID, rawBranch string) (prapp.BranchSnapshot, error) {
	return f.snaps[rawBranch], nil
}

func (f *prFakeBranches) registered(rawBranch, head string) {
	f.commits[rawBranch] = head
	f.snaps[rawBranch] = prapp.BranchSnapshot{
		Exists:      true,
		Worktree:    "worktrees/" + rawBranch,
		CurrentHead: head,
		LastVerify:  &prapp.VerifySummary{Commit: head, Result: "passed", Time: prNow},
	}
}

var prNow = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func prCommit(c byte) string { return strings.Repeat(string(c), 40) }

// newPRHarness 组装带真实 HTTP 处理器的服务器，PR 账本落在临时目录的 prs.json 里。
func newPRHarness(t *testing.T) (http.Handler, string, *prFakeBranches) {
	t.Helper()
	cfg, err := space.NewConfig(prSpaceID, "my-app", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	branches := &prFakeBranches{commits: map[string]string{}, snaps: map[string]prapp.BranchSnapshot{}}
	spaces := prFakeSpaces{sp: spaceapp.Space{Config: cfg, Layout: space.NewLayout(t.TempDir(), "my-app")}}
	svc := prapp.New(prapp.Deps{Spaces: spaces, Store: store.SpaceFiles{}, Branches: branches, Now: func() time.Time { return prNow }})
	key := NewKey([32]byte{1, 3, 5})
	h, err := New(Deps{PRs: svc}, "0.2.0", "git").Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	return h, key, branches
}

// prRequest 发起一次调用并返回响应记录器与解析后的错误体。
func prRequest(t *testing.T, h http.Handler, key, method, path string, body any) (*httptest.ResponseRecorder, api.Error) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(api.VersionHeader, api.APIVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var e api.Error
	if rec.Code >= http.StatusBadRequest {
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
			t.Fatalf("%s %s：错误响应应为 JSON，实际 %d：%s", method, path, rec.Code, rec.Body.String())
		}
	}
	return rec, e
}

func decodePR(t *testing.T, rec *httptest.ResponseRecorder) api.PullRequest {
	t.Helper()
	var out api.PullRequest
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析 PR 失败：%v，%s", err, rec.Body.String())
	}
	return out
}

func decodePRList(t *testing.T, rec *httptest.ResponseRecorder) api.PullRequestList {
	t.Helper()
	var out api.PullRequestList
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析 PR 列表失败：%v，%s", err, rec.Body.String())
	}
	return out
}

const prsPath = "/v1/spaces/" + string(prSpaceID) + "/prs"

func TestPRRoutesRequireService(t *testing.T) {
	key := NewKey([32]byte{2, 4, 6})
	h, err := New(Deps{}, "0.2.0", "git").Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	rec, e := prRequest(t, h, key, http.MethodGet, prsPath, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(e.Error, "PR 服务尚未装配") {
		t.Fatalf("未装配 PR 服务时应返回清晰错误，实际 %d：%s", rec.Code, rec.Body.String())
	}
}

func TestPRRoutesRejectBadParams(t *testing.T) {
	h, key, branches := newPRHarness(t)
	branches.registered("012-a/x", prCommit('a'))
	if rec, _ := prRequest(t, h, key, http.MethodPost, prsPath, map[string]any{
		"branch": "012-a/x", "title": "标题", "description": "描述",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("准备数据：创建 PR 失败 %d：%s", rec.Code, rec.Body.String())
	}

	cases := []struct {
		method, path string
		body         any
		want         string
	}{
		{http.MethodGet, "/v1/spaces/bad-id/prs", nil, "bad-id"},
		{http.MethodGet, prsPath + "?status=draft", nil, "draft"},
		{http.MethodGet, prsPath + "/not-a-pr", nil, "无法定位 PR"},
		{http.MethodPatch, prsPath + "/pr-001", map[string]any{}, "未指定任何要更新的字段"},
		{http.MethodPatch, prsPath + "/pr-001", map[string]any{"status": "draft"}, "不合法"},
		{http.MethodPatch, prsPath + "/pr-001", map[string]any{"title": " "}, "PR 标题不能为空"},
	}
	for _, c := range cases {
		rec, e := prRequest(t, h, key, c.method, c.path, c.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(e.Error, c.want) {
			t.Errorf("%s %s：应返回 400 且说明原因，实际 %d：%s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

func TestPRCreateAndList(t *testing.T) {
	h, key, branches := newPRHarness(t)
	branches.registered("012-a/x", prCommit('a'))
	branches.registered("012-a/y", prCommit('b'))

	rec, _ := prRequest(t, h, key, http.MethodPost, prsPath, map[string]any{
		"branch": "012-a/x", "title": " 接口改造 ", "description": "把接口改成 PR 工作流",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建 PR 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	created := decodePR(t, rec)
	if created.Id != "pr-001" || created.Title != "接口改造" || created.Status != api.PullRequestStatusOpen ||
		created.Branch != "012-a/x" || created.Commit != prCommit('a') || !created.BranchExists || !created.HeadMatchesPR {
		t.Fatalf("创建的 PR 内容不对：%+v", created)
	}
	if created.Worktree == nil || *created.Worktree != "worktrees/012-a/x" || created.LastVerify == nil {
		t.Fatalf("创建结果应带分支动态信息：%+v", created)
	}

	rec, _ = prRequest(t, h, key, http.MethodPost, prsPath, map[string]any{
		"branch": "012-a/y", "title": "另一个改动", "description": "描述",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建第二条 PR 状态码 %d：%s", rec.Code, rec.Body.String())
	}

	rec, _ = prRequest(t, h, key, http.MethodGet, prsPath, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表状态码 %d：%s", rec.Code, rec.Body.String())
	}
	list := decodePRList(t, rec)
	if len(list.Items) != 2 || list.Items[0].Id != "pr-002" || list.Items[1].Id != "pr-001" {
		t.Fatalf("列表应按编号倒序：%+v", list.Items)
	}

	for _, c := range []struct {
		query string
		want  []string
	}{
		{"?status=all", []string{"pr-002", "pr-001"}},
		{"?status=merged", []string{}},
		{"?status=open&branch=012-a/x", []string{"pr-001"}},
		{"?branch=012-a/y", []string{"pr-002"}},
		{"?branch=012-a/none", []string{}},
	} {
		rec, _ = prRequest(t, h, key, http.MethodGet, prsPath+c.query, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 状态码 %d：%s", c.query, rec.Code, rec.Body.String())
		}
		got := decodePRList(t, rec)
		ids := make([]string, 0, len(got.Items))
		for _, item := range got.Items {
			ids = append(ids, item.Id)
		}
		if strings.Join(ids, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s 的筛选结果应 %v，实际 %v", c.query, c.want, ids)
		}
	}

	empty, _ := prRequest(t, h, key, http.MethodGet, prsPath+"?status=merged", nil)
	if body := strings.TrimSpace(empty.Body.String()); !strings.Contains(body, `"items":[]`) {
		t.Errorf("空列表应输出 [] 而非 null：%s", body)
	}
}

func TestPRGetByIDAndBranch(t *testing.T) {
	h, key, branches := newPRHarness(t)
	branches.registered("012-a/x", prCommit('a'))
	if rec, _ := prRequest(t, h, key, http.MethodPost, prsPath, map[string]any{
		"branch": "012-a/x", "title": "标题", "description": "描述",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("创建 PR 失败：%d %s", rec.Code, rec.Body.String())
	}

	for _, selector := range []string{"pr-001", "012-a%2Fx"} {
		rec, _ := prRequest(t, h, key, http.MethodGet, prsPath+"/"+selector, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s 状态码 %d：%s", selector, rec.Code, rec.Body.String())
		}
		if got := decodePR(t, rec); got.Id != "pr-001" || got.Title != "标题" {
			t.Fatalf("GET %s 的内容不对：%+v", selector, got)
		}
	}

	rec, e := prRequest(t, h, key, http.MethodGet, prsPath+"/pr-999", nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(e.Error, "pr-999") {
		t.Fatalf("不存在的 PR 应返回 400：%d %s", rec.Code, rec.Body.String())
	}
}

func TestPRUpdateTextSyncAndStatusFlow(t *testing.T) {
	h, key, branches := newPRHarness(t)
	branches.registered("012-a/x", prCommit('a'))
	branches.registered("012-a/y", prCommit('b'))
	for _, raw := range []string{"012-a/x", "012-a/y"} {
		if rec, _ := prRequest(t, h, key, http.MethodPost, prsPath, map[string]any{
			"branch": raw, "title": "标题 " + raw, "description": "描述",
		}); rec.Code != http.StatusCreated {
			t.Fatalf("创建 %s 的 PR 失败：%d %s", raw, rec.Code, rec.Body.String())
		}
	}

	// 更新文本与备注。
	rec, _ := prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-001", map[string]any{
		"title": " 新标题 ", "description": "新描述", "note": " 备注 ",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("更新文本状态码 %d：%s", rec.Code, rec.Body.String())
	}
	updated := decodePR(t, rec)
	if updated.Title != "新标题" || updated.Description != "新描述" || updated.Note == nil || *updated.Note != "备注" {
		t.Fatalf("更新文本结果不对：%+v", updated)
	}

	// 同步提交：分支前进了并重新自测通过。
	branches.registered("012-a/x", prCommit('c'))
	rec, _ = prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-001", map[string]any{"sync": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("同步提交状态码 %d：%s", rec.Code, rec.Body.String())
	}
	synced := decodePR(t, rec)
	if synced.Commit != prCommit('c') || !synced.HeadMatchesPR {
		t.Fatalf("同步后提交号应与 HEAD 一致：%+v", synced)
	}

	// 合并为终态。
	rec, _ = prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-001", map[string]any{"status": "merged", "note": "已合入"})
	if rec.Code != http.StatusOK {
		t.Fatalf("合并状态码 %d：%s", rec.Code, rec.Body.String())
	}
	merged := decodePR(t, rec)
	if merged.Status != api.PullRequestStatusMerged || merged.ClosedAt == nil || merged.Note == nil || *merged.Note != "已合入" {
		t.Fatalf("合并结果不对：%+v", merged)
	}
	if rec, e := prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-001", map[string]any{"title": "改"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("merged 后应不可修改：%d %s", rec.Code, rec.Body.String())
	} else if !strings.Contains(e.Error, "已合并") {
		t.Fatalf("merged 后修改的错误应说明原因：%s", e.Error)
	}

	// 关闭后重新打开。
	rec, _ = prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-002", map[string]any{"status": "closed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("关闭状态码 %d：%s", rec.Code, rec.Body.String())
	}
	if got := decodePR(t, rec); got.Status != api.PullRequestStatusClosed || got.ClosedAt == nil {
		t.Fatalf("关闭结果不对：%+v", got)
	}
	rec, _ = prRequest(t, h, key, http.MethodPatch, prsPath+"/pr-002", map[string]any{"status": "open"})
	if rec.Code != http.StatusOK {
		t.Fatalf("重新打开状态码 %d：%s", rec.Code, rec.Body.String())
	}
	if got := decodePR(t, rec); got.Status != api.PullRequestStatusOpen || got.ClosedAt != nil {
		t.Fatalf("重新打开结果不对：%+v", got)
	}
}

// TestPRResponseOptionalFields 校验可选字段按「有值才设」映射。
func TestPRResponseOptionalFields(t *testing.T) {
	closedAt := prNow.Add(time.Hour)
	view := prapp.View{
		PR: pr.PR{
			ID: "pr-001", Branch: "012-a/x", Commit: prCommit('a'), Title: "标题", Description: "描述",
			Status: pr.StatusClosed, Note: "备注", CreatedAt: prNow, UpdatedAt: closedAt, ClosedAt: &closedAt,
		},
		BranchExists:  true,
		Worktree:      `E:\spaces\demo\worktrees\012-a\x`,
		CurrentHead:   prCommit('b'),
		HeadMatchesPR: false,
		LastVerify:    &prapp.VerifySummary{Commit: prCommit('b'), Result: "failed", Reason: "测试失败", Time: prNow},
	}
	got := prResponse(view)
	if got.Note == nil || got.ClosedAt == nil || got.Worktree == nil || got.CurrentHead == nil || got.LastVerify == nil {
		t.Fatalf("有值的可选字段都应带出：%+v", got)
	}
	if got.LastVerify.Reason == nil || *got.LastVerify.Reason != "测试失败" || got.LastVerify.Result != api.VerifyInfoResultFailed {
		t.Fatalf("自测摘要映射不对：%+v", got.LastVerify)
	}

	empty := prResponse(prapp.View{PR: pr.PR{ID: "pr-002", Branch: "012-a/y", Commit: prCommit('b'), Title: "标题",
		Description: "描述", Status: pr.StatusOpen, CreatedAt: prNow, UpdatedAt: prNow}})
	if empty.Note != nil || empty.ClosedAt != nil || empty.Worktree != nil || empty.CurrentHead != nil || empty.LastVerify != nil {
		t.Fatalf("无值的可选字段不应带出：%+v", empty)
	}
}
