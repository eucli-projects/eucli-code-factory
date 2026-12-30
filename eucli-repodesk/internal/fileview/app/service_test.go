package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	fileview "eucli-repodesk/internal/fileview/domain"
)

type fakeResolver struct {
	loc      fileview.SpaceLocation
	lastRepo string
	err      error
}

func (f *fakeResolver) ResolveSpace(_ context.Context, _, repoID string) (fileview.SpaceLocation, error) {
	f.lastRepo = repoID
	loc := f.loc
	if repoID != "" {
		loc.RepoID = repoID
	}
	return loc, f.err
}

type fakeDisk struct {
	lastRoot string
	lastPath string
	entries  []fileview.Entry
	preview  fileview.FilePreview
	err      error
}

func (f *fakeDisk) ListDir(_ context.Context, rootDir, relPath string) ([]fileview.Entry, error) {
	f.lastRoot, f.lastPath = rootDir, relPath
	return f.entries, f.err
}

func (f *fakeDisk) ReadFile(_ context.Context, rootDir, relPath string) (fileview.FilePreview, error) {
	f.lastRoot, f.lastPath = rootDir, relPath
	return f.preview, f.err
}

type fakeGit struct {
	lastWorktree string
	lastCommit   string
	lastPath     string
	entries      []fileview.Entry
	preview      fileview.FilePreview
	err          error
}

func (f *fakeGit) ListTree(_ context.Context, worktree, commit, relPath string) ([]fileview.Entry, error) {
	f.lastWorktree, f.lastCommit, f.lastPath = worktree, commit, relPath
	return f.entries, f.err
}

func (f *fakeGit) ReadBlob(_ context.Context, worktree, commit, relPath string) (fileview.FilePreview, error) {
	f.lastWorktree, f.lastCommit, f.lastPath = worktree, commit, relPath
	return f.preview, f.err
}

func sampleLocation() fileview.SpaceLocation {
	return fileview.SpaceLocation{
		Root:     "/dev-space",
		RepoRoot: "/dev-space/app",
		Targets: []fileview.Target{
			{Name: "main", Main: true, CheckedOut: true, Worktree: "/dev-space/app", Head: strings.Repeat("a", 40)},
			{Name: "feat/live", CheckedOut: true, Worktree: "/dev-space/worktrees/feat-live", Head: strings.Repeat("b", 40)},
			{Name: "release/v1", CheckedOut: false, Head: strings.Repeat("c", 40)},
			{Name: "empty-ref", CheckedOut: false, Head: ""},
			{Name: "broken-wt", CheckedOut: true, Worktree: "/dev-space/worktrees/missing", Problem: "工作树不存在"},
		},
	}
}

