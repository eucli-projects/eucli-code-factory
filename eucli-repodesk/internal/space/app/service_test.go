package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	space "eucli-repodesk/internal/space/domain"
)

type fakeDiscoverer struct {
	repos map[string][]space.DiscoveredRepo
}

func (f *fakeDiscoverer) DiscoverRepos(root string) ([]space.DiscoveredRepo, error) {
	list, ok := f.repos[space.PathKey(root)]
	if !ok {
		return nil, fmt.Errorf("无法访问目录 %s", root)
	}
	return list, nil
}

type fakeGit struct {
	worktrees map[string][]space.WorktreeInfo
	locals    map[string]map[string]string
}

func (f *fakeGit) InspectWorktrees(_ context.Context, repo string) ([]space.WorktreeInfo, string, error) {
	wts, ok := f.worktrees[space.PathKey(repo)]
	if !ok {
		return nil, "", fmt.Errorf("找不到仓库 %s", repo)
	}
	return wts, filepath.Join(repo, ".git"), nil
}

func (f *fakeGit) LocalBranches(_ context.Context, repo string) (map[string]string, error) {
	return f.locals[space.PathKey(repo)], nil
}

type memDir struct {
	spaces []space.Registration
}

func (m *memDir) LoadSpaces() ([]space.Registration, error) {
	out := make([]space.Registration, len(m.spaces))
	copy(out, m.spaces)
	return out, nil
}

func (m *memDir) SaveSpaces(list []space.Registration) error {
	m.spaces = make([]space.Registration, len(list))
	copy(m.spaces, list)
	return nil
}

func newTestService(t *testing.T) (*Service, *fakeDiscoverer, *fakeGit, *memDir) {
	t.Helper()
	seq := 0
	discoverer := &fakeDiscoverer{repos: map[string][]space.DiscoveredRepo{}}
	git := &fakeGit{
		worktrees: map[string][]space.WorktreeInfo{},
		locals:    map[string]map[string]string{},
	}
	dir := &memDir{}
	svc := New(Deps{
		Discoverer: discoverer,
		Git:        git,
		Directory:  dir,
		NewID: func() (space.ID, error) {
			seq++
			return space.ID(fmt.Sprintf("%016x", seq)), nil
		},
		Canonical: func(p string) (string, error) { return filepath.Clean(p), nil },
	})
	return svc, discoverer, git, dir
}

