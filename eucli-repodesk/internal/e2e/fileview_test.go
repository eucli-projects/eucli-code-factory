package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"eucli-repodesk/internal/api"
)

// TestFileTreeAndPreview 端到端覆盖：
// 1. dev-space 根目录（实时磁盘、保留 worktrees/management/shared、默认折叠忽略构建目录并支持一键展开）；
// 2. 已检出工作树（磁盘实时，含未跟踪与未提交文件、越界与符号链接/Junction 逃逸拒绝）；
// 3. 未检出本地分支（经 eucli-rdd-gitview 读取 Git 提交树快照，含该分支独有文本与二进制文件）；
// 4. 普通本地 Git 仓库（repo 形态）根目录、关联工作树与未检出分支；
// 5. 普通非 Git 文件夹（folder 形态）只读浏览、Git 接口明确拒绝及初始化 Git 后无缝升级为 repo。
func TestFileTreeAndPreview(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	// --- 场景 1~3：多仓库目录 ---
	wsRoot, wsRepo, wsWT, _ := h.createMultiRepoWorkspace("fileview")
	// 补充外层目录与默认忽略构建目录。
	writeFile(t, filepath.Join(wsRoot, "shared", "config.txt"), "shared-data\n")
	writeFile(t, filepath.Join(wsRoot, "node_modules", "pkg", "index.js"), "module.exports = 1\n")
	writeFile(t, filepath.Join(wsRoot, "dist", "bundle.js"), "console.log(1)\n")

	// 在未检出的本地分支 release/v1 制造一条独有提交（主分支与工作树都不存在该文件）。
	tmpCheckout := filepath.Join(h.base, "tmp-release-wt")
	gitRun(t, wsRepo, "worktree", "add", "-q", tmpCheckout, "release/v1")
	writeFile(t, filepath.Join(tmpCheckout, "docs", "release-only.md"), "# Release v1\n仅存在于未检出分支\n")
	if err := os.MkdirAll(filepath.Join(tmpCheckout, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpCheckout, "assets", "logo.bin"), []byte{0x89, 'P', 'N', 'G', 0x00, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, tmpCheckout, "add", ".")
	gitRun(t, tmpCheckout, "commit", "-q", "-m", "release v1 独有文件")
	releaseCommit := h.head(tmpCheckout)
	gitRun(t, wsRepo, "worktree", "remove", "--force", tmpCheckout)

	// 在已检出工作树 feat/demo 写入未跟踪文件，并准备仓外机密文件测试逃逸拦截。
	writeFile(t, filepath.Join(wsWT, "untracked-live.txt"), "live-from-disk\n")
	outsideDir := filepath.Join(h.base, "outside-secret")
	writeFile(t, filepath.Join(outsideDir, "secret.txt"), "DO-NOT-LEAK")
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(wsWT, "escape-link"), outsideDir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("创建测试用 NTFS Junction 失败：%v\n%s", err, out)
		}
	} else if err := os.Symlink(outsideDir, filepath.Join(wsWT, "escape-link")); err != nil {
		t.Fatalf("创建测试用符号链接失败：%v", err)
	}

	regWS := h.succeeded(h.base, "space", "register", wsRoot)
	wsID, c := gitViewClient(t, h, regWS["id"].(string))

	// 1. Space root：默认折叠 node_modules 与 dist，保留 management / shared / worktrees / fileview。
	rootTreeResp, err := c.SpaceFileTreeWithResponse(ctx, wsID, &api.SpaceFileTreeParams{Scope: api.Space})
	if err != nil || rootTreeResp.JSON200 == nil {
		t.Fatalf("列举 dev-space 根目录失败：%v %s", err, rootTreeResp.Body)
	}
	rootTree := rootTreeResp.JSON200
	if rootTree.Source != api.Disk || rootTree.HiddenIgnoredCount != 2 {
		t.Fatalf("dev-space 根目录元信息不对：%+v", rootTree)
	}
	names := entryNames(rootTree.Entries)
	for _, mustHave := range []string{"fileview", "management", "shared", "worktrees"} {
		if !contains(names, mustHave) {
			t.Fatalf("dev-space 根目录应包含 %q，实际：%v", mustHave, names)
		}
	}
	for _, mustHide := range []string{"node_modules", "dist"} {
		if contains(names, mustHide) {
			t.Fatalf("dev-space 根目录默认应折叠 %q，实际：%v", mustHide, names)
		}
	}

	// includeIgnored=true 展开并标记 ignored=true。
	include := true
	fullTreeResp, err := c.SpaceFileTreeWithResponse(ctx, wsID, &api.SpaceFileTreeParams{
		Scope:          api.Space,
		IncludeIgnored: &include,
	})
	if err != nil || fullTreeResp.JSON200 == nil || fullTreeResp.JSON200.HiddenIgnoredCount != 0 {
		t.Fatalf("展开忽略目录失败：%v %s", err, fullTreeResp.Body)
	}
	foundIgnored := 0
	for _, e := range fullTreeResp.JSON200.Entries {
		if e.Name == "node_modules" || e.Name == "dist" {
			if !e.Ignored {
				t.Fatalf("展开后的忽略目录 %q 必须标记 ignored=true", e.Name)
			}
			foundIgnored++
		}
	}
	if foundIgnored != 2 {
		t.Fatalf("展开后应看到 2 个忽略目录，实际 %d", foundIgnored)
	}

	// 读取 dev-space 外层 shared/config.txt。
	sharedFile, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Scope: api.Space,
		Path:  "shared/config.txt",
	})
	if err != nil || sharedFile.JSON200 == nil || sharedFile.JSON200.Content.Text == nil || *sharedFile.JSON200.Content.Text != "shared-data\n" {
		t.Fatalf("读取 dev-space 外层文件失败：%v %s", err, sharedFile.Body)
	}

	// 2. 已检出工作树 feat/demo：磁盘实时读取未跟踪文件，拒绝 .. 与符号链接/Junction 逃逸。
	wtTarget := "feat/demo"
	liveFile, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Scope:  api.Target,
		Target: &wtTarget,
		Path:   "untracked-live.txt",
	})
	if err != nil || liveFile.JSON200 == nil || liveFile.JSON200.Source != api.Disk ||
		liveFile.JSON200.Content.Text == nil || *liveFile.JSON200.Content.Text != "live-from-disk\n" {
		t.Fatalf("已检出工作树应实时读到磁盘未跟踪文件：%v %s", err, liveFile.Body)
	}
	for _, bad := range []string{"../outside-secret/secret.txt", "escape-link/secret.txt"} {
		r, reqErr := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
			Scope:  api.Target,
			Target: &wtTarget,
			Path:   bad,
		})
		if reqErr != nil || r.JSONDefault == nil {
			t.Fatalf("越界/逃逸路径 %q 必须被拒绝：%v %s", bad, reqErr, r.Body)
		}
	}

	// 3. 未检出本地分支 release/v1：经 Git 快照列举与读取独有文件与二进制文件。
	refTarget := "release/v1"
	docsPath := "docs"
	refTree, err := c.SpaceFileTreeWithResponse(ctx, wsID, &api.SpaceFileTreeParams{
		Scope:  api.Target,
		Target: &refTarget,
		Path:   &docsPath,
	})
	if err != nil || refTree.JSON200 == nil || refTree.JSON200.Source != api.Git ||
		refTree.JSON200.Commit == nil || *refTree.JSON200.Commit != releaseCommit {
		t.Fatalf("未检出分支目录列举失败：%v %s", err, refTree.Body)
	}
	if !contains(entryNames(refTree.JSON200.Entries), "release-only.md") {
		t.Fatalf("未检出分支应看到独有文件：%+v", refTree.JSON200.Entries)
	}

	refText, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Scope:  api.Target,
		Target: &refTarget,
		Path:   "docs/release-only.md",
	})
	if err != nil || refText.JSON200 == nil || refText.JSON200.Source != api.Git ||
		refText.JSON200.Content.Text == nil || !strings.Contains(*refText.JSON200.Content.Text, "仅存在于未检出分支") {
		t.Fatalf("未检出分支文本读取不对：%v %s", err, refText.Body)
	}

	refBin, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Scope:  api.Target,
		Target: &refTarget,
		Path:   "assets/logo.bin",
	})
	if err != nil || refBin.JSON200 == nil || refBin.JSON200.Content.Kind != api.Binary ||
		refBin.JSON200.Content.Size == nil || *refBin.JSON200.Content.Size != 6 {
		t.Fatalf("未检出分支二进制读取不对：%v %s", err, refBin.Body)
	}

	// 3.5 多仓库目录中指定第二子仓库（management）的工作树读取。
	mgmtRepo := "management"
	mgmtMain := "main"
	mgmtFile, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Repo:   &mgmtRepo,
		Scope:  api.Target,
		Target: &mgmtMain,
		Path:   "README.md",
	})
	if err != nil || mgmtFile.JSON200 == nil || mgmtFile.JSON200.Content.Text == nil || *mgmtFile.JSON200.Content.Text != "management\n" {
		t.Fatalf("第二子仓库工作树读取不对：%v %s", err, mgmtFile.Body)
	}

	// --- 场景 4：普通本地 Git 仓库（repo 形态） ---
	plainRepo, _ := h.createOrdinaryRepo("plain-files")
	regPlain := h.succeeded(h.base, "space", "register", plainRepo)
	plainID := regPlain["id"].(string)

	plainTree, err := c.SpaceFileTreeWithResponse(ctx, plainID, &api.SpaceFileTreeParams{Scope: api.Space})
	if err != nil || plainTree.JSON200 == nil || plainTree.JSON200.Source != api.Disk {
		t.Fatalf("普通仓库根目录列举失败：%v %s", err, plainTree.Body)
	}
	if !contains(entryNames(plainTree.JSON200.Entries), "README.md") || plainTree.JSON200.HiddenIgnoredCount < 1 {
		t.Fatalf("普通仓库应列出 README.md 并默认折叠 .git：%+v", plainTree.JSON200)
	}
	docsOnly := "docs/only"
	plainRefFile, err := c.SpaceFileContentWithResponse(ctx, plainID, &api.SpaceFileContentParams{
		Scope:  api.Target,
		Target: &docsOnly,
		Path:   "README.md",
	})
	if err != nil || plainRefFile.JSON200 == nil || plainRefFile.JSON200.Source != api.Git ||
		plainRefFile.JSON200.Content.Text == nil || !strings.Contains(*plainRefFile.JSON200.Content.Text, "plain-files") {
		t.Fatalf("普通仓库未检出分支读取不对：%v %s", err, plainRefFile.Body)
	}

	// --- 场景 5：普通非 Git 文件夹（folder 形态） ---
	folderDir := filepath.Join(h.base, "plain-notes")
	writeFile(t, filepath.Join(folderDir, "notes", "readme.txt"), "hello plain folder\n")
	writeFile(t, filepath.Join(folderDir, "node_modules", "dep", "a.js"), "1\n")

	regFolder := h.succeeded(h.base, "space", "register", folderDir)
	if regFolder["kind"] != "folder" {
		t.Fatalf("普通非 Git 目录应识别为 folder：%v", regFolder)
	}
	folderID := regFolder["id"].(string)

	// 在普通文件夹子目录内可直接 status 与 resolve，且 git targets 明确报错。
	folderStatus := h.succeeded(filepath.Join(folderDir, "notes"), "status")
	if folderStatus["kind"] != "folder" || len(folderStatus["branches"].([]any)) != 0 {
		t.Fatalf("普通文件夹 status 不对：%v", folderStatus)
	}
	if badCode, badOut := h.cliRaw(folderDir, "git", "targets"); badCode == 0 || !strings.Contains(badOut, "普通文件夹") {
		t.Fatalf("普通文件夹执行 git targets 应明确报错（exit=%d）：%s", badCode, badOut)
	}

	// 文件树与内容预览正常工作并保持目录隔离。
	folderTree, err := c.SpaceFileTreeWithResponse(ctx, folderID, &api.SpaceFileTreeParams{Scope: api.Space})
	if err != nil || folderTree.JSON200 == nil || folderTree.JSON200.Source != api.Disk ||
		folderTree.JSON200.HiddenIgnoredCount != 1 || !contains(entryNames(folderTree.JSON200.Entries), "notes") {
		t.Fatalf("普通文件夹根目录列举不对：%v %s", err, folderTree.Body)
	}
	folderFile, err := c.SpaceFileContentWithResponse(ctx, folderID, &api.SpaceFileContentParams{
		Scope: api.Space,
		Path:  "notes/readme.txt",
	})
	if err != nil || folderFile.JSON200 == nil || folderFile.JSON200.Content.Text == nil ||
		*folderFile.JSON200.Content.Text != "hello plain folder\n" {
		t.Fatalf("普通文件夹文件读取不对：%v %s", err, folderFile.Body)
	}
	if escapeResp, reqErr := c.SpaceFileContentWithResponse(ctx, folderID, &api.SpaceFileContentParams{
		Scope: api.Space,
		Path:  "../outside-secret/secret.txt",
	}); reqErr != nil || escapeResp.JSONDefault == nil {
		t.Fatalf("普通文件夹越界路径必须被拒绝：%v %s", reqErr, escapeResp.Body)
	}

	// 后续在普通文件夹内初始化 Git 后，无需重新登记即可自动识别为 repo。
	// 先验证按需文件监听（files/changes）在真实磁盘写入后及时唤醒长轮询。
	initChange, err := c.SpaceFileChangesWithResponse(ctx, folderID, &api.SpaceFileChangesParams{Scope: api.Space})
	if err != nil || initChange.JSON200 == nil || initChange.JSON200.Version <= 0 {
		t.Fatalf("普通文件夹首次 files/changes 失败：%v %s", err, initChange.Body)
	}
	v1 := initChange.JSON200.Version
	watchCh := make(chan int64, 1)
	watchErrCh := make(chan error, 1)
	go func() {
		since := v1
		resp, cerr := c.SpaceFileChangesWithResponse(ctx, folderID, &api.SpaceFileChangesParams{
			Scope: api.Space,
			Since: &since,
		})
		if cerr != nil || resp.JSON200 == nil {
			watchErrCh <- cerr
			return
		}
		watchCh <- resp.JSON200.Version
	}()
	time.Sleep(150 * time.Millisecond)
	writeFile(t, filepath.Join(folderDir, "notes", "live-watch.txt"), "live watch update\n")
	select {
	case v2 := <-watchCh:
		if v2 <= v1 {
			t.Fatalf("磁盘新增文件后版本号应递增：v1=%d v2=%d", v1, v2)
		}
	case werr := <-watchErrCh:
		t.Fatalf("files/changes 长轮询失败：%v", werr)
	case <-time.After(8 * time.Second):
		t.Fatal("磁盘新增文件后 files/changes 长轮询超时未唤醒")
	}

	// 刚 git init 尚无提交时应识别为 repo，且 problems 为空（不误报工作树异常）。
	gitRun(t, folderDir, "init", "-q", "-b", "main")
	unborn := h.succeeded(folderDir, "status")
	if unborn["kind"] != "repo" || unborn["mainBranch"] != "main" {
		t.Fatalf("初始化 Git 后应自动升级为 repo：%v", unborn)
	}
	if probs, ok := unborn["problems"].([]any); !ok || len(probs) != 0 {
		t.Fatalf("刚 git init 尚无提交的仓库不应报工作树异常：%v", unborn)
	}
	h.commitFile(folderDir, "init.txt", "upgraded\n")
	upgraded := h.succeeded(folderDir, "status")
	if upgraded["kind"] != "repo" || upgraded["mainBranch"] != "main" || upgraded["mainCommit"] == nil {
		t.Fatalf("首次提交后应展示 mainCommit：%v", upgraded)
	}
}

func entryNames(entries []api.FileEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
