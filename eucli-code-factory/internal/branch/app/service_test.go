package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const spaceID space.ID = "0123456789abcdef"

var headA = strings.Repeat("a", 40)

// fakeGit 用内存模拟 git：工作树 → 分支、各工作树的提交号、改动与忽略路径。
type fakeGit struct {
	mu        sync.Mutex
	worktrees map[string]string
	heads     map[string]string
	headErrs  map[string]error
	changes   map[string][]string
	ignored   map[string][]string
	branches  map[string]bool
	onHead    func(dir string) // 每次读取提交号时调用，用于模拟自测期间的提交
}

func newFakeGit(sp spaceapp.Space) *fakeGit {
	return &fakeGit{
		worktrees: map[string]string{
			sp.Layout.SourceRepo():                      sp.Config.MainBranch,
			sp.Layout.Worktree(space.IntegrationCell()): space.IntegrationBranch,
		},
		heads: map[string]string{}, headErrs: map[string]error{},
		changes: map[string][]string{}, ignored: map[string][]string{},
		branches: map[string]bool{},
	}
}

func (g *fakeGit) CurrentBranch(_ context.Context, dir string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.worktrees[dir], nil
}
func (g *fakeGit) Head(_ context.Context, dir string) (string, error) {
	if g.onHead != nil {
		g.onHead(dir)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err, ok := g.headErrs[dir]; ok {
		return "", err
	}
	if h, ok := g.heads[dir]; ok {
		return h, nil
	}
	return headA, nil
}
func (g *fakeGit) Changes(_ context.Context, dir string) ([]string, error) {
	return g.changes[dir], nil
}
func (g *fakeGit) IgnoredPaths(_ context.Context, dir string) ([]string, error) {
	return g.ignored[dir], nil
}
func (g *fakeGit) BranchExists(_ context.Context, _, b string) (bool, error) {
	return g.branches[b], nil
}
func (g *fakeGit) AddWorktree(_ context.Context, _, path, b, _ string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.worktrees[path], g.branches[b] = b, true
	return os.MkdirAll(path, 0o755)
}
func (g *fakeGit) RemoveWorktree(_ context.Context, _, path string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.worktrees, path)
	return os.RemoveAll(path)
}
func (g *fakeGit) PruneWorktrees(context.Context, string) error { return nil }
func (g *fakeGit) DeleteBranch(_ context.Context, _, b string) error {
	delete(g.branches, b)
	return nil
}
func (g *fakeGit) WorktreeBranches(context.Context, string) (map[string]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := map[string]string{}
	for k, v := range g.worktrees {
		out[k] = v
	}
	return out, nil
}

type fakeSpaces struct {
	sp spaceapp.Space
	mu sync.Mutex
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
	return fn()
}

type memRegistries struct{ state branch.RegistryState }

func (m *memRegistries) LoadRegistry(string) (*branch.Registry, error) {
	return branch.RestoreRegistry(m.state)
}
func (m *memRegistries) SaveRegistry(_ string, r *branch.Registry) error {
	m.state = r.State()
	return nil
}

type fakeAdapter struct {
	manifestErr error
	exceptions  []adapter.Exception
	calls       []adapter.Command
}

func (a *fakeAdapter) LoadManifest(string) (adapter.Manifest, error) {
	if a.manifestErr != nil {
		return adapter.Manifest{}, a.manifestErr
	}
	return adapter.Manifest{AppName: "mini", Ports: 2, Exceptions: a.exceptions}, nil
}
func (a *fakeAdapter) Run(_ context.Context, _ adapter.Manifest, cmd adapter.Command, _ adapter.Context,
	_ time.Duration, _ string) (adapter.Outcome, error) {
	a.calls = append(a.calls, cmd)
	return adapter.Outcome{Status: adapter.StatusOK}, nil
}

type fakeTester struct {
	err            error
	during         func()
	seedApplicable *bool
	startNotApp    bool
	dataSeeds      int
	debugStarts    []bool
	debugStops     int
}

func (t *fakeTester) Run(context.Context, adapter.Manifest, adapter.Context) error {
	if t.during != nil {
		t.during()
	}
	return t.err
}