func TestListTreeRoutesSpaceAndCheckedOutToDiskWithIgnoreFolding(t *testing.T) {
	sz := int64(5)
	disk := &fakeDisk{
		entries: []fileview.Entry{
			{Name: "node_modules", Path: "node_modules", Kind: fileview.EntryDir},
			{Name: "worktrees", Path: "worktrees", Kind: fileview.EntryDir},
			{Name: "README.md", Path: "README.md", Kind: fileview.EntryFile, Size: &sz},
		},
	}
	git := &fakeGit{}
	resolver := &fakeResolver{loc: sampleLocation()}
	svc := New(Deps{Resolver: resolver, Disk: disk, Git: git})

	// 1. Space root 默认折叠 node_modules，保留 worktrees。
	tree, err := svc.ListTree(context.Background(), "sp1", "", fileview.ScopeSpace, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Source != fileview.SourceDisk || disk.lastRoot != "/dev-space" || tree.HiddenIgnoredCount != 1 {
		t.Fatalf("空间根目录结果不对：%+v root=%q", tree, disk.lastRoot)
	}
	if len(tree.Entries) != 2 || tree.Entries[0].Name != "worktrees" || tree.Entries[1].Name != "README.md" {
		t.Fatalf("空间根目录条目不对：%+v", tree.Entries)
	}

	// 2. includeIgnored=true 显示全部并标记 ignored，并透传子仓库 ID。
	shown, err := svc.ListTree(context.Background(), "sp1", "app", fileview.ScopeTarget, "feat/live", "src", true)
	if err != nil {
		t.Fatal(err)
	}
	if shown.Source != fileview.SourceDisk || shown.Repo != "app" || resolver.lastRepo != "app" || disk.lastRoot != "/dev-space/worktrees/feat-live" || disk.lastPath != "src" {
		t.Fatalf("已检出工作树路由不对：%+v root=%q path=%q", shown, disk.lastRoot, disk.lastPath)
	}
	if shown.HiddenIgnoredCount != 0 || len(shown.Entries) != 3 || !shown.Entries[0].Ignored {
		t.Fatalf("includeIgnored=true 结果不对：%+v", shown)
	}
	if git.lastWorktree != "" {
		t.Fatalf("磁盘模式不应调用 Git 读取器：%q", git.lastWorktree)
	}
}

func TestListTreeAndReadFileRouteUncheckedBranchToGitSnapshot(t *testing.T) {
	sz := int64(7)
	disk := &fakeDisk{}
	git := &fakeGit{
		entries: []fileview.Entry{
			{Name: "dist", Path: "dist", Kind: fileview.EntryDir},
			{Name: "go.mod", Path: "go.mod", Kind: fileview.EntryFile, Size: &sz},
		},
		preview: fileview.FilePreview{
			EntryKind: fileview.PreviewFile,
			Size:      &sz,
			Content:   fileview.Content{Kind: fileview.ContentText, Text: "module\n", Size: 7},
		},
	}
	svc := New(Deps{Resolver: &fakeResolver{loc: sampleLocation()}, Disk: disk, Git: git})

	tree, err := svc.ListTree(context.Background(), "sp1", "app", fileview.ScopeTarget, "release/v1", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Source != fileview.SourceGit || tree.Repo != "app" || tree.Commit != strings.Repeat("c", 40) || tree.HiddenIgnoredCount != 1 {
		t.Fatalf("未检出分支目录结果不对：%+v", tree)
	}
	if git.lastWorktree != "/dev-space/app" || git.lastCommit != strings.Repeat("c", 40) {
		t.Fatalf("Git 读取器参数不对：wt=%q commit=%q", git.lastWorktree, git.lastCommit)
	}

	preview, err := svc.ReadFile(context.Background(), "sp1", "app", fileview.ScopeTarget, "release/v1", "go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Source != fileview.SourceGit || preview.Repo != "app" || preview.Target != "release/v1" || preview.Commit != strings.Repeat("c", 40) || preview.Content.Text != "module\n" {
		t.Fatalf("未检出分支文件预览不对：%+v", preview)
	}
	if disk.lastRoot != "" {
		t.Fatalf("未检出分支不应触发磁盘读取：%q", disk.lastRoot)
	}
}

func TestErrorsOnInvalidScopePathEmptyRefBrokenWorktreeAndMissingTarget(t *testing.T) {
	svc := New(Deps{Resolver: &fakeResolver{loc: sampleLocation()}, Disk: &fakeDisk{}, Git: &fakeGit{}})
	ctx := context.Background()

	if _, err := svc.ListTree(ctx, "sp1", "", fileview.ScopeSpace, "main", "", false); err == nil {
		t.Error("scope=space 带 target 应报错")
	}
	if _, err := svc.ListTree(ctx, "sp1", "", fileview.ScopeTarget, "", "", false); err == nil {
		t.Error("scope=target 缺少 target 应报错")
	}
	if _, err := svc.ReadFile(ctx, "sp1", "", fileview.ScopeSpace, "", ""); err == nil {
		t.Error("ReadFile 空路径应报错")
	}
	if _, err := svc.ListTree(ctx, "sp1", "", fileview.ScopeSpace, "", "../escape", false); err == nil {
		t.Error("越界路径应报错")
	}
	if _, err := svc.ListTree(ctx, "sp1", "", fileview.ScopeTarget, "no-such", "", false); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Errorf("不存在的目标应明确报错：%v", err)
	}
	if _, err := svc.ListTree(ctx, "sp1", "", fileview.ScopeTarget, "empty-ref", "", false); err == nil || !strings.Contains(err.Error(), "尚无提交") {
		t.Errorf("无提交的未检出分支应明确报错：%v", err)
	}
	if _, err := svc.ReadFile(ctx, "sp1", "", fileview.ScopeTarget, "broken-wt", "a.txt"); err == nil || !strings.Contains(err.Error(), "工作树不存在") {
		t.Errorf("异常工作树应明确报错：%v", err)
	}

	failSvc := New(Deps{Resolver: &fakeResolver{err: errors.New("未登记")}, Disk: &fakeDisk{}, Git: &fakeGit{}})
	if _, err := failSvc.ListTree(ctx, "bad", "", fileview.ScopeSpace, "", "", false); err == nil {
		t.Error("Resolver 错误应向上透传")
	}
}
