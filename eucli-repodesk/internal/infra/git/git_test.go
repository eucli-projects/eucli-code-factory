package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	space "eucli-repodesk/internal/space/domain"
)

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

func normalizeTestPath(p string) string {
	return canonicalOrClean(p)
}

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

func newSource(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	raw(t, src, "init", "-q", "-b", "trunk")
	write(t, filepath.Join(src, "README.md"), "hello\n")
	raw(t, src, "add", ".")
	raw(t, src, "commit", "-q", "-m", "init")
	return src
}

func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, filepath.Join(dir, name), content)
	raw(t, dir, "add", "--", name)
	raw(t, dir, "commit", "-q", "-m", "edit "+name)
	return strings.TrimSpace(raw(t, dir, "rev-parse", "HEAD"))
}

func TestHeadWorktreesAndLocalBranchesMatchRealGit(t *testing.T) {
	ctx := context.Background()
	pure := NewReader()

	src := newSource(t)
	spaceDir := t.TempDir()
	repo := filepath.Join(spaceDir, "app")
	raw(t, spaceDir, "clone", "-q", src, repo)
	raw(t, repo, "tag", "-a", "v1.0", "-m", "release 1.0")

	// 相对路径工作树 + 多级分支名。
	raw(t, repo, "config", "worktree.useRelativePaths", "true")
	wtRel := filepath.Join(spaceDir, "worktrees", "001-task", "rel")
	raw(t, repo, "worktree", "add", "-q", "-b", "001-task/rel", wtRel, "trunk")
	relCommit := commitFile(t, wtRel, "rel.txt", "1")

	// 绝对路径工作树 + 分离头指针。
	raw(t, repo, "config", "worktree.useRelativePaths", "false")
	wtAbs := filepath.Join(spaceDir, "worktrees", "002-task", "abs")
	raw(t, repo, "worktree", "add", "-q", "-b", "feat/deep/branch", wtAbs, "trunk")
	absCommit := commitFile(t, wtAbs, "abs.txt", "2")

	// 未检出的本地分支（含多级目录）。
	raw(t, repo, "branch", "release/v1", "trunk")

	checkAll := func(stage string) {
		t.Helper()
		for _, dir := range []string{repo, wtRel, wtAbs} {
			got, err := pure.Head(ctx, dir)
			if err != nil {
				t.Fatalf("[%s] Head(%s) 失败：%v", stage, dir, err)
			}
			want := strings.TrimSpace(raw(t, dir, "rev-parse", "HEAD"))
			if got != want {
				t.Fatalf("[%s] Head(%s) 不一致：got=%s want=%s", stage, dir, got, want)
			}
		}
		got, err := pure.WorktreeBranches(ctx, repo)
		if err != nil {
			t.Fatalf("[%s] WorktreeBranches 失败：%v", stage, err)
		}
		assertWorktreeBranchesMatch(t, got, rawWorktreeBranches(t, repo))

		locals, err := pure.LocalBranches(ctx, repo)
		if err != nil {
			t.Fatalf("[%s] LocalBranches 失败：%v", stage, err)
		}
		wantRefOut := strings.TrimSpace(raw(t, repo, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads"))
		wantLocals := map[string]string{}
		for _, line := range strings.Split(wantRefOut, "\n") {
			if line == "" {
				continue
			}
			name, oid, _ := strings.Cut(line, " ")
			wantLocals[name] = oid
		}
		if len(locals) != len(wantLocals) {
			t.Fatalf("[%s] LocalBranches 数量不一致：got=%v want=%v", stage, locals, wantLocals)
		}
		for k, v := range wantLocals {
			if locals[k] != v {
				t.Fatalf("[%s] LocalBranches[%s]=%s want=%s", stage, k, locals[k], v)
			}
		}
	}

	checkAll("松散引用与混合工作树")
	if h, _ := pure.Head(ctx, wtRel); h != relCommit {
		t.Fatalf("wtRel HEAD = %s, want %s", h, relCommit)
	}
	if h, _ := pure.Head(ctx, wtAbs); h != absCommit {
		t.Fatalf("wtAbs HEAD = %s, want %s", h, absCommit)
	}

	// pack-refs 后验证 packed-refs 解析。
	raw(t, repo, "pack-refs", "--all")
	checkAll("pack-refs 打包后")

	// 打包后再提交：新松散引用必须覆盖 packed-refs 旧值。
	commitFile(t, repo, "main-after-pack.txt", "3")
	commitFile(t, wtRel, "rel-after-pack.txt", "4")
	checkAll("打包后新增松散提交")

	// 分离头指针与工作树缺失。
	raw(t, wtAbs, "checkout", "-q", "--detach")
	checkAll("工作树分离头指针")

	infos, gitDir, err := pure.InspectWorktrees(ctx, repo)
	if err != nil {
		t.Fatalf("InspectWorktrees 失败：%v", err)
	}
	if filepath.Base(gitDir) != ".git" || len(infos) != 3 {
		t.Fatalf("InspectWorktrees 结果不对：gitDir=%s len=%d", gitDir, len(infos))
	}

	if err := os.RemoveAll(wtAbs); err != nil {
		t.Fatal(err)
	}
	infosAfter, _, err := pure.InspectWorktrees(ctx, repo)
	if err != nil {
		t.Fatalf("工作树目录被删后 InspectWorktrees 不应崩溃：%v", err)
	}
	foundMissing := false
	for _, info := range infosAfter {
		if strings.EqualFold(normalizeTestPath(info.Path), normalizeTestPath(wtAbs)) {
			if info.Exists {
				t.Fatalf("已删除的工作树不应标记为 Exists=true：%+v", info)
			}
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("InspectWorktrees 应仍报告已删除目录的登记工作树：%+v", infosAfter)
	}
}

func TestDiscoverReposGenericMultiRepoAndWorktreeDedup(t *testing.T) {
	pure := NewReader()

	t.Run("普通本地 Git 仓库直接识别为单仓库", func(t *testing.T) {
		repo := newSource(t)
		repos, err := pure.DiscoverRepos(repo)
		if err != nil {
			t.Fatalf("普通仓库识别失败：%v", err)
		}
		if len(repos) != 1 || repos[0].ID != "." || !strings.EqualFold(normalizeTestPath(repos[0].Root), normalizeTestPath(repo)) {
			t.Fatalf("got=%+v want single root repo %q", repos, repo)
		}
	})

	t.Run("多仓库目录自动扫描全部独立子仓库并按深度与字母排序且跳过构建与隐藏目录", func(t *testing.T) {
		ws := filepath.Join(t.TempDir(), "my-projects")
		app := filepath.Join(ws, "app")
		mgmt := filepath.Join(ws, "management")
		nested := filepath.Join(ws, "group", "sub-repo")
		ignored := filepath.Join(ws, "node_modules", "dep-repo")
		hidden := filepath.Join(ws, ".hidden", "secret-repo")
		wt := filepath.Join(ws, "worktrees", "feat-x")
		for _, d := range []string{app, mgmt, nested, ignored, hidden} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
			raw(t, d, "init", "-q", "-b", "main")
			commitFile(t, d, "README.md", "hi\n")
		}
		raw(t, app, "worktree", "add", "-q", "-b", "feat/x", wt, "main")

		repos, err := pure.DiscoverRepos(ws)
		if err != nil {
			t.Fatalf("多仓库目录扫描失败：%v", err)
		}
		if len(repos) != 3 {
			t.Fatalf("应发现 3 个独立仓库（关联工作树自动归并，node_modules 与隐藏目录被跳过），实际：%+v", repos)
		}
		if repos[0].ID != "app" || repos[1].ID != "management" || repos[2].ID != "group/sub-repo" {
			t.Fatalf("子仓库顺序或 ID 不对：%+v", repos)
		}
		if !strings.EqualFold(normalizeTestPath(repos[0].Root), normalizeTestPath(app)) {
			t.Fatalf("主仓库路径不对：%+v", repos[0])
		}
	})

	t.Run("含单仓库及其关联工作树的父目录自动去重归并为单仓库", func(t *testing.T) {
		ws := filepath.Join(t.TempDir(), "custom-ws")
		repo := filepath.Join(ws, "app")
		wt := filepath.Join(ws, "any-wt-dir", "feat-a")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, repo, "init", "-q", "-b", "main")
		commitFile(t, repo, "a.txt", "1\n")
		raw(t, repo, "worktree", "add", "-q", "-b", "feat/a", wt, "main")

		repos, err := pure.DiscoverRepos(ws)
		if err != nil {
			t.Fatalf("单仓库+工作树父目录识别失败：%v", err)
		}
		if len(repos) != 1 || repos[0].ID != "app" || !strings.EqualFold(normalizeTestPath(repos[0].Root), normalizeTestPath(repo)) {
			t.Fatalf("关联工作树应与主仓库去重合并为 1 个仓库，实际：%+v", repos)
		}

		// 直接传关联工作树目录应拒绝并给出主仓库指引。
		if _, err := pure.DiscoverRepos(wt); err == nil || !strings.Contains(err.Error(), "工作树") {
			t.Fatalf("直接登记工作树目录应当报错并提示，实际：%v", err)
		}
	})

	t.Run("普通非 Git 文件夹（含空目录）返回 0 个仓库且后续初始化 Git 自动升级", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plain-notes")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		repos, err := pure.DiscoverRepos(dir)
		if err != nil || len(repos) != 0 {
			t.Fatalf("普通非 Git 目录应返回 0 个仓库，实际：(%+v, %v)", repos, err)
		}
		raw(t, dir, "init", "-q", "-b", "main")
		commitFile(t, dir, "note.md", "# hi\n")
		reposAfter, err := pure.DiscoverRepos(dir)
		if err != nil || len(reposAfter) != 1 || reposAfter[0].ID != "." || !strings.EqualFold(normalizeTestPath(reposAfter[0].Root), normalizeTestPath(dir)) {
			t.Fatalf("初始化 Git 后应自动发现根目录仓库，实际：(%+v, %v)", reposAfter, err)
		}
	})

	t.Run("不存在的路径或普通文件拒绝", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		if _, err := pure.DiscoverRepos(missing); err == nil {
			t.Fatal("不存在的路径应当拒绝")
		}
		file := filepath.Join(t.TempDir(), "plain.txt")
		write(t, file, "hello")
		if _, err := pure.DiscoverRepos(file); err == nil {
			t.Fatal("普通文件应当拒绝")
		}
	})
}