func (t *fakeTester) RunDataSeed(context.Context, adapter.Manifest, adapter.Context) (bool, error) {
	t.dataSeeds++
	if t.err != nil {
		return false, t.err
	}
	if t.seedApplicable != nil {
		return *t.seedApplicable, nil
	}
	return true, nil
}

func (t *fakeTester) StartDebug(_ context.Context, _ adapter.Manifest, _ adapter.Context, withSeed bool) (bool, json.RawMessage, error) {
	t.debugStarts = append(t.debugStarts, withSeed)
	if t.err != nil {
		return false, nil, t.err
	}
	if t.startNotApp {
		return false, nil, nil
	}
	return true, json.RawMessage(`{"pid":4321}`), nil
}

func (t *fakeTester) StopDebug(context.Context, adapter.Manifest, adapter.Context) error {
	t.debugStops++
	return t.err
}

type osDirs struct{}

func (osDirs) Ensure(paths ...string) error {
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
	}
	return nil
}
func (osDirs) Remove(p string) error { return os.RemoveAll(p) }
func (osDirs) RemoveIfEmpty(p string) error {
	if entries, err := os.ReadDir(p); err == nil && len(entries) == 0 {
		return os.Remove(p)
	}
	return nil
}
func (osDirs) Exists(p string) (bool, error) {
	_, err := os.Stat(p)
	return err == nil, nil
}

// fakeGuard 拒绝 blocked 中的分支手动退役。
type fakeGuard struct{ blocked map[string]bool }

func (g *fakeGuard) CheckRetire(_ context.Context, _ space.ID, name branch.Name) error {
	if g.blocked[name.String()] {
		return fmt.Errorf("分支 %s 在合并队列中", name)
	}
	return nil
}

