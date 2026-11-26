package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	pr "eucli-code-factory/internal/pr/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const spaceID space.ID = "0123456789abcdef"

var now = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func commit(c byte) string { return strings.Repeat(string(c), 40) }

func pointer[T any](v T) *T { return &v }

type fakeSpaces struct {
	sp     spaceapp.Space
	mu     sync.Mutex
	serial int
}

func (f *fakeSpaces) Open(id space.ID) (spaceapp.Space, error) {
	if id != spaceID {
		return spaceapp.Space{}, fmt.Errorf("开发空间 %s 未登记", id)
	}
	return f.sp, nil
}

func (f *fakeSpaces) Serialize(_ space.ID, fn func() error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serial++
	return fn()
}

type memStore struct {
	board *pr.Board
	saves int
}

func newMemStore() *memStore { return &memStore{board: pr.NewBoard()} }

func (m *memStore) LoadPRs(string) (*pr.Board, error) {
	return pr.RestoreBoard(m.board.State())
}

func (m *memStore) SavePRs(_ string, board *pr.Board) error {
	m.board = board
	m.saves++
	return nil
}

// fakeBranches 用内存模拟分支侧检查：可提交提交号、分支快照与退役（登记表中移除）状态。
type fakeBranches struct {
	commits   map[string]string
	snapshots map[string]BranchSnapshot
	submitErr error
	snapErr   error
	calls     map[string]int
}

func newFakeBranches() *fakeBranches {
	return &fakeBranches{commits: map[string]string{}, snapshots: map[string]BranchSnapshot{}, calls: map[string]int{}}
}

func (f *fakeBranches) CheckSubmittable(_ context.Context, _ space.ID, rawBranch string) (string, error) {
	f.calls["CheckSubmittable:"+rawBranch]++
	if f.submitErr != nil {
		return "", f.submitErr
	}
	commit, ok := f.commits[rawBranch]
	if !ok {
		return "", fmt.Errorf("分支 %s 的当前提交没有自测通过记录", rawBranch)
	}
	return commit, nil
}

func (f *fakeBranches) Snapshot(_ context.Context, _ space.ID, rawBranch string) (BranchSnapshot, error) {
	f.calls["Snapshot:"+rawBranch]++
	if f.snapErr != nil {
		return BranchSnapshot{}, f.snapErr
	}
	return f.snapshots[rawBranch], nil
}

func (f *fakeBranches) registered(rawBranch, head string) {
	f.commits[rawBranch] = head
	f.snapshots[rawBranch] = BranchSnapshot{
		Exists:      true,
		Worktree:    "wt/" + rawBranch,
		CurrentHead: head,
		LastVerify:  &VerifySummary{Commit: head, Result: "passed", Time: now},
	}
}

type fixture struct {
	svc      *Service
	spaces   *fakeSpaces
	store    *memStore
	branches *fakeBranches
	sp       spaceapp.Space
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := space.NewConfig(spaceID, "my-app", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	sp := spaceapp.Space{Config: cfg, Layout: space.NewLayout(t.TempDir(), "my-app")}
	f := &fixture{
		spaces:   &fakeSpaces{sp: sp},
		store:    newMemStore(),
		branches: newFakeBranches(),
		sp:       sp,
	}
	f.svc = New(Deps{Spaces: f.spaces, Store: f.store, Branches: f.branches, Now: func() time.Time { return now }})
	return f
}

func (f *fixture) create(t *testing.T, rawBranch, title string) View {
	t.Helper()
	view, err := f.svc.Create(context.Background(), spaceID, CreateInput{Branch: rawBranch, Title: title, Description: "改动说明"})
	if err != nil {
		t.Fatalf("Create(%s) 失败：%v", rawBranch, err)
	}
	return view
}

func TestCreate(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))

	view := f.create(t, "012-a/x", " 标题 ")
	if view.PR.ID != "pr-001" || view.PR.Title != "标题" || view.PR.Status != pr.StatusOpen ||
		view.PR.Commit != commit('a') {
		t.Fatalf("创建的 PR 不对：%+v", view.PR)
	}
	if !view.BranchExists || view.Worktree != "wt/012-a/x" || view.CurrentHead != commit('a') ||
		!view.HeadMatchesPR || view.LastVerify == nil {
		t.Fatalf("动态字段不对：%+v", view)
	}
	if f.store.saves != 1 || len(f.store.board.State().Items) != 1 {
		t.Fatalf("应写入一次账本：saves=%d items=%d", f.store.saves, len(f.store.board.State().Items))
	}
}