func TestHeadSymbolicRefAndSHA256AndFailFast(t *testing.T) {
	ctx := context.Background()
	pure := NewReader()

	t.Run("符号引用链", func(t *testing.T) {
		src := newSource(t)
		raw(t, src, "symbolic-ref", "refs/heads/alias", "refs/heads/trunk")
		raw(t, src, "symbolic-ref", "HEAD", "refs/heads/alias")
		got, err := pure.Head(ctx, src)
		want := strings.TrimSpace(raw(t, src, "rev-parse", "HEAD"))
		if err != nil || got != want {
			t.Fatalf("got=%q want=%q err=%v", got, want, err)
		}
	})

	t.Run("SHA-256 仓库", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "sha256-repo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, dir, "init", "-q", "--object-format=sha256", "-b", "main")
		commit := commitFile(t, dir, "a.txt", "hello")
		got, err := pure.Head(ctx, dir)
		if err != nil || got != commit {
			t.Fatalf("SHA-256 Head = %q, %v, want %s", got, err, commit)
		}
	})

	t.Run("空仓库 unborn branch 视为正常无异常态且不崩溃", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "empty")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, dir, "init", "-q", "-b", "main")
		repos, err := pure.DiscoverRepos(dir)
		if err != nil || len(repos) != 1 || !strings.EqualFold(normalizeTestPath(repos[0].Root), normalizeTestPath(dir)) {
			t.Fatalf("空仓库应能识别：repos=%+v err=%v", repos, err)
		}
		infos, gitDir, err := pure.InspectWorktrees(ctx, dir)
		if err != nil || len(infos) != 1 || infos[0].Branch != "main" || infos[0].Head != "" || infos[0].Problem != "" {
			t.Fatalf("空仓库 unborn branch 不应报错或计入工作树异常：%+v, %v", infos, err)
		}
		mainBranch, mainCommit, targets, problems := space.BuildTargets(gitDir, infos, nil)
		if mainBranch != "main" || mainCommit != "" || len(targets) != 1 || len(problems) != 0 {
			t.Fatalf("BuildTargets 对 unborn 分支不应产生 problems：branch=%q commit=%q targets=%+v problems=%v", mainBranch, mainCommit, targets, problems)
		}
	})

	t.Run("reftable 快速失败与循环符号引用", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "reftable-repo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		raw(t, dir, "init", "-q", "--ref-format=reftable", "-b", "main")
		commitFile(t, dir, "a.txt", "1")
		if _, err := pure.Head(ctx, dir); err == nil || !strings.Contains(err.Error(), "reftable") {
			t.Fatalf("reftable 应明确报错：%v", err)
		}
		if _, err := pure.DiscoverRepos(dir); err == nil || !strings.Contains(err.Error(), "reftable") {
			t.Fatalf("reftable DiscoverRepos 应明确报错：%v", err)
		}

		src := newSource(t)
		write(t, filepath.Join(src, ".git", "HEAD"), "ref: refs/heads/loopA\n")
		write(t, filepath.Join(src, ".git", "refs", "heads", "loopA"), "ref: refs/heads/loopB\n")
		write(t, filepath.Join(src, ".git", "refs", "heads", "loopB"), "ref: refs/heads/loopA\n")
		if _, err := pure.Head(ctx, src); err == nil || !strings.Contains(err.Error(), "循环") {
			t.Fatalf("循环符号引用应当报错：%v", err)
		}
	})
}
