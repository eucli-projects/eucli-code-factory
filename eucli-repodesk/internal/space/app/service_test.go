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

type fakeLayout struct {
	layouts map[string]struct {
		kind     space.Kind
		repoRoot string
	}
}

func (f *fakeLayout) InspectLayout(root string) (space.Kind, string, error) {
	entry, ok := f.layouts[space.PathKey(root)]
	if !ok {
		return "", "", fmt.Errorf("未找到布局 %s", root)
	}
	return entry.kind, entry.repoRoot, nil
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

func newTestService(t *testing.T) (*Service, *fakeLayout, *fakeGit, *memDir) {
	t.Helper()
	seq := 0
	layout := &fakeLayout{layouts: map[string]struct {
		kind     space.Kind
		repoRoot string
	}{}}
	git := &fakeGit{
		worktrees: map[string][]space.WorktreeInfo{},
		locals:    map[string]map[string]string{},
	}
	dir := &memDir{}
	svc := New(Deps{
		Inspector: layout,
		Git:       git,
		Directory: dir,
		NewID: func() (space.ID, error) {
			seq++
			return space.ID(fmt.Sprintf("%016x", seq)), nil
		},
		Canonical: func(p string) (string, error) { return filepath.Clean(p), nil },
	})
	return svc, layout, git, dir
}

func TestRegisterIdempotentStatusResolveAndUnregister(t *testing.T) {
	ctx := context.Background()
	svc, layout, git, _ := newTestService(t)

	wsRoot := filepath.Join(t.TempDir(), "demo-dev-space")
	wsRepo := filepath.Join(wsRoot, "demo")
	wsWT := filepath.Join(wsRoot, "worktrees", "feat-a")
	layout.layouts[space.PathKey(wsRoot)] = struct {
		kind     space.Kind
		repoRoot string
	}{kind: space.KindDevSpace, repoRoot: wsRepo}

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

	// 普通仓库（含一个外部工作树）。
	plainRoot := filepath.Join(t.TempDir(), "plain-repo")
	plainWT := filepath.Join(t.TempDir(), "plain-repo-wt")
	layout.layouts[space.PathKey(plainRoot)] = struct {
		kind     space.Kind
		repoRoot string
	}{kind: space.KindRepo, repoRoot: plainRoot}
	git.worktrees[space.PathKey(plainRoot)] = []space.WorktreeInfo{
		{Path: plainRoot, Main: true, Branch: "master", Head: sha1, Exists: true},
		{Path: plainWT, Main: false, Branch: "hotfix", Head: sha2, Exists: true},
	}
	git.locals[space.PathKey(plainRoot)] = map[string]string{"master": sha1, "hotfix": sha2}

	// 相对路径必须被拒绝。
	if _, err := svc.Register("relative/path"); err == nil {
		t.Fatal("相对路径应当被拒绝")
	}

	// 登记 dev-space，再次登记同一路径应幂等返回相同 ID。
	reg1, err := svc.Register(wsRoot)
	if err != nil || reg1.Kind != space.KindDevSpace {
		t.Fatalf("登记 dev-space 失败：%+v, %v", reg1, err)
	}
	reg1Again, err := svc.Register(wsRoot)
	if err != nil || reg1Again.ID != reg1.ID {
		t.Fatalf("重复登记应返回同一 ID：first=%+v again=%+v err=%v", reg1, reg1Again, err)
	}

	// 登记普通本地 Git 仓库。
	reg2, err := svc.Register(plainRoot)
	if err != nil || reg2.Kind != space.KindRepo {
		t.Fatalf("登记普通仓库失败：%+v, %v", reg2, err)
	}

	list, err := svc.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("List 数量不对：%+v, %v", list, err)
	}

	// Status 应包含主工作树、关联工作树与未检出的本地分支。
	st, err := svc.Status(ctx, reg1.ID)
	if err != nil {
		t.Fatalf("Status 失败：%v", err)
	}
	if st.Kind != space.KindDevSpace || st.MainBranch != "main" || st.MainCommit != sha1 || len(st.Branches) != 3 {
		t.Fatalf("Status 不对：%+v", st)
	}

	// Resolve 覆盖 dev-space 内部与普通仓库外部工作树。
	locWT, err := svc.Resolve(ctx, filepath.Join(wsWT, "sub"))
	if err != nil || locWT.Registration.ID != reg1.ID || locWT.Area != AreaBranch || locWT.Branch != "feat/a" {
		t.Fatalf("Resolve dev-space 工作树不对：%+v, %v", locWT, err)
	}
	locPlainExt, err := svc.Resolve(ctx, filepath.Join(plainWT, "src"))
	if err != nil || locPlainExt.Registration.ID != reg2.ID || locPlainExt.Area != AreaBranch || locPlainExt.Branch != "hotfix" {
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
	delete(layout.layouts, space.PathKey(plainRoot))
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
	layout := &fakeLayout{layouts: map[string]struct {
		kind     space.Kind
		repoRoot string
	}{}}
	dir := &memDir{}
	svc := New(Deps{
		Inspector: layout,
		Directory: dir,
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
		layout.layouts[space.PathKey(r)] = struct {
			kind     space.Kind
			repoRoot string
		}{kind: space.KindRepo, repoRoot: r}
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
	svc, layout, _, _ := newTestService(t)
	root := filepath.Join(t.TempDir(), "icon-repo")
	layout.layouts[space.PathKey(root)] = struct {
		kind     space.Kind
		repoRoot string
	}{kind: space.KindRepo, repoRoot: root}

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
	svc, layout, _, _ := newTestService(t)
	folder := filepath.Join(t.TempDir(), "plain-docs")
	layout.layouts[space.PathKey(folder)] = struct {
		kind     space.Kind
		repoRoot string
	}{kind: space.KindFolder, repoRoot: ""}

	reg, err := svc.Register(folder)
	if err != nil || reg.Kind != space.KindFolder {
		t.Fatalf("普通文件夹登记失败：%+v, %v", reg, err)
	}

	st, err := svc.Status(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("普通文件夹 Status 不应依赖 Git 或报错：%v", err)
	}
	if st.Kind != space.KindFolder || st.RepoRoot != "" || st.MainBranch != "" || len(st.Branches) != 0 || len(st.Problems) != 0 {
		t.Fatalf("普通文件夹 Status 字段不对：%+v", st)
	}

	if _, err := svc.Targets(context.Background(), reg.ID); err == nil || !strings.Contains(err.Error(), "普通文件夹") {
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