func TestCreateRejectsUnsubmittedBranchAndKeepsLedger(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))

	_, err := f.svc.Create(context.Background(), spaceID, CreateInput{
		Branch: "012-a/y", Title: "标题", Description: "描述",
	})
	if err == nil || !strings.Contains(err.Error(), "没有自测通过记录") {
		t.Fatalf("未自测的分支应被拦截：%v", err)
	}
	if f.store.saves != 0 || len(f.store.board.State().Items) != 0 {
		t.Fatal("失败时不应写入账本")
	}
}

func TestCreateRejectsInvalidInputAndDuplicateOpen(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))

	for _, in := range []CreateInput{
		{Branch: "main", Title: "标题", Description: "描述"},
		{Branch: "012-a/x", Title: " ", Description: "描述"},
		{Branch: "012-a/x", Title: "标题", Description: " "},
	} {
		if _, err := f.svc.Create(context.Background(), spaceID, in); err == nil {
			t.Fatalf("非法输入应报错：%+v", in)
		}
	}
	f.create(t, "012-a/x", "第一条")
	_, err := f.svc.Create(context.Background(), spaceID, CreateInput{
		Branch: "012-a/x", Title: "第二条", Description: "描述",
	})
	if err == nil || !strings.Contains(err.Error(), "pr-001") || !strings.Contains(err.Error(), "pr update") {
		t.Fatalf("同分支重复 open 应报错：%v", err)
	}
}

func TestListFiltersOrdersAndReusesSnapshots(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	f.branches.registered("012-a/y", commit('b'))
	first := f.create(t, "012-a/y", "一")
	second := f.create(t, "012-a/x", "二")

	if _, err := f.svc.Update(context.Background(), spaceID, first.PR.ID, UpdateInput{Status: pointer(pr.StatusClosed)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Update(context.Background(), spaceID, second.PR.ID, UpdateInput{Status: pointer(pr.StatusMerged)}); err != nil {
		t.Fatal(err)
	}
	f.create(t, "012-a/x", "三")
	// Create 已为分支查询过动态信息，从这里开始统计列表的查询次数。
	f.branches.calls = map[string]int{}

	views, err := f.svc.List(context.Background(), spaceID, pr.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].PR.ID != "pr-003" {
		t.Fatalf("默认筛选 open 失败：%+v", views)
	}

	all, err := f.svc.List(context.Background(), spaceID, pr.Filter{Status: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].PR.ID != "pr-003" || all[1].PR.ID != "pr-002" || all[2].PR.ID != "pr-001" {
		t.Fatalf("全部筛选应按编号倒序：%+v", all)
	}
	// 第一次列表只涉及 x，第二次列表涉及 x 与 y：每个分支每次列表只查询一次。
	if f.branches.calls["Snapshot:012-a/x"] != 2 || f.branches.calls["Snapshot:012-a/y"] != 1 {
		t.Fatalf("每个分支每次列表只应查询一次：%v", f.branches.calls)
	}

	byBranch, err := f.svc.List(context.Background(), spaceID, pr.Filter{Status: "all", Branch: "012-a/y"})
	if err != nil || len(byBranch) != 1 || byBranch[0].PR.ID != "pr-001" {
		t.Fatalf("按分支筛选失败：%v %+v", err, byBranch)
	}
	if _, err := f.svc.List(context.Background(), spaceID, pr.Filter{Status: "draft"}); err == nil {
		t.Fatal("非法筛选应报错")
	}
}

func TestListComputesDynamicFields(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	f.create(t, "012-a/x", "标题")
	f.branches.snapshots["012-a/x"] = BranchSnapshot{
		Exists: true, Worktree: "wt/012-a/x", CurrentHead: commit('b'),
		LastVerify: &VerifySummary{Commit: commit('b'), Result: "passed", Time: now},
	}
	views, err := f.svc.List(context.Background(), spaceID, pr.Filter{})
	if err != nil || len(views) != 1 {
		t.Fatalf("列表失败：%v %+v", err, views)
	}
	if views[0].HeadMatchesPR {
		t.Fatal("HEAD 与 PR 提交不一致时 HeadMatchesPR 应为 false")
	}
}

func TestGetByIDAndBranch(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	f.branches.registered("012-a/y", commit('b'))
	f.create(t, "012-a/x", "一")
	f.create(t, "012-a/y", "二")

	byID, err := f.svc.Get(context.Background(), spaceID, "PR-002")
	if err != nil || byID.PR.ID != "pr-002" {
		t.Fatalf("按编号获取失败：%+v %v", byID, err)
	}
	byBranch, err := f.svc.Get(context.Background(), spaceID, "012-a/y")
	if err != nil || byBranch.PR.ID != "pr-002" {
		t.Fatalf("按分支获取失败：%+v %v", byBranch, err)
	}
	if _, err := f.svc.Get(context.Background(), spaceID, "pr-999"); err == nil {
		t.Fatal("不存在的编号应报错")
	}
	if _, err := f.svc.Get(context.Background(), "ffffffffffffffff", "pr-001"); err == nil {
		t.Fatal("未登记的空间应报错")
	}
}

func TestUpdateTextAndSync(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	view := f.create(t, "012-a/x", "旧标题")

	updated, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{
		Title: pointer(" 新标题 "), Description: pointer("新描述"), Note: pointer(" 备注 "),
	})
	if err != nil || updated.PR.Title != "新标题" || updated.PR.Description != "新描述" || updated.PR.Note != "备注" {
		t.Fatalf("更新文本失败：%v %+v", err, updated)
	}

	if _, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{}); err == nil {
		t.Fatal("未指定任何字段应报错")
	}

	f.branches.registered("012-a/x", commit('b'))
	synced, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Sync: true})
	if err != nil || synced.PR.Commit != commit('b') {
		t.Fatalf("同步提交失败：%v %+v", err, synced)
	}
	if !synced.HeadMatchesPR {
		t.Fatal("同步后 HEAD 应与 PR 提交一致")
	}
	if _, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Sync: true, Title: pointer("同步并改标题")}); err != nil {
		t.Fatalf("同步并改标题应成功：%v", err)
	}
}