type fixture struct {
	svc     *Service
	git     *fakeGit
	regs    *memRegistries
	adapter *fakeAdapter
	tester  *fakeTester
	guard   *fakeGuard
	sp      spaceapp.Space
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "my-app-dev-space")
	cfg, err := space.NewConfig(spaceID, "my-app", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	sp := spaceapp.Space{Config: cfg, Layout: space.NewLayout(root, "my-app")}
	f := &fixture{git: newFakeGit(sp), regs: &memRegistries{}, adapter: &fakeAdapter{}, tester: &fakeTester{},
		guard: &fakeGuard{blocked: map[string]bool{}}, sp: sp}
	f.svc = New(Deps{
		Spaces: &fakeSpaces{sp: sp}, Registries: f.regs, Git: f.git, Adapter: f.adapter, Tester: f.tester,
		Dirs: osDirs{}, RetireGuard: f.guard, Now: func() time.Time { return time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC) },
		DepsTimeout: time.Minute,
	})
	if err := (RegistryInitializer{Registries: f.regs}).InitSpace(context.Background(), sp); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) records(t *testing.T, name string) []branch.VerifyRecord {
	t.Helper()
	reg, _ := f.regs.LoadRegistry("")
	n, _ := branch.ParseName(name)
	recs, err := reg.Verifications(n)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestOpen(t *testing.T) {
	f := newFixture(t)
	opened, err := f.svc.Open(context.Background(), spaceID, "012-sync-engine/storage")
	if err != nil {
		t.Fatal(err)
	}
	if opened.Slot != branch.FirstBranchSlot || opened.Suffix != "012-storage" || opened.PortBase != 20020 ||
		opened.DepsStatus != "ok" {
		t.Fatalf("开分支结果不对：%+v", opened)
	}
	if f.git.worktrees[opened.Worktree] != "012-sync-engine/storage" {
		t.Fatal("应在工作树上建出分支")
	}
	if ok, _ := (osDirs{}).Exists(f.sp.Layout.Runtime(mustCell(t, "012-sync-engine/storage")).QuickBuild); !ok {
		t.Fatal("应建出运行区")
	}
	if len(f.adapter.calls) != 1 || f.adapter.calls[0] != adapter.CmdDeps {
		t.Fatalf("开分支后应准备依赖：%v", f.adapter.calls)
	}
}

func mustCell(t *testing.T, name string) space.Cell {
	t.Helper()
	n, err := branch.ParseName(name)
	if err != nil {
		t.Fatal(err)
	}
	return n.Cell()
}

func TestOpenKeepsBranchWhenDepsFail(t *testing.T) {
	f := newFixture(t)
	f.adapter.manifestErr = errors.New("适配器清单不合法")
	opened, err := f.svc.Open(context.Background(), spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if opened.DepsStatus != "failed" || !strings.Contains(opened.DepsReason, "适配器清单不合法") {
		t.Fatalf("依赖准备失败应如实报告：%+v", opened)
	}
	if st, _ := f.svc.Status(context.Background(), spaceID); len(st.Branches) != 1 {
		t.Fatal("依赖准备失败不应撤销分支")
	}
}

func TestOpenRejectsExistingGitBranch(t *testing.T) {
	f := newFixture(t)
	f.git.branches["012-a/x"] = true
	if _, err := f.svc.Open(context.Background(), spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "git 中已有分支") {
		t.Fatalf("git 中已有同名分支时应拒绝，实际：%v", err)
	}
	if st, _ := f.svc.Status(context.Background(), spaceID); len(st.Branches) != 0 {
		t.Fatal("被拒绝时不应登记")
	}
}

func TestVerifyRecordsResults(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")

	if v, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err != nil || v.Commit != headA {
		t.Fatalf("自测应通过：%+v，%v", v, err)
	}
	f.tester.err = errors.New("test 失败：3 项不通过")
	f.git.heads[opened.Worktree] = strings.Repeat("b", 40)
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err == nil {
		t.Fatal("测试失败时自测应失败")
	}
	recs := f.records(t, "012-a/x")
	if len(recs) != 2 || recs[0].Result != branch.VerifyPassed || recs[1].Result != branch.VerifyFailed ||
		!strings.Contains(recs[1].Reason, "3 项不通过") {
		t.Fatalf("自测记录不对：%+v", recs)
	}
}

func TestVerifyRejectsDirtyTreeWithoutRecord(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	f.git.changes[opened.Worktree] = []string{"?? new.txt"}
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未提交的改动") {
		t.Fatalf("有未提交的改动时应拒绝自测，实际：%v", err)
	}
	if len(f.records(t, "012-a/x")) != 0 {
		t.Fatal("拒绝自测时不应写记录")
	}
}

func TestVerifyFailsOnUnregisteredException(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	f.git.ignored[opened.Worktree] = []string{".pytest_cache/"}
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), ".pytest_cache") {
		t.Fatalf("未登记的例外应使自测失败，实际：%v", err)
	}
	if recs := f.records(t, "012-a/x"); len(recs) != 1 || recs[0].Result != branch.VerifyFailed {
		t.Fatalf("应写入失败记录：%+v", recs)
	}
}

func TestVerifyDiscardsResultWhenHeadMoves(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	f.tester.during = func() { f.git.heads[opened.Worktree] = strings.Repeat("c", 40) }
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "作废") {
		t.Fatalf("自测期间提交变化应作废结果，实际：%v", err)
	}
	if len(f.records(t, "012-a/x")) != 0 {
		t.Fatal("作废的自测不应写记录")
	}
}

