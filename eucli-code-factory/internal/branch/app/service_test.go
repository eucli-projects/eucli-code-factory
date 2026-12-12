package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const spaceID space.ID = "0123456789abcdef"

var (
	headA   = strings.Repeat("a", 40)
	mainTip = strings.Repeat("c", 40)
)

// fakeGit 用内存模拟 git：工作树 → 分支、各工作树的提交号、本地分支。
type fakeGit struct {
	mu        sync.Mutex
	worktrees map[string]string
	heads     map[string]string
	branches  map[string]bool
	addedFrom string            // 最近一次开工作树的起点
	checkout  map[string]string // 开工作树时检出的文件（相对路径 → 内容）
}

func newFakeGit(sp spaceapp.Space) *fakeGit {
	return &fakeGit{worktrees: map[string]string{sp.Layout.SourceRepo(): sp.Config.MainBranch},
		heads: map[string]string{}, branches: map[string]bool{}}
}

func (g *fakeGit) CurrentBranch(_ context.Context, dir string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.worktrees[dir], nil
}
func (g *fakeGit) Head(_ context.Context, dir string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if h, ok := g.heads[dir]; ok {
		return h, nil
	}
	return headA, nil
}
func (g *fakeGit) ResolveCommit(context.Context, string, string) (string, error) { return mainTip, nil }
func (g *fakeGit) BranchExists(_ context.Context, _, b string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.branches[b], nil
}
func (g *fakeGit) AddWorktree(_ context.Context, _, path, b, start string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.worktrees[path], g.branches[b], g.addedFrom = b, true, start
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	for rel, content := range g.checkout {
		file := filepath.Join(path, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}
func (g *fakeGit) RemoveWorktree(_ context.Context, _, path string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.worktrees, path)
	return os.RemoveAll(path)
}
func (g *fakeGit) PruneWorktrees(context.Context, string) error { return nil }
func (g *fakeGit) DeleteBranch(_ context.Context, _, b string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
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

// fakeAdapter：提交中的文件放在内存里，工作树中的文件读写真实目录；清单内容按约定的文本映射到预设清单。
type fakeAdapter struct {
	commitFiles map[string]string
	manifests   map[string]adapter.Manifest // 清单文本 → 清单
	writeErr    error
}

func (a *fakeAdapter) ReadAtCommit(_ context.Context, _, commit, rel string) ([]byte, bool, error) {
	if commit != mainTip {
		return nil, false, fmt.Errorf("应从起点提交 %s 读取，实际 %s", mainTip, commit)
	}
	content, ok := a.commitFiles[rel]
	return []byte(content), ok, nil
}
func (a *fakeAdapter) ReadInWorktree(dir, rel string) ([]byte, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}
func (a *fakeAdapter) ParseManifest(data []byte, _ string) (adapter.Manifest, error) {
	m, ok := a.manifests[string(data)]
	if !ok {
		return adapter.Manifest{}, fmt.Errorf("清单 %q 不合法", data)
	}
	return m, nil
}
func (a *fakeAdapter) Write(dir string, writes []adapter.Write) error {
	if a.writeErr != nil {
		return a.writeErr
	}
	for _, w := range writes {
		path := filepath.Join(dir, filepath.FromSlash(w.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, w.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// fakePorts 用内存分配表模拟全局端口服务：保留仍可用的、换掉被占用的、补齐缺少的、释放不再需要的。
type fakePorts struct {
	owners   map[portOwner]map[string]int
	occupied map[int]bool
}

type portOwner struct{ space, branch string }

// fakePortRange 与测试环境使用的端口范围一致。
const (
	fakePortFrom = 20000
	fakePortTo   = 20099
)

func newFakePorts() *fakePorts {
	return &fakePorts{owners: map[portOwner]map[string]int{}, occupied: map[int]bool{}}
}

func (p *fakePorts) Ensure(sp, b string, names []string) (map[string]int, error) {
	owner := portOwner{space: sp, branch: b}
	want := map[string]bool{}
	for _, name := range names {
		want[name] = true
	}
	taken := map[int]bool{}
	kept := map[string]int{}
	for other, ports := range p.owners {
		if other == owner {
			continue
		}
		for _, port := range ports {
			taken[port] = true
		}
	}
	for name, port := range p.owners[owner] {
		if want[name] && !p.occupied[port] {
			kept[name] = port
			taken[port] = true
		}
	}
	missing := make([]string, 0, len(want))
	for name := range want {
		if _, ok := kept[name]; !ok {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	candidate := fakePortFrom
	for _, name := range missing {
		for ; candidate <= fakePortTo && (taken[candidate] || p.occupied[candidate]); candidate++ {
		}
		if candidate > fakePortTo {
			return nil, fmt.Errorf("端口范围 %d-%d 内已没有可用端口", fakePortFrom, fakePortTo)
		}
		kept[name] = candidate
		taken[candidate] = true
		candidate++
	}
	if len(kept) == 0 {
		delete(p.owners, owner)
	} else {
		p.owners[owner] = kept
	}
	return clonePorts(kept), nil
}

func (p *fakePorts) Release(sp, b string) (map[string]int, error) {
	owner := portOwner{space: sp, branch: b}
	released := clonePorts(p.owners[owner])
	delete(p.owners, owner)
	return released, nil
}

func (p *fakePorts) Of(sp, b string) (map[string]int, error) {
	return clonePorts(p.owners[portOwner{space: sp, branch: b}]), nil
}

func (p *fakePorts) OfSpace(sp string) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	for owner, ports := range p.owners {
		if owner.space == sp {
			out[owner.branch] = clonePorts(ports)
		}
	}
	return out, nil
}

// state 导出全部分配，供测试断言没有遗留端口。
func (p *fakePorts) state() []portAllocation {
	out := make([]portAllocation, 0, len(p.owners))
	for owner, ports := range p.owners {
		for name, port := range ports {
			out = append(out, portAllocation{Space: owner.space, Branch: owner.branch, Name: name, Port: port})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

type portAllocation struct {
	Space  string
	Branch string
	Name   string
	Port   int
}

func clonePorts(ports map[string]int) map[string]int {
	out := make(map[string]int, len(ports))
	for name, port := range ports {
		out[name] = port
	}
	return out
}

type osDirs struct{}

func (osDirs) Remove(p string) error { return os.RemoveAll(p) }
func (osDirs) RemoveIfEmpty(p string) error {
	entries, err := os.ReadDir(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return nil
	}
	return os.Remove(p)
}
func (osDirs) Exists(p string) (bool, error) {
	_, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

type env struct {
	sp      spaceapp.Space
	git     *fakeGit
	reg     *memRegistries
	adapter *fakeAdapter
	ports   *fakePorts
	svc     *Service
}

const manifestText = "contract = 4（测试）"

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	sp := spaceapp.Space{Config: space.Config{ID: spaceID, Repo: "my-app", MainBranch: "trunk"},
		Layout: space.NewLayout(root, "my-app")}
	e := &env{sp: sp, git: newFakeGit(sp), reg: &memRegistries{state: branch.RegistryState{}},
		adapter: &fakeAdapter{commitFiles: map[string]string{}, manifests: map[string]adapter.Manifest{}},
		ports:   newFakePorts()}
	e.git.checkout = e.adapter.commitFiles
	e.svc = New(Deps{Spaces: &fakeSpaces{sp: sp}, Registries: e.reg, Git: e.git, Adapter: e.adapter,
		Ports: e.ports, Dirs: osDirs{}})
	return e
}

// withAdapter 让起点提交带上适配器：生成 .env.local，并改写 vite.config.ts 中的端口。
func (e *env) withAdapter(t *testing.T) {
	t.Helper()
	m, err := adapter.NewManifest(adapter.ManifestInput{Contract: adapter.SupportedContract,
		Render:  []adapter.RenderInput{{Template: ".env.example", Target: ".env.local"}},
		Replace: []adapter.ReplaceInput{{File: "vite.config.ts", Match: `port: \d+`, Value: "port: {{port.web}}"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.adapter.manifests[manifestText] = m
	e.adapter.commitFiles[adapter.ManifestPath] = manifestText
	e.adapter.commitFiles[".env.example"] = "API_PORT={{port.api}}\nAPP_ID=my-app-{{instance}}\n"
	e.adapter.commitFiles["vite.config.ts"] = "server: { port: 5173 }\n"
}

func (e *env) worktree(name string) string {
	n, _ := branch.ParseName(name)
	return e.sp.Layout.Worktree(n.Cell())
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestOpenWithoutAdapter(t *testing.T) {
	e := newEnv(t)
	o, err := e.svc.Open(context.Background(), spaceID, "012-sync-engine/storage")
	if err != nil {
		t.Fatal(err)
	}
	want := Opened{Branch: "012-sync-engine/storage", Instance: "012-storage", Worktree: e.worktree("012-sync-engine/storage"),
		Commit: mainTip, Ports: map[string]int{}, Files: []string{}}
	if !reflect.DeepEqual(o, want) {
		t.Fatalf("开分支结果不对：\n%+v\n%+v", o, want)
	}
	if e.git.addedFrom != mainTip {
		t.Fatalf("工作树应从起点提交开出，实际 %s", e.git.addedFrom)
	}
	if !reflect.DeepEqual(e.reg.state.Branches, []string{"012-sync-engine/storage"}) {
		t.Fatalf("应已登记：%v", e.reg.state)
	}
}

func TestOpenAppliesAdapter(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	o, err := e.svc.Open(context.Background(), spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(o.Ports, map[string]int{"api": 20000, "web": 20001}) {
		t.Fatalf("端口不对：%v", o.Ports)
	}
	if !reflect.DeepEqual(o.Files, []string{".env.local", "vite.config.ts"}) {
		t.Fatalf("改写的文件不对：%v", o.Files)
	}
	wt := e.worktree("012-a/x")
	if got := readFile(t, filepath.Join(wt, ".env.local")); got != "API_PORT=20000\nAPP_ID=my-app-012-x\n" {
		t.Fatalf(".env.local = %q", got)
	}
	if got := readFile(t, filepath.Join(wt, "vite.config.ts")); got != "server: { port: 20001 }\n" {
		t.Fatalf("vite.config.ts = %q", got)
	}

	// 第二个分支拿到不同的端口。
	o2, err := e.svc.Open(context.Background(), spaceID, "013-b/y")
	if err != nil {
		t.Fatal(err)
	}
	if o2.Ports["web"] == o.Ports["web"] || o2.Ports["api"] == o.Ports["api"] {
		t.Fatalf("不同分支的端口应不同：%v %v", o.Ports, o2.Ports)
	}
}

// 检出时发生的转换（如 Windows 上把换行转成 CRLF）要保留：改写按工作树里的实际内容进行。
func TestOpenRendersFromCheckedOutContent(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	checkout := map[string]string{}
	for rel, content := range e.adapter.commitFiles {
		checkout[rel] = strings.ReplaceAll(content, "\n", "\r\n")
	}
	e.git.checkout = checkout
	o, err := e.svc.Open(context.Background(), spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(o.Worktree, "vite.config.ts")); got != fmt.Sprintf("server: { port: %d }\r\n", o.Ports["web"]) {
		t.Fatalf("应保留检出时的换行：%q", got)
	}
	if got := readFile(t, filepath.Join(o.Worktree, ".env.local")); !strings.Contains(got, "\r\n") {
		t.Fatalf("模板生成的文件应沿用检出后的模板内容：%q", got)
	}
}

func TestOpenPrecheckFailureLeavesNothing(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	e.adapter.commitFiles["vite.config.ts"] = "没有端口配置\n"
	_, err := e.svc.Open(context.Background(), spaceID, "012-a/x")
	if err == nil || !strings.Contains(err.Error(), "恰好一处") {
		t.Fatalf("预检应失败并说明原因，实际：%v", err)
	}
	e.assertNothingLeft(t, "012-a/x")
}

func TestOpenRollsBackWhenWriteFails(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	e.adapter.writeErr = errors.New("磁盘满")
	if _, err := e.svc.Open(context.Background(), spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "磁盘满") {
		t.Fatalf("写入失败应报错，实际：%v", err)
	}
	e.assertNothingLeft(t, "012-a/x")
}

func (e *env) assertNothingLeft(t *testing.T, name string) {
	t.Helper()
	if len(e.reg.state.Branches) != 0 {
		t.Errorf("不应登记分支：%v", e.reg.state)
	}
	if e.git.branches[name] {
		t.Errorf("不应留下 git 分支 %s", name)
	}
	if ok, _ := (osDirs{}).Exists(e.worktree(name)); ok {
		t.Errorf("不应留下工作树")
	}
	if len(e.ports.state()) != 0 {
		t.Errorf("不应留下端口：%v", e.ports.state())
	}
}

func TestOpenRejects(t *testing.T) {
	e := newEnv(t)
	e.adapter.commitFiles[adapter.ManifestPath] = "contract = 3"
	if _, err := e.svc.Open(context.Background(), spaceID, "012-a/x"); err == nil {
		t.Error("不合法的适配器清单应当失败")
	}
	delete(e.adapter.commitFiles, adapter.ManifestPath)

	e.git.branches["012-a/x"] = true
	if _, err := e.svc.Open(context.Background(), spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "git 中已有分支") {
		t.Errorf("git 中已有同名分支时应当失败，实际：%v", err)
	}
	delete(e.git.branches, "012-a/x")

	if _, err := e.svc.Open(context.Background(), spaceID, "bad"); err == nil {
		t.Error("分支名不合法时应当失败")
	}

	// 已登记分支的工作树被外部删除：登记表与实际不一致，拒绝继续修改登记表。
	if _, err := e.svc.Open(context.Background(), spaceID, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	delete(e.git.worktrees, e.worktree("012-a/x"))
	if _, err := e.svc.Open(context.Background(), spaceID, "013-b/y"); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Errorf("登记表与实际不一致时应当失败，实际：%v", err)
	}
}

func TestRetire(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	ctx := context.Background()
	o, err := e.svc.Open(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Worktree, "uncommitted.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Retire(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatalf("有未提交改动也应直接退役：%v", err)
	}
	if !reflect.DeepEqual(r, Retired{Branch: "012-a/x", ReleasedPorts: o.Ports}) {
		t.Fatalf("退役结果不对：%+v", r)
	}
	e.assertNothingLeft(t, "012-a/x")
	if ok, _ := (osDirs{}).Exists(filepath.Dir(o.Worktree)); ok {
		t.Error("空的任务目录应一并清理")
	}
	if _, err := e.svc.Retire(ctx, spaceID, "012-a/x"); err == nil {
		t.Error("未登记的分支不能退役")
	}

	// 工作树已被外部删除时照常完成退役。
	if _, err := e.svc.Open(ctx, spaceID, "013-b/y"); err != nil {
		t.Fatal(err)
	}
	wt := e.worktree("013-b/y")
	delete(e.git.worktrees, wt)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Retire(ctx, spaceID, "013-b/y"); err != nil {
		t.Fatalf("工作树已不存在时应照常退役：%v", err)
	}
	e.assertNothingLeft(t, "013-b/y")

	// 上次删除中途失败：git 已不再登记这个工作树，但目录还剩一半。重试退役应把它删干净。
	if _, err := e.svc.Open(ctx, spaceID, "014-c/z"); err != nil {
		t.Fatal(err)
	}
	half := e.worktree("014-c/z")
	delete(e.git.worktrees, half)
	if err := os.WriteFile(filepath.Join(half, "leftover.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Retire(ctx, spaceID, "014-c/z"); err != nil {
		t.Fatalf("只剩半个目录时应照常退役：%v", err)
	}
	e.assertNothingLeft(t, "014-c/z")
}

func TestRefreshPorts(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	ctx := context.Background()
	o, err := e.svc.Open(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	// web 的端口被别的程序占用；分支内的适配器新增了 db 端口。
	e.ports.occupied[o.Ports["web"]] = true
	if err := os.MkdirAll(filepath.Join(o.Worktree, ".dev-tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Worktree, adapter.ManifestPath), []byte(manifestText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Worktree, ".env.example"), []byte("API={{port.api}}\nDB={{port.db}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := e.svc.RefreshPorts(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if r.Ports["api"] != o.Ports["api"] {
		t.Errorf("仍空闲的端口应保留：%v → %v", o.Ports, r.Ports)
	}
	if r.Ports["web"] == o.Ports["web"] || r.Ports["db"] == 0 {
		t.Errorf("被占用的应换新、新增的应补齐：%v", r.Ports)
	}
	wantChanges := []PortChange{{Name: "db", New: r.Ports["db"]}, {Name: "web", Old: o.Ports["web"], New: r.Ports["web"]}}
	if !reflect.DeepEqual(r.Changes, wantChanges) {
		t.Errorf("变化不对：%+v，应为 %+v", r.Changes, wantChanges)
	}
	if got := readFile(t, filepath.Join(o.Worktree, "vite.config.ts")); got != fmt.Sprintf("server: { port: %d }\n", r.Ports["web"]) {
		t.Errorf("已改写过的文件应能按同一规则再次改写：%q", got)
	}
	if got := readFile(t, filepath.Join(o.Worktree, ".env.local")); got != fmt.Sprintf("API=%d\nDB=%d\n", r.Ports["api"], r.Ports["db"]) {
		t.Errorf(".env.local 应按工作树当前的模板重新生成：%q", got)
	}
	if _, err := e.svc.RefreshPorts(ctx, spaceID, "099-none/x"); err == nil {
		t.Error("未登记的分支不能刷新")
	}
}

func TestStatusSnapshotHeadAndTasks(t *testing.T) {
	e := newEnv(t)
	e.withAdapter(t)
	ctx := context.Background()
	o, err := e.svc.Open(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Open(ctx, spaceID, "013-b/y"); err != nil {
		t.Fatal(err)
	}

	st, err := e.svc.Status(ctx, spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Branches) != 2 || st.Branches[0].Name != "012-a/x" || !reflect.DeepEqual(st.Branches[0].Ports, o.Ports) ||
		st.Branches[0].Instance != "012-x" || st.MainCommit != headA || len(st.Problems) != 0 {
		t.Fatalf("状态不对：%+v", st)
	}

	e.git.heads[o.Worktree] = strings.Repeat("b", 40)
	if head, err := e.svc.Head(ctx, spaceID, "012-a/x"); err != nil || head != strings.Repeat("b", 40) {
		t.Fatalf("Head = %q，%v", head, err)
	}
	snap, err := e.svc.Snapshot(ctx, spaceID, "012-a/x")
	if err != nil || !snap.Exists || snap.Worktree != o.Worktree || snap.CurrentHead != strings.Repeat("b", 40) {
		t.Fatalf("快照不对：%+v，%v", snap, err)
	}
	if snap, err := e.svc.Snapshot(ctx, spaceID, "099-none/x"); err != nil || snap.Exists {
		t.Fatalf("未登记分支的快照应为不存在：%+v，%v", snap, err)
	}

	e.git.worktrees[o.Worktree] = "something-else"
	if _, err := e.svc.Head(ctx, spaceID, "012-a/x"); err == nil {
		t.Error("工作树不在登记的分支上时 Head 应当失败")
	}
	if st, _ := e.svc.Status(ctx, spaceID); len(st.Problems) != 1 {
		t.Errorf("应报告一个不一致问题：%v", st.Problems)
	}

	got, err := e.svc.BranchesForTask(e.sp.Layout.Root(), "012-a")
	if err != nil || !reflect.DeepEqual(got, []string{"012-a/x"}) {
		t.Fatalf("BranchesForTask = %v，%v", got, err)
	}
}

func TestViews(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a, err := e.svc.Open(ctx, spaceID, "012-a/x")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.svc.Open(ctx, spaceID, "013-b/y")
	if err != nil {
		t.Fatal(err)
	}
	e.git.heads[a.Worktree] = strings.Repeat("b", 40)
	e.git.worktrees[b.Worktree] = "elsewhere"

	views, err := e.svc.Views(ctx, spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 3 {
		t.Fatalf("应有主分支与两个登记分支：%+v", views)
	}
	main, x, y := views[0], views[1], views[2]
	gitDir := filepath.Join(e.sp.Layout.SourceRepo(), ".git")
	if !main.Main || main.Name != "trunk" || main.Worktree != e.sp.Layout.SourceRepo() || main.Head != headA ||
		main.GitDir != gitDir {
		t.Errorf("主分支视图不对：%+v", main)
	}
	if x.Main || x.Name != "012-a/x" || x.Head != strings.Repeat("b", 40) || x.Problem != "" || x.GitDir != gitDir {
		t.Errorf("正常分支视图不对：%+v", x)
	}
	if y.Name != "013-b/y" || y.Head != "" || !strings.Contains(y.Problem, "elsewhere") {
		t.Errorf("切走的分支应无 HEAD 并说明原因：%+v", y)
	}
}