func TestRegisterIdempotentMultiRepoStatusResolveAndUnregister(t *testing.T) {
	ctx := context.Background()
	svc, disc, git, _ := newTestService(t)

	// 多仓库工作区（含两个独立子仓库：demo 带关联工作树，management 单主工作树）。
	wsRoot := filepath.Join(t.TempDir(), "multi-ws")
	wsRepo := filepath.Join(wsRoot, "demo")
	wsMgmt := filepath.Join(wsRoot, "management")
	wsWT := filepath.Join(wsRoot, "worktrees", "feat-a")
	disc.repos[space.PathKey(wsRoot)] = []space.DiscoveredRepo{
		{ID: "demo", Name: "demo", Root: wsRepo},
		{ID: "management", Name: "management", Root: wsMgmt},
	}

	sha1 := strings.Repeat("1", 40)
	sha2 := strings.Repeat("2", 40)
	sha3 := strings.Repeat("3", 40)
	git.worktrees[space.PathKey(wsRepo)] = []space.WorktreeInfo{
		{Path: wsRepo, Main: true, Branch: "main", Head: sha1, Exists: true},
		{Path: wsWT, Main: false, Branch: "feat/a", Head: sha2, Exists: true},
	}
	git.locals[space.PathKey(wsRepo)] = map[string]string{
		"main":   sha1,
		"feat/a": sha2,
		"fix/b":  sha3,
	}
	git.worktrees[space.PathKey(wsMgmt)] = []space.WorktreeInfo{
		{Path: wsMgmt, Main: true, Branch: "docs", Head: sha3, Exists: true},
	}
	git.locals[space.PathKey(wsMgmt)] = map[string]string{"docs": sha3}

	// 普通仓库（含一个外部工作树）。
	plainRoot := filepath.Join(t.TempDir(), "plain-repo")
	plainWT := filepath.Join(t.TempDir(), "plain-repo-wt")
	disc.repos[space.PathKey(plainRoot)] = []space.DiscoveredRepo{
		{ID: ".", Name: "plain-repo", Root: plainRoot},
	}
	git.worktrees[space.PathKey(plainRoot)] = []space.WorktreeInfo{
		{Path: plainRoot, Main: true, Branch: "master", Head: sha1, Exists: true},
		{Path: plainWT, Main: false, Branch: "hotfix", Head: sha2, Exists: true},
	}
	git.locals[space.PathKey(plainRoot)] = map[string]string{"master": sha1, "hotfix": sha2}

	// 相对路径必须被拒绝。
	if _, err := svc.Register("relative/path"); err == nil {
		t.Fatal("相对路径应当被拒绝")
	}

	// 登记多仓库目录，再次登记同一路径应幂等返回相同 ID。
	reg1, err := svc.Register(wsRoot)
	if err != nil || reg1.Kind != space.KindMultiRepo || reg1.RepoCount != 2 {
		t.Fatalf("登记多仓库目录失败：%+v, %v", reg1, err)
	}
	reg1Again, err := svc.Register(wsRoot)
	if err != nil || reg1Again.ID != reg1.ID {
		t.Fatalf("重复登记应返回同一 ID：first=%+v again=%+v err=%v", reg1, reg1Again, err)
	}

	// 登记普通本地 Git 仓库。
	reg2, err := svc.Register(plainRoot)
	if err != nil || reg2.Kind != space.KindRepo || reg2.RepoCount != 1 {
		t.Fatalf("登记普通仓库失败：%+v, %v", reg2, err)
	}

	list, err := svc.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("List 数量不对：%+v, %v", list, err)
	}

	// Status 应返回全部子仓库各自的状态，并默认填充首个子仓库的便捷汇总字段。
	st, err := svc.Status(ctx, reg1.ID)
	if err != nil {
		t.Fatalf("Status 失败：%v", err)
	}
	if st.Kind != space.KindMultiRepo || len(st.Repos) != 2 || st.MainBranch != "main" || st.MainCommit != sha1 || len(st.Branches) != 3 {
		t.Fatalf("Status 不对：%+v", st)
	}
	if st.Repos[1].ID != "management" || st.Repos[1].MainBranch != "docs" || len(st.Repos[1].Branches) != 1 {
		t.Fatalf("第二个子仓库 Status 不对：%+v", st.Repos[1])
	}

	// Targets / FileTargets 按 repoID 精确路由至对应子仓库。
	mgmtTargets, err := svc.Targets(ctx, reg1.ID, "management")
	if err != nil || len(mgmtTargets) != 1 || mgmtTargets[0].Name != "docs" {
		t.Fatalf("Targets(management) 不对：%+v, %v", mgmtTargets, err)
	}
	fileSet, err := svc.FileTargets(ctx, reg1.ID, "management")
	if err != nil || fileSet.RepoID != "management" || fileSet.RepoRoot != wsMgmt || len(fileSet.Targets) != 1 {
		t.Fatalf("FileTargets(management) 不对：%+v, %v", fileSet, err)
	}

	// Resolve 覆盖多仓库内部子仓库/工作树与普通仓库外部工作树，并返回所在子仓库 ID。
	locWT, err := svc.Resolve(ctx, filepath.Join(wsWT, "sub"))
	if err != nil || locWT.Registration.ID != reg1.ID || locWT.Area != AreaBranch || locWT.Repo != "demo" || locWT.Branch != "feat/a" {
		t.Fatalf("Resolve 工作树不对：%+v, %v", locWT, err)
	}
	locMgmt, err := svc.Resolve(ctx, filepath.Join(wsMgmt, "notes"))
	if err != nil || locMgmt.Registration.ID != reg1.ID || locMgmt.Area != AreaSourceRepo || locMgmt.Repo != "management" || locMgmt.Branch != "docs" {
		t.Fatalf("Resolve 第二子仓库不对：%+v, %v", locMgmt, err)
	}
	locPlainExt, err := svc.Resolve(ctx, filepath.Join(plainWT, "src"))
	if err != nil || locPlainExt.Registration.ID != reg2.ID || locPlainExt.Area != AreaBranch || locPlainExt.Repo != "." || locPlainExt.Branch != "hotfix" {
		t.Fatalf("Resolve 普通仓库外部工作树不对：%+v, %v", locPlainExt, err)
	}

	// 取消登记。
	if err := svc.Unregister(reg1.ID); err != nil {
		t.Fatalf("Unregister 失败：%v", err)
	}
	if err := svc.Unregister(reg1.ID); err == nil {
		t.Fatal("重复取消登记应报错")
	}

	// 登记目录失效时 List 仍不崩溃，Open 返回可读错误。
	delete(disc.repos, space.PathKey(plainRoot))
	listAfter, err := svc.List()
	if err != nil || len(listAfter) != 1 || listAfter[0].Kind != "" {
		t.Fatalf("缺失目录时 List 不应失败：%+v, %v", listAfter, err)
	}
	if _, err := svc.Open(reg2.ID); err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("缺失目录时 Open 应当返回可读错误：%v", err)
	}
}

