package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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

// noExecClient 指向不存在的可执行路径：调用 Head / WorktreeBranches 若尝试拉起 git 进程会立刻失败。
func noExecClient(t *testing.T) *Client {
	t.Helper()
	return &Client{path: filepath.Join(t.TempDir(), "must-not-exec-git")}
}

// raw 直接调用 git，用于搭建测试场景与作为真值对拍基线。
func raw(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// rawWorktreeBranches 调用真实 git worktree list --porcelain -z 解析工作树与分支映射，作为对拍真值。
func rawWorktreeBranches(t *testing.T, repo string) map[string]string {
	t.Helper()
	out := raw(t, repo, "worktree", "list", "--porcelain", "-z")
	result := map[string]string{}
	current := ""
	for _, field := range strings.Split(out, "\x00") {
		switch {
		case strings.HasPrefix(field, "worktree "):
			current = filepath.Clean(filepath.FromSlash(strings.TrimPrefix(field, "worktree ")))
			result[current] = ""
		case strings.HasPrefix(field, "branch ") && current != "":
			result[current] = strings.TrimPrefix(strings.TrimPrefix(field, "branch "), "refs/heads/")
		}
	}
	return result
}

// normalizeTestPath 解析符号链接与 Windows 8.3 短路径（如 RUNNER~1 -> runneradmin），
// 确保纯文件解析结果与真 git 输出在路径形态上可比。
func normalizeTestPath(p string) string {
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	return cleaned
}

// assertWorktreeBranchesMatch 校验纯文件解析结果与真 git 输出完全一致（路径按不区分大小写与真实路径形态匹配，兼容 Windows 盘符大小写与 8.3 短路径）。
func assertWorktreeBranchesMatch(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("工作树数量不一致：\ngot  = %v\nwant = %v", got, want)
	}
	for wantPath, wantBranch := range want {
		matched := false
		normWant := normalizeTestPath(wantPath)
		for gotPath, gotBranch := range got {
			if strings.EqualFold(normalizeTestPath(gotPath), normWant) {
				if gotBranch != wantBranch {
					t.Fatalf("工作树 %s 分支不一致：got=%q，want=%q", wantPath, gotBranch, wantBranch)
				}
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("缺少工作树 %s（分支 %q）：\ngot  = %v\nwant = %v", wantPath, wantBranch, got, want)
		}
	}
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

// commitFile 在 dir 当前分支上写入文件并提交，返回新提交号。
func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, filepath.Join(dir, name), content)
	raw(t, dir, "add", "--", name)
	raw(t, dir, "commit", "-q", "-m", "edit "+name)
	return strings.TrimSpace(raw(t, dir, "rev-parse", "HEAD"))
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
	assertWorktreeBranchesMatch(t, list, rawWorktreeBranches(t, repo))

	head, err := c.Head(ctx, wt)
	if err != nil || len(head) != 40 {
		t.Fatalf("提交号不对：%q，%v", head, err)
	}
	if want := strings.TrimSpace(raw(t, wt, "rev-parse", "HEAD")); head != want {
		t.Fatalf("Head = %s，真 git = %s", head, want)
	}

	write(t, filepath.Join(wt, "new.txt"), "未提交的改动随工作树一起丢弃")
	// 依赖目录（如 node_modules）里常有超过 260 字符的路径：删除工作树不能因此中途失败。
	deep := wt
	for i := 0; i < 12; i++ {
		deep = filepath.Join(deep, strings.Repeat("d", 24))
	}
	write(t, filepath.Join(deep, "file.txt"), "x")
	if err := c.RemoveWorktree(ctx, repo, wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("工作树目录应已删除：%v", err)
	}
	if err := c.DeleteBranch(ctx, repo, "012-a/x"); err != nil {
		t.Fatal(err)
	}
	list, err = c.WorktreeBranches(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	assertWorktreeBranchesMatch(t, list, rawWorktreeBranches(t, repo))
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

func TestResolveCommitAndShowFile(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	src := newSource(t)
	first := strings.TrimSpace(raw(t, src, "rev-parse", "HEAD"))
	second := commitFile(t, src, ".dev-tools/adapter.toml", "contract = 4\n")

	got, err := c.ResolveCommit(ctx, src, "trunk")
	if err != nil || got != second {
		t.Fatalf("ResolveCommit(trunk) = %q，%v；应为 %s", got, err, second)
	}
	if _, err := c.ResolveCommit(ctx, src, "no-such-branch"); err == nil {
		t.Fatal("不存在的引用应当报错")
	}

	data, ok, err := c.ShowFile(ctx, src, second, ".dev-tools/adapter.toml")
	if err != nil || !ok || string(data) != "contract = 4\n" {
		t.Fatalf("应读到提交中的文件：%q %v %v", data, ok, err)
	}
	if _, ok, err := c.ShowFile(ctx, src, first, ".dev-tools/adapter.toml"); err != nil || ok {
		t.Fatalf("早先的提交中没有这个文件，应返回 false：%v %v", ok, err)
	}
	if _, _, err := c.ShowFile(ctx, src, second, ".dev-tools"); err == nil {
		t.Fatal("目录不是普通文件，应当报错")
	}
	// 工作区里未提交的改动不影响按提交读取。
	write(t, filepath.Join(src, ".dev-tools", "adapter.toml"), "changed\n")
	if data, _, _ := c.ShowFile(ctx, src, second, ".dev-tools/adapter.toml"); string(data) != "contract = 4\n" {
		t.Fatalf("应读提交中的内容而不是工作区：%q", data)
	}
}

// TestHeadAndWorktreeBranchesMatchRealGit 使用禁用 git 进程的客户端，全面与真 git 对拍：
// 主仓库、相对/绝对路径工作树、多级分支名、分离 HEAD、packed-refs、松散覆盖打包、删除与 prune、从工作树查询。
func TestHeadAndWorktreeBranchesMatchRealGit(t *testing.T) {
	ctx := context.Background()
	real := newClient(t)
	pure := noExecClient(t)

	src := newSource(t)
	space := t.TempDir()
	repo := filepath.Join(space, "app")
	if err := real.Clone(ctx, src, repo); err != nil {
		t.Fatal(err)
	}
	// 添加一个带附注的标签，确保 packed-refs 包含 # 注释与 ^ 剥离行。
	raw(t, repo, "tag", "-a", "v1.0", "-m", "release 1.0")

	// 1. 相对路径工作树 + 多级分支名。
	if err := real.SetConfig(ctx, repo, "worktree.useRelativePaths", "true"); err != nil {
		t.Fatal(err)
	}
	wtRel := filepath.Join(space, "worktrees", "001-task", "rel")
	if err := real.AddWorktree(ctx, repo, wtRel, "001-task/rel", "trunk"); err != nil {
		t.Fatal(err)
	}
	relCommit := commitFile(t, wtRel, "rel.txt", "1")

	// 2. 绝对路径工作树 + 分离头指针。
	if err := real.SetConfig(ctx, repo, "worktree.useRelativePaths", "false"); err != nil {
		t.Fatal(err)
	}
	wtAbs := filepath.Join(space, "worktrees", "002-task", "abs")
	if err := real.AddWorktree(ctx, repo, wtAbs, "002-task/abs/deep", "trunk"); err != nil {
		t.Fatal(err)
	}
	absCommit := commitFile(t, wtAbs, "abs.txt", "2")

	checkAll := func(stage string) {
		t.Helper()
		for _, dir := range []string{repo, wtRel, wtAbs} {
			got, err := pure.Head(ctx, dir)
			if err != nil {
				t.Fatalf("[%s] pure.Head(%s) 失败：%v", stage, dir, err)
			}
			want := strings.TrimSpace(raw(t, dir, "rev-parse", "HEAD"))
			if got != want {
				t.Fatalf("[%s] Head(%s) 不一致：got=%s，want=%s", stage, dir, got, want)
			}
		}
		for _, queryDir := range []string{repo, wtRel, wtAbs} {
			got, err := pure.WorktreeBranches(ctx, queryDir)
			if err != nil {
				t.Fatalf("[%s] pure.WorktreeBranches(%s) 失败：%v", stage, queryDir, err)
			}
			assertWorktreeBranchesMatch(t, got, rawWorktreeBranches(t, repo))
		}
	}

	checkAll("松散引用与混合相对/绝对路径工作树")
	if h, _ := pure.Head(ctx, wtRel); h != relCommit {
		t.Fatalf("wtRel HEAD = %s，应为 %s", h, relCommit)
	}
	if h, _ := pure.Head(ctx, wtAbs); h != absCommit {
		t.Fatalf("wtAbs HEAD = %s，应为 %s", h, absCommit)
	}

	// 3. pack-refs 打包全部引用（删除松散 ref 文件，仅保留 packed-refs）。
	raw(t, repo, "pack-refs", "--all")
	if _, err := os.Stat(filepath.Join(repo, ".git", "refs", "heads", "trunk")); !os.IsNotExist(err) {
		t.Fatalf("pack-refs 后松散 ref 应已移除：%v", err)
	}
	checkAll("pack-refs 打包后")

	// 4. 打包后再次提交：新的松散 ref 必须优先于 packed-refs 中的旧值。
	newMain := commitFile(t, repo, "main-after-pack.txt", "3")
	newRel := commitFile(t, wtRel, "rel-after-pack.txt", "4")
	checkAll("打包后新增松散提交")
	if h, _ := pure.Head(ctx, repo); h != newMain {
		t.Fatalf("repo HEAD = %s，应为 %s", h, newMain)
	}
	if h, _ := pure.Head(ctx, wtRel); h != newRel {
		t.Fatalf("wtRel HEAD = %s，应为 %s", h, newRel)
	}

	// 5. 分离头指针（主仓库与工作树分别测试）。
	raw(t, wtAbs, "checkout", "-q", "--detach")
	checkAll("工作树分离头指针")
	raw(t, repo, "checkout", "-q", "--detach")
	checkAll("主仓库与工作树同时分离头指针")

	// 6. 恢复主仓库分支，手动删除工作树目录再 prune，验证状态同步。
	raw(t, repo, "checkout", "-q", "trunk")
	if err := os.RemoveAll(wtAbs); err != nil {
		t.Fatal(err)
	}
	// prune 前：真 git 仍列出该 prunable 条目，纯文件解析结果应与真 git 一致。
	gotBeforePrune, err := pure.WorktreeBranches(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	assertWorktreeBranchesMatch(t, gotBeforePrune, rawWorktreeBranches(t, repo))

	if err := real.PruneWorktrees(ctx, repo); err != nil {
		t.Fatal(err)
	}
	gotAfterPrune, err := pure.WorktreeBranches(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	assertWorktreeBranchesMatch(t, gotAfterPrune, rawWorktreeBranches(t, repo))
}

func TestHeadSymbolicRefChain(t *testing.T) {
	ctx := context.Background()
	pure := noExecClient(t)
	src := newSource(t)

	// HEAD -> refs/heads/alias -> refs/heads/trunk
	raw(t, src, "symbolic-ref", "refs/heads/alias", "refs/heads/trunk")
	raw(t, src, "symbolic-ref", "HEAD", "refs/heads/alias")

	got, err := pure.Head(ctx, src)
	if err != nil {
		t.Fatalf("符号引用链解析失败：%v", err)
	}
	want := strings.TrimSpace(raw(t, src, "rev-parse", "HEAD"))
	if got != want {
		t.Fatalf("符号引用链 Head = %s，真 git = %s", got, want)
	}
}

func TestHeadAndWorktreeBranchesSHA256(t *testing.T) {
	ctx := context.Background()
	pure := noExecClient(t)
	dir := filepath.Join(t.TempDir(), "sha256-repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw(t, dir, "init", "-q", "--object-format=sha256", "-b", "main")
	commit := commitFile(t, dir, "a.txt", "hello")
	if len(commit) != 64 {
		t.Fatalf("期望 64 位 SHA-256 提交号，实际：%q", commit)
	}

	got, err := pure.Head(ctx, dir)
	if err != nil || got != commit {
		t.Fatalf("SHA-256 Head = %q, %v，应为 %s", got, err, commit)
	}
	list, err := pure.WorktreeBranches(ctx, dir)
	if err != nil {
		t.Fatalf("SHA-256 WorktreeBranches 失败：%v", err)
	}
	assertWorktreeBranchesMatch(t, list, rawWorktreeBranches(t, dir))
}

func TestPureReadFailFast(t *testing.T) {
	ctx := context.Background()
	pure := noExecClient(t)

	t.Run("非 Git 目录", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := pure.Head(ctx, dir); err == nil {
			t.Fatal("非 Git 目录 Head 应当报错")
		}
		if _, err := pure.WorktreeBranches(ctx, dir); err == nil {
			t.Fatal("非 Git 目录 WorktreeBranches 应当报错")
		}
	})

	t.Run("无提交空仓库（unborn branch）", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "empty")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, dir, "init", "-q", "-b", "main")
		if _, err := pure.Head(ctx, dir); err == nil {
			t.Fatal("尚未有任何提交时 Head 应当报错")
		}
		list, err := pure.WorktreeBranches(ctx, dir)
		if err != nil {
			t.Fatalf("空仓库 WorktreeBranches 不应失败：%v", err)
		}
		assertWorktreeBranchesMatch(t, list, rawWorktreeBranches(t, dir))
	})

	t.Run("不支持的 reftable 格式快速失败", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "reftable-repo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, dir, "init", "-q", "--ref-format=reftable", "-b", "main")
		commitFile(t, dir, "a.txt", "1")
		if _, err := pure.Head(ctx, dir); err == nil || !strings.Contains(err.Error(), "reftable") {
			t.Fatalf("reftable 仓库 Head 应明确报错，实际：%v", err)
		}
		if _, err := pure.WorktreeBranches(ctx, dir); err == nil || !strings.Contains(err.Error(), "reftable") {
			t.Fatalf("reftable 仓库 WorktreeBranches 应明确报错，实际：%v", err)
		}
	})

	t.Run("损坏的 .git 文件", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, ".git"), "not-a-gitdir-pointer\n")
		if _, err := pure.Head(ctx, dir); err == nil {
			t.Fatal("损坏的 .git 文件应当报错")
		}
	})

	t.Run("损坏的 HEAD 内容与循环符号引用", func(t *testing.T) {
		src := newSource(t)
		write(t, filepath.Join(src, ".git", "HEAD"), "garbage-not-a-hash\n")
		if _, err := pure.Head(ctx, src); err == nil {
			t.Fatal("非法 HEAD 内容应当报错")
		}
		if _, err := pure.WorktreeBranches(ctx, src); err == nil {
			t.Fatal("非法 HEAD 内容时 WorktreeBranches 应当报错")
		}

		// 构造循环符号引用：HEAD -> refs/heads/loopA -> refs/heads/loopB -> refs/heads/loopA
		write(t, filepath.Join(src, ".git", "HEAD"), "ref: refs/heads/loopA\n")
		write(t, filepath.Join(src, ".git", "refs", "heads", "loopA"), "ref: refs/heads/loopB\n")
		write(t, filepath.Join(src, ".git", "refs", "heads", "loopB"), "ref: refs/heads/loopA\n")
		if _, err := pure.Head(ctx, src); err == nil || !strings.Contains(err.Error(), "循环") {
			t.Fatalf("循环符号引用应当报错，实际：%v", err)
		}
	})

	t.Run("损坏的工作树 gitdir 指针", func(t *testing.T) {
		src := newSource(t)
		write(t, filepath.Join(src, ".git", "worktrees", "broken", "gitdir"), "/some/path/not-ending-in-dotgit\n")
		write(t, filepath.Join(src, ".git", "worktrees", "broken", "HEAD"), "ref: refs/heads/x\n")
		if _, err := pure.WorktreeBranches(ctx, src); err == nil {
			t.Fatal("损坏的 worktree gitdir 应当报错")
		}
	})

	t.Run("已取消的 context 立即返回", func(t *testing.T) {
		src := newSource(t)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := pure.Head(cancelled, src); err == nil {
			t.Fatal("取消的 context 应当立即报错")
		}
		if _, err := pure.WorktreeBranches(cancelled, src); err == nil {
			t.Fatal("取消的 context 应当立即报错")
		}
	})
}
