package testdata

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitOut 在目录里执行 git 并返回标准输出。
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s 失败：%v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func TestBuildEndsOnMainBranch(t *testing.T) {
	for _, scenario := range ScenarioNames() {
		t.Run(scenario, func(t *testing.T) {
			result, err := Build(Options{Root: t.TempDir(), BranchCount: 2}, scenario)
			if err != nil {
				t.Fatal(err)
			}
			// 源仓库必须停在主分支上：停在哪条分支，CF 就把哪条当作开发空间的主分支。
			if current := gitOut(t, result.Repo, "rev-parse", "--abbrev-ref", "HEAD"); current != result.MainBranch {
				t.Fatalf("应检出在主分支 %s，实际 %s", result.MainBranch, current)
			}
			if len(result.Branches) != 2 || result.Head == "" {
				t.Fatalf("结果不完整：%+v", result)
			}
			// 源仓库本身不该留未提交改动：否则克隆出来的开发空间会带着无关改动。
			if status := gitOut(t, result.Repo, "status", "--porcelain"); status != "" {
				t.Fatalf("源仓库应保持干净，实际：\n%s", status)
			}
		})
	}
}

func TestFullScenarioCoversChangeKinds(t *testing.T) {
	result, err := Build(Options{Root: t.TempDir(), BranchCount: 2}, "full")
	if err != nil {
		t.Fatal(err)
	}
	// 改名：旧路径消失、新路径存在。
	if _, err := os.Stat(filepath.Join(result.Repo, "old/path/legacy-name.txt")); !os.IsNotExist(err) {
		t.Error("旧路径应已被改名")
	}
	if _, err := os.Stat(filepath.Join(result.Repo, "archive/renamed.txt")); err != nil {
		t.Errorf("改名后的新路径应存在：%v", err)
	}
	// 删除。
	for _, gone := range []string{"obsolete.txt", "app/legacy.go"} {
		if _, err := os.Stat(filepath.Join(result.Repo, gone)); !os.IsNotExist(err) {
			t.Errorf("%s 应已删除", gone)
		}
	}
	// 二进制与大文件。
	for _, bin := range []string{"assets/icon.bin", "assets/favicon.ico"} {
		data, err := os.ReadFile(filepath.Join(result.Repo, bin))
		if err != nil || !strings.Contains(string(data), "\x00") {
			t.Errorf("%s 应含 NUL：%v", bin, err)
		}
	}
	large, err := os.Stat(filepath.Join(result.Repo, "docs/large.txt"))
	if err != nil || large.Size() < 2*1024*1024 {
		t.Errorf("大文件应超过 2 MiB：%v %v", large, err)
	}
	// 分支各自的提交。
	if len(result.Branches) != 2 || len(result.Branches[0].Files) == 0 {
		t.Fatalf("分支应带自己的提交：%+v", result.Branches)
	}
}

func TestApplyDirtyCoversEveryState(t *testing.T) {
	result, err := Build(Options{Root: t.TempDir(), BranchCount: 1}, "gitview")
	if err != nil {
		t.Fatal(err)
	}
	summary, err := ApplyDirty(DirtyOptions{Worktree: result.Repo})
	if err != nil {
		t.Fatal(err)
	}
	// 用 git 自己核对，不依赖构造方的说法。
	actual, err := VerifyDirty(result.Repo)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(summary.Staged, actual.Staged) {
		t.Errorf("已暂存清单不符：预期 %v，实际 %v", summary.Staged, actual.Staged)
	}
	if !sameSet(summary.Unstaged, actual.Unstaged) {
		t.Errorf("未暂存清单不符：预期 %v，实际 %v", summary.Unstaged, actual.Unstaged)
	}
	// 三类状态都在：只暂存、只改未暂存、未跟踪。
	status := gitOut(t, result.Repo, "status", "--porcelain=v1", "-uall")
	for _, want := range []string{"A  dirty/added-staged.txt", " M dirty/modify-unstaged.txt", "?? dirty/untracked.txt"} {
		if !strings.Contains(status, want) {
			t.Errorf("状态里应包含 %q，实际：\n%s", want, status)
		}
	}
	// 暂存后又改的文件同时出现在两侧。
	if !strings.Contains(status, "MM dirty/staged-then-edit.txt") {
		t.Errorf("应有一个既暂存又改动的文件，实际：\n%s", status)
	}
	// 二进制新增。
	if !strings.Contains(status, "dirty/binary-staged.bin") {
		t.Errorf("应有二进制新增，实际：\n%s", status)
	}
}