func TestListIncludesModTimeAndReorderPersistsOrder(t *testing.T) {
	modTimes := map[string]int64{}
	seq := 0
	disc := &fakeDiscoverer{repos: map[string][]space.DiscoveredRepo{}}
	dir := &memDir{}
	svc := New(Deps{
		Discoverer: disc,
		Directory:  dir,
		NewID: func() (space.ID, error) {
			seq++
			return space.ID(fmt.Sprintf("%016x", seq)), nil
		},
		Canonical: func(p string) (string, error) { return filepath.Clean(p), nil },
		ModTime: func(p string) (int64, error) {
			ts, ok := modTimes[space.PathKey(p)]
			if !ok {
				return 0, errors.New("stat failed")
			}
			return ts, nil
		},
	})

	base := t.TempDir()
	r1, r2, r3 := filepath.Join(base, "alpha"), filepath.Join(base, "beta"), filepath.Join(base, "gamma")
	for _, r := range []string{r1, r2, r3} {
		disc.repos[space.PathKey(r)] = []space.DiscoveredRepo{{ID: ".", Name: filepath.Base(r), Root: r}}
	}
	modTimes[space.PathKey(r1)] = 1700000001000
	modTimes[space.PathKey(r2)] = 1700000002000
	// r3 刻意不给 ModTime，模拟单目录不可读时其余条目不受影响。

	reg1, err := svc.Register(r1)
	if err != nil || reg1.ModifiedAt != 1700000001000 {
		t.Fatalf("Register 应附带 ModifiedAt：%+v, %v", reg1, err)
	}
	reg2, err := svc.Register(r2)
	if err != nil {
		t.Fatal(err)
	}
	reg3, err := svc.Register(r3)
	if err != nil || reg3.ModifiedAt != 0 {
		t.Fatalf("不可读目录应宽容置 0：%+v, %v", reg3, err)
	}

	reordered, err := svc.Reorder([]space.ID{reg3.ID, reg1.ID, reg2.ID})
	if err != nil {
		t.Fatalf("Reorder 失败：%v", err)
	}
	if len(reordered) != 3 || reordered[0].ID != reg3.ID || reordered[1].ID != reg1.ID || reordered[2].ID != reg2.ID {
		t.Fatalf("Reorder 返回顺序不对：%+v", reordered)
	}
	if reordered[1].ModifiedAt != 1700000001000 || reordered[2].ModifiedAt != 1700000002000 {
		t.Fatalf("Reorder 返回结果应附带 ModifiedAt：%+v", reordered)
	}

	// 持久化顺序应已被更新，且非法重排不破坏已落盘顺序。
	if _, err := svc.Reorder([]space.ID{reg1.ID, reg1.ID}); err == nil {
		t.Fatal("重复 ID 重排必须拒绝")
	}
	after, err := svc.List()
	if err != nil || len(after) != 3 || after[0].ID != reg3.ID || after[1].ID != reg1.ID || after[2].ID != reg2.ID {
		t.Fatalf("List 持久化顺序不对：%+v, %v", after, err)
	}
}

