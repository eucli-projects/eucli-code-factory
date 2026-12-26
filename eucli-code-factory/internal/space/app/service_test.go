package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	space "eucli-code-factory/internal/space/domain"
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