func TestRetireFreesSlotAndCleansUp(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	if err := f.svc.Retire(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := (osDirs{}).Exists(filepath.Dir(opened.Worktree)); ok {
		t.Fatal("任务下已没有分支时，应清理任务的工作树目录")
	}
	again, err := f.svc.Open(ctx, spaceID, "015-b/y")
	if err != nil || again.Slot != opened.Slot {
		t.Fatalf("退役后槽位应被复用：%+v，%v", again, err)
	}
	if err := f.svc.Retire(ctx, spaceID, "012-a/x"); err == nil {
		t.Fatal("退役未登记的分支应当报错")
	}
}

func TestRetireGuardBlocksManualRetireOnly(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	f.guard.blocked["012-a/x"] = true
	if err := f.svc.Retire(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "合并队列") {
		t.Fatalf("被检查拒绝时应不能手动退役，实际：%v", err)
	}
	if ok, _ := (osDirs{}).Exists(opened.Worktree); !ok {
		t.Fatal("被拒绝的退役不应删除工作树")
	}
	if err := f.svc.RetireMerged(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatalf("合并队列的退役不受手动退役检查限制：%v", err)
	}
	if st, _ := f.svc.Status(ctx, spaceID); len(st.Branches) != 0 {
		t.Fatal("退役后应注销分支")
	}
}

func TestCheckQueueable(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未登记") {
		t.Fatalf("未登记的分支不能排队，实际：%v", err)
	}
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	if _, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "没有自测通过记录") {
		t.Fatalf("没有自测通过记录时不能排队，实际：%v", err)
	}
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if commit, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err != nil || commit != headA {
		t.Fatalf("自测通过后应能排队：%s，%v", commit, err)
	}

	f.git.ignored[opened.Worktree] = []string{".cache/"}
	if _, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未登记的例外") {
		t.Fatalf("有未登记的例外时不能排队，实际：%v", err)
	}
	f.git.ignored[opened.Worktree] = nil
	f.git.changes[opened.Worktree] = []string{" M a.go"}
	if _, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未提交的改动") {
		t.Fatalf("有未提交的改动时不能排队，实际：%v", err)
	}
	f.git.changes[opened.Worktree] = nil
	f.git.worktrees[opened.Worktree] = "other"
	if _, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "应在分支") {
		t.Fatalf("工作树不在该分支上时不能排队，实际：%v", err)
	}
}

func TestCheckSubmittable(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CheckSubmittable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未登记") {
		t.Fatalf("未登记的分支不能提交，实际：%v", err)
	}
	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	if _, err := f.svc.CheckSubmittable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "没有自测通过记录") {
		t.Fatalf("没有自测通过记录时不能提交，实际：%v", err)
	}
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if commit, err := f.svc.CheckSubmittable(ctx, spaceID, "012-a/x"); err != nil || commit != headA {
		t.Fatalf("自测通过后应能提交：%s，%v", commit, err)
	}
	f.git.changes[opened.Worktree] = []string{" M a.go"}
	if _, err := f.svc.CheckSubmittable(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "未提交的改动") {
		t.Fatalf("有未提交的改动时不能提交，实际：%v", err)
	}
	// 旧的 CheckQueueable 直接委托 CheckSubmittable，行为完全一致。
	f.git.changes[opened.Worktree] = nil
	if commit, err := f.svc.CheckQueueable(ctx, spaceID, "012-a/x"); err != nil || commit != headA {
		t.Fatalf("CheckQueueable 应与 CheckSubmittable 一致：%s，%v", commit, err)
	}
}

