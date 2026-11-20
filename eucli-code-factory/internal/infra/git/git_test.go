package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newClient(t *testing.T) *Client {
	t.Helper()
	c, err := New(context.Background())
	if err != nil {
		t.Fatalf("本机 git 不满足要求：%v", err)
	}
	return c
}

// raw 直接调用 git，用于搭建测试场景。
func raw(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newSource 建立一个带一次提交的源仓库，主分支名为 trunk。
func newSource(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	raw(t, src, "init", "-q", "-b", "trunk")
	write(t, filepath.Join(src, ".gitignore"), "cache/\n*.log\n")
	write(t, filepath.Join(src, "README.md"), "hello\n")
	raw(t, src, "add", ".")
	raw(t, src, "commit", "-q", "-m", "init")
	return src
}

func TestVersionCheck(t *testing.T) {
	c := newClient(t)
	if c.Version().Less(MinVersion) {
		t.Fatalf("版本 %s 低于 %s", c.Version(), MinVersion)
	}
	if !(Version{2, 42, 0}).Less(MinVersion) || (Version{3, 0, 0}).Less(MinVersion) {
		t.Fatal("版本比较不对")
	}
}

func TestCloneWorktreesAndStatus(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	space := t.TempDir()
	repo := filepath.Join(space, "my-app")

	if err := c.Clone(ctx, src, repo); err != nil {
		t.Fatal(err)
	}
	branch, err := c.CurrentBranch(ctx, repo)
	if err != nil || branch != "trunk" {
		t.Fatalf("克隆后应在默认分支 trunk 上，实际：%q，%v", branch, err)
	}
	if err := c.SetConfig(ctx, repo, "worktree.useRelativePaths", "true"); err != nil {
		t.Fatal(err)
	}

	wt := filepath.Join(space, "worktrees", "012-a", "x")
	if exists, err := c.BranchExists(ctx, repo, "012-a/x"); err != nil || exists {
		t.Fatalf("分支不应存在：%v，%v", exists, err)
	}
	if err := c.AddWorktree(ctx, repo, wt, "012-a/x", "trunk"); err != nil {
		t.Fatal(err)
	}
	if exists, err := c.BranchExists(ctx, repo, "012-a/x"); err != nil || !exists {
		t.Fatalf("分支应已存在：%v，%v", exists, err)
	}
	link, err := os.ReadFile(filepath.Join(wt, ".git"))
	target := strings.TrimPrefix(strings.TrimSpace(string(link)), "gitdir: ")
	if err != nil || filepath.IsAbs(target) || strings.Contains(target, ":") {
		t.Fatalf("工作树应以相对路径连接，实际：%q，%v", link, err)
	}

	list, err := c.WorktreeBranches(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for path, b := range list {
		if strings.EqualFold(path, wt) && b == "012-a/x" {
			found = true
		}
	}
	if len(list) != 2 || !found {
		t.Fatalf("工作树列表不对：%v", list)
	}

	head, err := c.Head(ctx, wt)
	if err != nil || len(head) != 40 {
		t.Fatalf("提交号不对：%q，%v", head, err)
	}

	if changes, err := c.Changes(ctx, wt); err != nil || len(changes) != 0 {
		t.Fatalf("新工作树应当干净：%v，%v", changes, err)
	}
	write(t, filepath.Join(wt, "new.txt"), "x")
	write(t, filepath.Join(wt, "cache", "a.bin"), "x")
	write(t, filepath.Join(wt, "run.log"), "x")
	changes, err := c.Changes(ctx, wt)
	if err != nil || !reflect.DeepEqual(changes, []string{"?? new.txt"}) {
		t.Fatalf("未跟踪文件应算作改动，被忽略的文件不算：%v，%v", changes, err)
	}
	ignored, err := c.IgnoredPaths(ctx, wt)
	if err != nil || !reflect.DeepEqual(ignored, []string{"cache/", "run.log"}) {
		t.Fatalf("忽略路径不对：%v，%v", ignored, err)
	}

	if err := c.RemoveWorktree(ctx, repo, wt); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteBranch(ctx, repo, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.WorktreeBranches(ctx, repo); len(list) != 1 {
		t.Fatalf("删除后只应剩主检出：%v", list)
	}
}

func TestDetachedHead(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	raw(t, src, "checkout", "-q", "--detach")
	if _, err := c.CurrentBranch(ctx, src); err == nil || !strings.Contains(err.Error(), "分离头指针") {
		t.Fatalf("分离头指针应当报错，实际：%v", err)
	}
}

func TestParseStatusSkipsRenameSource(t *testing.T) {
	out := "R  new.txt\x00old.txt\x00?? b.txt\x00!! cache/\x00"
	got := parseStatus(out)
	want := []statusEntry{{"R ", "new.txt"}, {"??", "b.txt"}, {"!!", "cache/"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseStatus = %+v", got)
	}
}

// commitFile 在 dir 当前分支上写入文件并提交，返回新提交号。
func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, filepath.Join(dir, name), content)
	raw(t, dir, "add", "--", name)
	raw(t, dir, "commit", "-q", "-m", "edit "+name)
	return strings.TrimSpace(raw(t, dir, "rev-parse", "HEAD"))
}

func head(t *testing.T, c *Client, dir string) string {
	t.Helper()
	h, err := c.Head(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestResolveCommit(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	want := head(t, c, src)

	for _, ref := range []string{"trunk", want, want[:7]} {
		got, err := c.ResolveCommit(ctx, src, ref)
		if err != nil || got != want {
			t.Fatalf("解析 %q 应得 %s，实际：%q，%v", ref, want, got, err)
		}
	}
	if _, err := c.ResolveCommit(ctx, src, "no-such"); err == nil || !strings.Contains(err.Error(), `"no-such"`) {
		t.Fatalf("不存在的引用应报错并说明引用，实际：%v", err)
	}
}

func TestResetHardAndClean(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	first := head(t, c, src)
	commitFile(t, src, "second.txt", "x")

	write(t, filepath.Join(src, "README.md"), "changed\n")
	write(t, filepath.Join(src, "new.txt"), "x")
	write(t, filepath.Join(src, "sub", "x.txt"), "x")
	write(t, filepath.Join(src, "cache", "a.bin"), "x")
	write(t, filepath.Join(src, "run.log"), "x")

	if err := c.ResetHard(ctx, src, first); err != nil {
		t.Fatal(err)
	}
	if h := head(t, c, src); h != first {
		t.Fatalf("重置后应回到 %s，实际：%s", first, h)
	}
	if err := c.Clean(ctx, src); err != nil {
		t.Fatal(err)
	}
	if changes, err := c.Changes(ctx, src); err != nil || len(changes) != 0 {
		t.Fatalf("重置并清理后应当干净：%v，%v", changes, err)
	}
	for _, gone := range []string{"second.txt", "new.txt", "sub"} {
		if _, err := os.Stat(filepath.Join(src, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s 应已删除：%v", gone, err)
		}
	}
	for _, kept := range []string{filepath.Join("cache", "a.bin"), "run.log"} {
		if _, err := os.Stat(filepath.Join(src, kept)); err != nil {
			t.Fatalf("被忽略的 %s 应保留：%v", kept, err)
		}
	}
}

func TestMergeNoFF(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	before := head(t, c, src)
	raw(t, src, "checkout", "-q", "-b", "feature")
	feature := commitFile(t, src, "a.txt", "a")
	raw(t, src, "checkout", "-q", "trunk")

	merged, err := c.Merge(ctx, src, feature, "eucli-cfd 第 1 轮：合并 feature")
	if err != nil {
		t.Fatal(err)
	}
	if h := head(t, c, src); merged != h {
		t.Fatalf("应返回合并后的 HEAD %s，实际：%s", h, merged)
	}
	got := strings.TrimSpace(raw(t, src, "log", "-1", "--format=%P%n%an <%ae>%n%cn <%ce>%n%s", merged))
	want := before + " " + feature + "\neucli-cfd <eucli-cfd@localhost>\neucli-cfd <eucli-cfd@localhost>\neucli-cfd 第 1 轮：合并 feature"
	if got != want {
		t.Fatalf("合并提交不对：\n%s\n应为：\n%s", got, want)
	}
}

func TestMergeConflict(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	raw(t, src, "checkout", "-q", "-b", "feature")
	feature := commitFile(t, src, "README.md", "feature\n")
	raw(t, src, "checkout", "-q", "trunk")
	before := commitFile(t, src, "README.md", "trunk\n")

	_, err := c.Merge(ctx, src, feature, "合并 feature")
	var conflict *MergeConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("应返回冲突错误，实际：%v", err)
	}
	if conflict.Commit != feature || !reflect.DeepEqual(conflict.Files, []string{"README.md"}) {
		t.Fatalf("冲突错误内容不对：%+v", conflict)
	}
	if changes, err := c.Changes(ctx, src); err != nil || len(changes) != 0 {
		t.Fatalf("中止合并后应当干净：%v，%v", changes, err)
	}
	if h := head(t, c, src); h != before {
		t.Fatalf("中止合并后 HEAD 应回到 %s，实际：%s", before, h)
	}
	if _, err := os.Stat(filepath.Join(src, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Fatalf("不应留下进行中的合并：%v", err)
	}
}

func TestMergeOtherFailure(t *testing.T) {
	c := newClient(t)
	src := newSource(t)
	_, err := c.Merge(context.Background(), src, strings.Repeat("0", 40), "合并")
	var conflict *MergeConflictError
	if err == nil || errors.As(err, &conflict) {
		t.Fatalf("非冲突的失败应照常返回错误，实际：%v", err)
	}
}

func TestFastForward(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	raw(t, src, "checkout", "-q", "-b", "ahead")
	ahead := commitFile(t, src, "a.txt", "a")
	raw(t, src, "checkout", "-q", "trunk")

	if err := c.FastForward(ctx, src, ahead); err != nil {
		t.Fatal(err)
	}
	if h := head(t, c, src); h != ahead {
		t.Fatalf("应快进到 %s，实际：%s", ahead, h)
	}
	if _, err := os.Stat(filepath.Join(src, "a.txt")); err != nil {
		t.Fatalf("快进后工作文件应一起前进：%v", err)
	}

	raw(t, src, "checkout", "-q", "-b", "fork", ahead)
	fork := commitFile(t, src, "b.txt", "b")
	raw(t, src, "checkout", "-q", "trunk")
	before := commitFile(t, src, "c.txt", "c")
	if err := c.FastForward(ctx, src, fork); err == nil || !strings.Contains(err.Error(), "不能快进") {
		t.Fatalf("分叉时应报错，实际：%v", err)
	}
	if h := head(t, c, src); h != before {
		t.Fatalf("快进失败后 HEAD 不应改变：%s，实际：%s", before, h)
	}
}