func TestApplyDirtyRejectsNonRepo(t *testing.T) {
	dir := t.TempDir()
	if _, err := ApplyDirty(DirtyOptions{Worktree: dir}); err == nil {
		t.Fatal("不是 git 工作树时应报错")
	}
	if _, err := ApplyDirty(DirtyOptions{}); err == nil {
		t.Fatal("缺少工作树时应报错")
	}
}

func TestAdapterScenarioWritesManifest(t *testing.T) {
	result, err := Build(Options{Root: t.TempDir(), BranchCount: 1}, "adapter")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(result.Repo, ".dev-tools/adapter.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "contract = 4") || !strings.Contains(string(data), "{{port.web}}") {
		t.Fatalf("适配器内容不对：%s", data)
	}
}

func TestBuildRejectsUnknownScenario(t *testing.T) {
	if _, err := Build(Options{Root: t.TempDir()}, "nope"); err == nil {
		t.Fatal("未知场景应报错")
	}
	if _, err := Build(Options{}, "basic"); err == nil {
		t.Fatal("缺少输出目录应报错")
	}
}

// sameSet 比较两个清单是否一致（顺序无关）。
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	count := map[string]int{}
	for _, v := range a {
		count[v]++
	}
	for _, v := range b {
		count[v]--
		if count[v] < 0 {
			return false
		}
	}
	return true
}

// TestHugeScenarioHasLargeCommit 固定住「能造出大提交」这个能力：
// 大提交是卡顿类问题最容易漏测的规模，必须能随时复现。
func TestHugeScenarioHasLargeCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("造上千文件较慢")
	}
	result, err := Build(Options{Root: t.TempDir(), BranchCount: 1}, "huge")
	if err != nil {
		t.Fatal(err)
	}
	// 文件总数够多：这是让「全盘扫描」类问题暴露的前提。
	tracked := gitOut(t, result.Repo, "ls-files")
	if n := len(strings.Split(strings.TrimSpace(tracked), "\n")); n < 1000 {
		t.Fatalf("文件数应超过一千，实际 %d", n)
	}
	// 至少有一次提交改动过千个文件：这是让「逐文件请求」类问题暴露的前提。
	commits := strings.Split(strings.TrimSpace(gitOut(t, result.Repo, "log", "--format=%H")), "\n")
	maxFiles := 0
	for _, c := range commits {
		// 根提交没有父提交，没有可比的对象，跳过。
		if len(parentsOf(t, result.Repo, c)) == 0 {
			continue
		}
		out := gitOut(t, result.Repo, "diff-tree", "--no-commit-id", "-r", "--name-only", c+"^", c)
		if n := len(strings.Split(strings.TrimSpace(out), "\n")); n > maxFiles {
			maxFiles = n
		}
	}
	if maxFiles < 1000 {
		t.Fatalf("应有提交改动过千个文件，实际最多 %d 个", maxFiles)
	}
}

// TestBulkCommitScenarioScales 确认 manyfiles 可按需调整规模。
func TestBulkCommitScenarioScales(t *testing.T) {
	for _, count := range []int{1, 40, 500} {
		sc := bulkCommitScenario(count)
		if len(sc.Files) != count || len(sc.MainCommits) != 1 || len(sc.MainCommits[0].Files) != count {
			t.Fatalf("规模 %d 的文件与改动数应一致：%d / %d", count, len(sc.Files), len(sc.MainCommits[0].Files))
		}
	}
}

// parentsOf 返回某个提交的父提交列表；根提交返回空。
func parentsOf(t *testing.T, repo, commit string) []string {
	t.Helper()
	out := gitOut(t, repo, "rev-list", "--parents", "-n", "1", commit)
	fields := strings.Fields(out)
	if len(fields) <= 1 {
		return nil
	}
	return fields[1:]
}