func TestStatusIncludesMainCommit(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	st, err := f.svc.Status(ctx, spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if st.MainCommit != headA {
		t.Fatalf("应填入主分支当前提交：%q", st.MainCommit)
	}

	// 主分支提交读取失败时只留空，不阻断状态查询。
	f.git.headErrs[f.sp.Layout.SourceRepo()] = errors.New("git 读取失败")
	st, err = f.svc.Status(ctx, spaceID)
	if err != nil || st.MainCommit != "" {
		t.Fatalf("读取主分支提交失败时状态仍应可用：%+v，%v", st, err)
	}
}

func TestSnapshot(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Snapshot(ctx, spaceID, "bad"); err == nil {
		t.Fatal("不合法的分支名应当报错")
	}
	snap, err := f.svc.Snapshot(ctx, spaceID, "012-a/x")
	if err != nil || snap.Exists || snap.Worktree != "" || snap.CurrentHead != "" || snap.LastVerify != nil {
		t.Fatalf("未登记的分支应返回不存在的空快照：%+v，%v", snap, err)
	}

	opened, _ := f.svc.Open(ctx, spaceID, "012-a/x")
	snap, err = f.svc.Snapshot(ctx, spaceID, "012-a/x")
	if err != nil || !snap.Exists || snap.Worktree != opened.Worktree || snap.CurrentHead != headA || snap.LastVerify != nil {
		t.Fatalf("已登记但未自测的分支快照不对：%+v，%v", snap, err)
	}
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	snap, err = f.svc.Snapshot(ctx, spaceID, "012-a/x")
	if err != nil || snap.LastVerify == nil || snap.LastVerify.Commit != headA || snap.LastVerify.Result != string(branch.VerifyPassed) {
		t.Fatalf("应填入最近一次自测记录：%+v，%v", snap, err)
	}

	// 读取 HEAD 失败不应报错，CurrentHead 留空，其他字段照常。
	f.git.headErrs[opened.Worktree] = errors.New("工作树异常")
	snap, err = f.svc.Snapshot(ctx, spaceID, "012-a/x")
	if err != nil || !snap.Exists || snap.Worktree != opened.Worktree || snap.CurrentHead != "" || snap.LastVerify == nil {
		t.Fatalf("读取 HEAD 失败时应降级为空提交号：%+v，%v", snap, err)
	}
}

func TestStatusReportsUnregisteredWorktree(t *testing.T) {
	f := newFixture(t)
	f.git.worktrees[filepath.Join(f.sp.Layout.Root(), "worktrees", "stray")] = "stray"
	st, err := f.svc.Status(context.Background(), spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Problems) != 1 || !strings.Contains(st.Problems[0], "未登记的工作树") {
		t.Fatalf("应报告未登记的工作树：%v", st.Problems)
	}
	if _, err := f.svc.Open(context.Background(), spaceID, "012-a/x"); err == nil {
		t.Fatal("开发空间不一致时应拒绝开分支")
	}
}

func TestEnv(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Open(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	env, err := f.svc.Env(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "EUCLI_CF_INSTANCE_SUFFIX=012-x") || !strings.Contains(joined, "EUCLI_CF_PORT_COUNT=2") {
		t.Fatalf("环境变量不对：%v", env)
	}
}

func TestDevLoopDataSeedAndDebugInstance(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	opened, err := f.svc.Open(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}

	// 开发期允许未提交改动：data seed 与 instance start/stop 照常执行，且不写入自测记录。
	f.git.changes[opened.Worktree] = []string{" M wip.go"}
	seeded, err := f.svc.DataSeed(ctx, spaceID, "012-a/x")
	if err != nil || !seeded.Applicable || f.tester.dataSeeds != 1 {
		t.Fatalf("开发期 data seed 应成功：%+v，%v", seeded, err)
	}
	started, err := f.svc.InstanceStart(ctx, spaceID, "012-a/x", true)
	if err != nil || !started.Applicable || started.PortBase != opened.PortBase || string(started.StartData) != `{"pid":4321}` {
		t.Fatalf("开发期 instance start 应成功：%+v，%v", started, err)
	}
	st, err := f.svc.Status(ctx, spaceID)
	if err != nil || len(st.Branches) != 1 || !st.Branches[0].DebugRunning || st.Branches[0].LastVerify != nil {
		t.Fatalf("启动调试实例后应登记 debugRunning 且不写自测记录：%+v", st.Branches)
	}

	// 再次启动调试实例、或执行 data seed 前，自动停止旧调试实例。
	if _, err := f.svc.InstanceStart(ctx, spaceID, "012-a/x", false); err != nil {
		t.Fatal(err)
	}
	if f.tester.debugStops != 1 {
		t.Fatalf("重开调试实例前应自动停旧实例，实际停止次数 %d", f.tester.debugStops)
	}

	// 执行 verify 前自动停止运行中的调试实例。
	f.git.changes[opened.Worktree] = nil
	if _, err := f.svc.Verify(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if f.tester.debugStops != 2 {
		t.Fatalf("verify 前应自动停掉调试实例，实际停止次数 %d", f.tester.debugStops)
	}

	// 未运行时 instance stop 幂等成功且不调底层 StopDebug。
	stopped, err := f.svc.InstanceStop(ctx, spaceID, "012-a/x")
	if err != nil || stopped.Stopped || f.tester.debugStops != 2 {
		t.Fatalf("未运行时 instance stop 应幂等返回 stopped=false：%+v，%v", stopped, err)
	}

	// 退役前同样自动停止运行中的调试实例。
	if _, err := f.svc.InstanceStart(ctx, spaceID, "012-a/x", false); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Retire(ctx, spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if f.tester.debugStops != 3 {
		t.Fatalf("退役前应自动停掉调试实例，实际停止次数 %d", f.tester.debugStops)
	}
}
