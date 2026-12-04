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

func TestBuildProducesRequestedShape(t *testing.T) {
	root := t.TempDir()
	result, err := Build(Options{Root: root, BranchCount: 2}, "gitview")
	if err != nil {
		t.Fatal(err)
	}
	if result.Scenario != "gitview" || result.MainBranch != "main" || len(result.Branches) != 2 {
		t.Fatalf("结果形状不对：%+v", result)
	}
	if _, err := os.Stat(filepath.Join(result.Repo, ".git")); err != nil {
		t.Fatalf("源码仓库不存在：%v", err)
	}
	// 源码仓库必须停在主分支上：停在哪条分支上，CF 就把哪条当作主分支。
	if current := gitOut(t, result.Repo, "rev-parse", "--abbrev-ref", "HEAD"); current != result.MainBranch {
		t.Fatalf("源码仓库应检出在主分支 %s 上，实际 %s", result.MainBranch, current)
	}
	// 三态改动都造在主分支的工作区里：
	// 已暂存后又改动（AM）、只暂存（A ）、只改动未暂存（M）、未跟踪（??）。
	status := gitOut(t, result.Repo, "status", "--porcelain")
	for _, want := range []string{"AM docs/staged-and-modified.txt", "A  docs/staged-only.txt", "M README.md", "?? docs/untracked.txt"} {
		if !strings.Contains(status, want) {
			t.Errorf("状态里应包含 %q，实际：\n%s", want, status)
		}
	}
}

func TestMainCommitsCoverEachChangeKind(t *testing.T) {
	root := t.TempDir()
	result, err := Build(Options{Root: root, BranchCount: 1}, "gitview")
	if err != nil {
		t.Fatal(err)
	}
	// 改名：旧路径消失、新路径存在。
	if _, err := os.Stat(filepath.Join(result.Repo, "legacy/old-name.txt")); !os.IsNotExist(err) {
		t.Error("旧路径应已被改名")
	}
	if _, err := os.Stat(filepath.Join(result.Repo, "legacy/new-name.txt")); err != nil {
		t.Errorf("新路径应存在：%v", err)
	}
	// 删除。
	if _, err := os.Stat(filepath.Join(result.Repo, "to-remove.txt")); !os.IsNotExist(err) {
		t.Error("待删除文件应已删除")
	}
	// 二进制与大文件。
	bin, err := os.ReadFile(filepath.Join(result.Repo, "assets/logo.bin"))
	if err != nil || !strings.Contains(string(bin), "\x00") {
		t.Errorf("二进制文件应含 NUL：%v", err)
	}
	large, err := os.Stat(filepath.Join(result.Repo, "docs/large.txt"))
	if err != nil || large.Size() < 2*1024*1024 {
		t.Errorf("大文件应超过 2 MiB：%v %v", large, err)
	}
}

func TestAdapterScenarioWritesManifest(t *testing.T) {
	root := t.TempDir()
	result, err := Build(Options{Root: root, BranchCount: 1}, "adapter")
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

func TestScenarioNamesCoverRegistry(t *testing.T) {
	names := ScenarioNames()
	if len(names) != len(scenarios) {
		t.Fatalf("场景名数量应与注册表一致：%v", names)
	}
	for _, name := range []string{"basic", "gitview", "adapter", "conflict", "manyfiles"} {
		if _, ok := scenarios[name]; !ok {
			t.Errorf("缺少场景 %s", name)
		}
	}
}
