package gitsidecar

import (
	"context"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	gitview "eucli-code-factory/internal/gitview/domain"
)

// ProgramEnv 指定已编译的 eucli-cfd-gitview 路径；未设置时跳过与真实子进程的集成测试。
const ProgramEnv = "EUCLI_CFD_GITVIEW"

func realReader(t *testing.T) Reader {
	t.Helper()
	program := os.Getenv(ProgramEnv)
	if program == "" {
		t.Skipf("未设置 %s，跳过与真实 Git 视图子进程的集成测试", ProgramEnv)
	}
	c := New(program, log.New(io.Discard, "", 0))
	t.Cleanup(func() { _ = c.Close() })
	return Reader{Client: c}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=测试", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=测试", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v 失败：%v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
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

// TestReaderAgainstRealRepo 在临时仓库里造出提交、合并、改名、二进制、已暂存与未暂存改动，逐项核对。
func TestReaderAgainstRealRepo(t *testing.T) {
	r := realReader(t)
	ctx := context.Background()
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.txt"), "1\n2\n3\n")
	write(t, filepath.Join(repo, "old.txt"), strings.Repeat("same line\n", 20))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "初始")
	root := git(t, repo, "rev-parse", "HEAD")

	git(t, repo, "checkout", "-q", "-b", "side")
	write(t, filepath.Join(repo, "side.bin"), "a\x00b")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "旁支：加二进制")
	git(t, repo, "checkout", "-q", "main")
	write(t, filepath.Join(repo, "a.txt"), "1\nTWO\n3\n4\n")
	git(t, repo, "mv", "old.txt", "new.txt")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "主线：改 a 并改名\n\n正文第二段")
	change := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "merge", "-q", "--no-ff", "side", "-m", "合并旁支")
	merge := git(t, repo, "rev-parse", "HEAD")

	// 提交图：合并提交在前，带两个父提交，拓扑顺序下根提交最后。
	page, err := r.Log(ctx, repo, []string{merge}, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Commits) != 4 || page.HasMore || page.Commits[0].ID != merge || len(page.Commits[0].Parents) != 2 ||
		page.Commits[3].ID != root || page.Commits[0].Summary != "合并旁支" || page.Commits[0].Author != "测试" {
		t.Fatalf("提交图不对：%+v", page)
	}
	if p, err := r.Log(ctx, repo, []string{merge}, 1, 2); err != nil || len(p.Commits) != 2 || !p.HasMore {
		t.Fatalf("分页不对：%+v %v", p, err)
	}

	// 提交详情：改 a（+2 -1）与改名（未改内容）。
	d, err := r.Commit(ctx, repo, change)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Message, "正文第二段") || len(d.Files) != 2 {
		t.Fatalf("提交详情不对：%+v", d)
	}
	a, renamed := d.Files[0], d.Files[1]
	if a.Path != "a.txt" || a.Kind != gitview.Modified || a.Stats == nil || a.Stats.Added != 2 || a.Stats.Removed != 1 {
		t.Errorf("a.txt 的改动不对：%+v %+v", a, a.Stats)
	}
	if renamed.Path != "new.txt" || renamed.OldPath != "old.txt" || renamed.Kind != gitview.Renamed ||
		renamed.Stats == nil || renamed.Stats.Added != 0 || renamed.Stats.Removed != 0 {
		t.Errorf("改名的改动不对：%+v %+v", renamed, renamed.Stats)
	}
	sideCommit, err := r.Commit(ctx, repo, git(t, repo, "rev-parse", "side"))
	if err != nil || len(sideCommit.Files) != 1 || !sideCommit.Files[0].Binary || sideCommit.Files[0].Stats != nil {
		t.Fatalf("二进制文件应标记为二进制且不计行数：%+v %v", sideCommit, err)
	}

	// 工作区：一个已暂存、一个暂存后又改、一个删除、一个未跟踪。
	write(t, filepath.Join(repo, "a.txt"), "1\nTWO\n3\n4\n5\n")
	git(t, repo, "add", "a.txt")
	write(t, filepath.Join(repo, "a.txt"), "1\nTWO\n3\n4\n5\n6\n")
	if err := os.Remove(filepath.Join(repo, "new.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "dir", "fresh.txt"), "x\ny\n")
	st, err := r.Status(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if st.Head != merge || len(st.Staged) != 1 || len(st.Unstaged) != 3 {
		t.Fatalf("工作区状态不对：%+v", st)
	}
	if s := st.Staged[0]; s.Path != "a.txt" || s.Kind != gitview.Modified || s.Stats.Added != 1 || s.Stats.Removed != 0 {
		t.Errorf("已暂存的改动不对：%+v", s)
	}
	byPath := map[string]gitview.FileChange{}
	for _, c := range st.Unstaged {
		byPath[c.Path] = c
	}
	if c := byPath["a.txt"]; c.Kind != gitview.Modified || c.Stats.Added != 1 {
		t.Errorf("未暂存的修改不对：%+v", c)
	}
	if c := byPath["new.txt"]; c.Kind != gitview.Deleted || c.Stats.Removed != 20 {
		t.Errorf("未暂存的删除不对：%+v", c)
	}
	if c := byPath["dir/fresh.txt"]; c.Kind != gitview.Added || c.Stats.Added != 2 {
		t.Errorf("未跟踪文件不对：%+v", c)
	}

	// 文件两侧内容。
	pair, err := r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideCommit, Commit: change}, Path: "a.txt"})
	if err != nil || pair.Before.Text != "1\n2\n3\n" || pair.After.Text != "1\nTWO\n3\n4\n" {
		t.Fatalf("提交中的文件两侧不对：%+v %v", pair, err)
	}
	pair, err = r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideCommit, Commit: change}, Path: "new.txt", OldPath: "old.txt"})
	if err != nil || pair.Before.Kind != gitview.Text || pair.Before.Text != pair.After.Text {
		t.Fatalf("改名文件两侧应取各自路径：%+v %v", pair, err)
	}
	pair, err = r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideStaged}, Path: "a.txt"})
	if err != nil || pair.Before.Text != "1\nTWO\n3\n4\n" || pair.After.Text != "1\nTWO\n3\n4\n5\n" {
		t.Fatalf("已暂存的文件两侧不对：%+v %v", pair, err)
	}
	pair, err = r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideUnstaged}, Path: "a.txt"})
	if err != nil || pair.Before.Text != "1\nTWO\n3\n4\n5\n" || pair.After.Text != "1\nTWO\n3\n4\n5\n6\n" {
		t.Fatalf("未暂存的文件两侧不对：%+v %v", pair, err)
	}
	pair, err = r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideUnstaged}, Path: "new.txt"})
	if err != nil || pair.Before.Kind != gitview.Text || pair.After.Kind != gitview.Absent {
		t.Fatalf("删除文件的改动后应为不存在：%+v %v", pair, err)
	}
	pair, err = r.File(ctx, repo, gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideCommit, Commit: git(t, repo, "rev-parse", "side")}, Path: "side.bin"})
	if err != nil || pair.Before.Kind != gitview.Absent || pair.After.Kind != gitview.Binary || pair.After.Size != 3 {
		t.Fatalf("二进制文件只应返回大小：%+v %v", pair, err)
	}

	// 错误会带回原因。
	if _, err := r.Commit(ctx, repo, strings.Repeat("0", 40)); err == nil {
		t.Fatal("不存在的提交应报错")
	}
}
