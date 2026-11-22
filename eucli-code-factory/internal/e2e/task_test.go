package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestManagementTaskLifecycle 覆盖管理区轻封装闭环：
// 1) eucli-cf init 自动将 management\ 初始化为独立 Git 仓库，并建立 tasks\ 与 archive\；
// 2) task new 顺延三位编号建目录防撞号；目录内文档与独立 Git 提交完全自由不受管；
// 3) task archive 归档前拦截仍有活跃分支的任务，收尾后安全移动至 archive\ 且不删除文档；
// 4) 归档后再新建任务仍顺延递增编号，不与已归档任务撞号。
func TestManagementTaskLifecycle(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("taskflow", nil)

	mgmt := filepath.Join(root, "management")
	if info, err := os.Stat(filepath.Join(mgmt, ".git")); err != nil || !info.IsDir() {
		t.Fatalf("init 后 management\\.git 应已初始化：%v", err)
	}
	if got := strings.TrimSpace(gitOut(t, mgmt, "symbolic-ref", "--short", "HEAD")); got != "main" {
		t.Fatalf("management 默认分支应为 main，实际 %q", got)
	}

	// 1. 顺序创建任务 001 与 002
	code, t1 := h.cli(root, "task", "new", "sync-engine")
	if code != 0 || t1["name"] != "001-sync-engine" || t1["status"] != "active" {
		t.Fatalf("task new 1 失败（code=%d）：%v", code, t1)
	}
	code, t2 := h.cli(root, "task", "new", "ui-polish")
	if code != 0 || t2["name"] != "002-ui-polish" {
		t.Fatalf("task new 2 失败（code=%d）：%v", code, t2)
	}

	// 2. 在管理区独立 Git 中自由写文档并提交
	t1Path := t1["path"].(string)
	writeFile(t, filepath.Join(t1Path, "design.md"), "# 同步引擎设计\n")
	gitRun(t, mgmt, "config", "user.name", "tester")
	gitRun(t, mgmt, "config", "user.email", "tester@example.com")
	gitRun(t, mgmt, "add", "tasks/001-sync-engine/design.md")
	gitRun(t, mgmt, "commit", "-q", "-m", "add design")

	// 3. 该任务下有活跃分支时，task archive 必须拦截并列出分支名
	branchName := "001-sync-engine/storage"
	_ = h.openBranch(root, branchName)

	code, listActive := h.cli(root, "task", "list")
	if code != 0 || len(listActive["tasks"].([]any)) != 2 {
		t.Fatalf("task list 异常（code=%d）：%v", code, listActive)
	}
	firstTask := listActive["tasks"].([]any)[0].(map[string]any)
	activeBranches := firstTask["activeBranches"].([]any)
	if len(activeBranches) != 1 || activeBranches[0] != branchName {
		t.Fatalf("task list 应反映活跃分支，实际：%v", firstTask)
	}

	code, blocked := h.cli(root, "task", "archive", "001-sync-engine")
	if code != 1 || !strings.Contains(blocked["reason"].(string), branchName) {
		t.Fatalf("有活跃分支时应拒绝归档（code=%d）：%v", code, blocked)
	}

	// 4. 分支退役后允许归档，目录及文档原样移至 management\archive\001-sync-engine
	h.succeeded(root, "branch", "retire", branchName)
	code, arch := h.cli(root, "task", "archive", "001-sync-engine")
	if code != 0 || arch["status"] != "archived" {
		t.Fatalf("分支退役后归档应成功（code=%d）：%v", code, arch)
	}
	archPath := arch["path"].(string)
	rawDoc, err := os.ReadFile(filepath.Join(archPath, "design.md"))
	if err != nil || string(rawDoc) != "# 同步引擎设计\n" {
		t.Fatalf("归档后文档丢失或损坏：(%q, %v)", string(rawDoc), err)
	}

	// 5. 归档后再新建任务，编号顺延到 003 不撞号
	code, t3 := h.cli(root, "task", "new", "cleanup")
	if code != 0 || t3["name"] != "003-cleanup" {
		t.Fatalf("归档后新建任务应顺延至 003-cleanup（code=%d）：%v", code, t3)
	}

	code, listArchived := h.cli(root, "task", "list", "--status", "archived")
	if code != 0 || len(listArchived["tasks"].([]any)) != 1 {
		t.Fatalf("archived 列表应有 1 项：%v", listArchived)
	}
	code, listAll := h.cli(root, "task", "list", "--status", "all")
	if code != 0 || len(listAll["tasks"].([]any)) != 3 {
		t.Fatalf("all 列表应有 3 项：%v", listAll)
	}
}