func TestUpdateSyncRejectsUnsubmittedHead(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	view := f.create(t, "012-a/x", "标题")

	delete(f.branches.commits, "012-a/x")
	if _, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Sync: true}); err == nil ||
		!strings.Contains(err.Error(), "没有自测通过记录") {
		t.Fatalf("未自测的新 HEAD 应被拦截：%v", err)
	}
	if f.store.board.State().Items[0].Commit != commit('a') {
		t.Fatal("同步失败不应改动提交号")
	}
}

func TestUpdateSyncRejectsNonOpenPR(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	view := f.create(t, "012-a/x", "标题")
	if _, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Status: pointer(pr.StatusClosed)}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Sync: true})
	if err == nil || !strings.Contains(err.Error(), "只有 open 的 PR 才能同步提交") {
		t.Fatalf("非 open 的 PR 不应允许同步：%v", err)
	}
}

func TestUpdateStatusFlow(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	f.branches.registered("012-a/y", commit('b'))
	view := f.create(t, "012-a/x", "标题")

	merged, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{
		Status: pointer(pr.StatusMerged), Note: pointer("已合入"),
	})
	if err != nil || merged.PR.Status != pr.StatusMerged || merged.PR.Note != "已合入" || merged.PR.ClosedAt == nil {
		t.Fatalf("合并失败：%v %+v", err, merged)
	}
	if _, err := f.svc.Update(context.Background(), spaceID, view.PR.ID, UpdateInput{Title: pointer("改")}); err == nil {
		t.Fatal("merged 后不可修改")
	}

	second := f.create(t, "012-a/y", "另一条")
	closed, err := f.svc.Update(context.Background(), spaceID, second.PR.ID, UpdateInput{Status: pointer(pr.StatusClosed)})
	if err != nil || closed.PR.Status != pr.StatusClosed {
		t.Fatalf("关闭失败：%v %+v", err, closed)
	}
	reopened, err := f.svc.Update(context.Background(), spaceID, second.PR.ID, UpdateInput{Status: pointer(pr.StatusOpen)})
	if err != nil || reopened.PR.Status != pr.StatusOpen || reopened.PR.ClosedAt != nil {
		t.Fatalf("重新打开失败：%v %+v", err, reopened)
	}
}

func TestRetiredBranchView(t *testing.T) {
	f := newFixture(t)
	f.branches.registered("012-a/x", commit('a'))
	view := f.create(t, "012-a/x", "标题")

	delete(f.branches.snapshots, "012-a/x")
	delete(f.branches.commits, "012-a/x")

	got, err := f.svc.Get(context.Background(), spaceID, view.PR.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.BranchExists || got.Worktree != "" || got.CurrentHead != "" || got.HeadMatchesPR || got.LastVerify != nil {
		t.Fatalf("退役后的动态字段应全部为空：%+v", got)
	}
	if got.PR.Status != pr.StatusOpen {
		t.Fatal("退役不应改变 PR 状态")
	}
}

func TestNewDefaultsNow(t *testing.T) {
	svc := New(Deps{Spaces: &fakeSpaces{}, Store: newMemStore(), Branches: newFakeBranches()})
	if svc.d.Now == nil {
		t.Fatal("Now 为 nil 时应默认 time.Now")
	}
}