func TestSetAndClearSpaceIcon(t *testing.T) {
	svc, disc, _, _ := newTestService(t)
	root := filepath.Join(t.TempDir(), "icon-repo")
	disc.repos[space.PathKey(root)] = []space.DiscoveredRepo{{ID: ".", Name: "icon-repo", Root: root}}

	reg, err := svc.Register(root)
	if err != nil {
		t.Fatal(err)
	}

	raw := `<svg viewBox="0 0 24 24"><rect width="24" height="24" rx="6" fill="#0f766e"/></svg>`
	updated, err := svc.SetIcon(reg.ID, raw)
	if err != nil {
		t.Fatalf("SetIcon 失败：%v", err)
	}
	if !strings.Contains(updated.IconSVG, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("SetIcon 应保存规范化后的 SVG：%q", updated.IconSVG)
	}

	// 幂等重复登记不得抹掉已有自定义图标。
	again, err := svc.Register(root)
	if err != nil || again.IconSVG != updated.IconSVG {
		t.Fatalf("幂等 Register 不得丢失已有 IconSVG：%+v, %v", again, err)
	}

	// 非法 SVG 必须被拒且保留原有图标。
	if _, err := svc.SetIcon(reg.ID, `<svg><script>alert(1)</script></svg>`); err == nil {
		t.Fatal("带 script 的 SVG 应当被拒绝")
	}
	list, err := svc.List()
	if err != nil || len(list) != 1 || list[0].IconSVG != updated.IconSVG {
		t.Fatalf("非法 SetIcon 不得破坏原有图标：%+v, %v", list, err)
	}

	// 清除图标。
	cleared, err := svc.ClearIcon(reg.ID)
	if err != nil || cleared.IconSVG != "" {
		t.Fatalf("ClearIcon 失败：%+v, %v", cleared, err)
	}
	if _, err := svc.ClearIcon(space.ID("0000000000000099")); err == nil {
		t.Fatal("未登记 ID 清除图标应当报错")
	}
}

func TestPlainFolderLifecycleAndGitBoundary(t *testing.T) {
	svc, disc, _, _ := newTestService(t)
	folder := filepath.Join(t.TempDir(), "plain-docs")
	disc.repos[space.PathKey(folder)] = []space.DiscoveredRepo{}

	reg, err := svc.Register(folder)
	if err != nil || reg.Kind != space.KindFolder || reg.RepoCount != 0 {
		t.Fatalf("普通文件夹登记失败：%+v, %v", reg, err)
	}

	st, err := svc.Status(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("普通文件夹 Status 不应依赖 Git 或报错：%v", err)
	}
	if st.Kind != space.KindFolder || len(st.Repos) != 0 || st.RepoRoot != "" || st.MainBranch != "" || len(st.Branches) != 0 || len(st.Problems) != 0 {
		t.Fatalf("普通文件夹 Status 字段不对：%+v", st)
	}

	if _, err := svc.Targets(context.Background(), reg.ID, ""); err == nil || !strings.Contains(err.Error(), "普通文件夹") {
		t.Fatalf("普通文件夹请求 Git Targets 必须明确报错：%v", err)
	}

	loc, err := svc.Resolve(context.Background(), filepath.Join(folder, "sub", "nested"))
	if err != nil || loc.Registration.ID != reg.ID || loc.Registration.Kind != space.KindFolder || loc.Area != AreaOther {
		t.Fatalf("普通文件夹子目录 Resolve 失败：%+v, %v", loc, err)
	}

	// 支持为普通文件夹设置自定义图标。
	withIcon, err := svc.SetIcon(reg.ID, `<svg viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`)
	if err != nil || withIcon.Kind != space.KindFolder || withIcon.IconSVG == "" {
		t.Fatalf("普通文件夹 SetIcon 失败：%+v, %v", withIcon, err)
	}
}
