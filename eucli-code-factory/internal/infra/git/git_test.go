package git

import (
	"context"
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
