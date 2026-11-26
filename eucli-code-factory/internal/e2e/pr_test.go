package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// prView 是 eucli-cf pr 命令输出中测试关心的 PR 字段，对应 api.PullRequest 的 JSON。
type prView struct {
	ID            string `json:"id"`
	Branch        string `json:"branch"`
	Commit        string `json:"commit"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Status        string `json:"status"`
	Note          string `json:"note"`
	CurrentHead   string `json:"currentHead"`
	BranchExists  bool   `json:"branchExists"`
	HeadMatchesPR bool   `json:"headMatchesPR"`
}

// prListResponse 是 eucli-cf pr list 的输出。
type prListResponse struct {
	Items []prView `json:"items"`
}

// prCommand 执行 eucli-cf 的 pr 命令并要求成功，把 JSON 输出解码为 T。
func prCommand[T any](t *testing.T, h *harness, dir string, args ...string) T {
	t.Helper()
	code, out := h.cliRaw(dir, args...)
	if code != 0 {
		t.Fatalf("eucli-cf %s 应成功：%s", strings.Join(args, " "), out)
	}
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("eucli-cf %s 的输出不是预期的 JSON：%v\n%s", strings.Join(args, " "), err, out)
	}
	return v
}

// TestPRCreateAndQuery 覆盖开发侧门禁与查询：未自测通过不能创建 PR，
// 创建结果带分支动态信息，同一分支不能重复创建，列表与详情按编号或当前分支返回同一条 PR。
func TestPRCreateAndQuery(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("prcreate", nil)
	const name = "001-pr/feat"
	wt := h.openBranch(root, name)

	// 未自测通过的分支不能创建 PR。
	reason := h.failed(wt, "pr", "create", "--title", "feat", "--desc", "init")
	if !strings.Contains(reason, "没有自测通过记录") {
		t.Fatalf("未自测通过时应拒绝创建 PR，实际原因：%s", reason)
	}

	// 提交并自测通过后，用描述文件创建 PR。
	h.commitFile(wt, "feat.txt", "feat\n")
	c1 := h.verify(wt)
	descPath := filepath.Join(t.TempDir(), "desc.md")
	writeFile(t, descPath, "# 新增功能\n\n- 一项改动\n")
	created := prCommand[prView](t, h, wt, "pr", "create", "--title", "新增功能", "--desc-file", descPath)
	if created.ID != "pr-001" || created.Status != "open" || created.Commit != c1 ||
		created.Branch != name || !created.BranchExists || !created.HeadMatchesPR {
		t.Fatalf("创建 PR 的结果不对：%+v", created)
	}

	// 同一分支已有 open 的 PR 时提示改用 pr update。
	reason = h.failed(wt, "pr", "create", "--title", "重复", "--desc", "重复")
	if !strings.Contains(reason, "pr update") {
		t.Fatalf("同一分支重复创建应提示改用 pr update，实际原因：%s", reason)
	}

	// 默认列表只含这条 open 的 PR。
	if items := prCommand[prListResponse](t, h, root, "pr", "list").Items; len(items) != 1 || items[0].ID != "pr-001" {
		t.Fatalf("pr list 默认应只含 pr-001：%+v", items)
	}

	// 按编号与在当前分支工作树中无参查询，返回同一条 PR。
	byID := prCommand[prView](t, h, root, "pr", "show", "pr-001")
	byBranch := prCommand[prView](t, h, wt, "pr", "show")
	if byID != byBranch {
		t.Fatalf("按编号与按当前分支查询应返回同一条 PR：%+v 与 %+v", byID, byBranch)
	}
	if byID.ID != "pr-001" || byID.Commit != c1 || byID.Branch != name || byID.Title != "新增功能" {
		t.Fatalf("pr show 的结果不对：%+v", byID)
	}
}

// TestPRUpdateAndSync 覆盖分支变更后 PR 落后于分支 HEAD、未重新自测不能同步、
// 只改标题不刷新提交号，以及重新自测后 --sync 刷新提交号并更新描述。
func TestPRUpdateAndSync(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("prupdate", nil)
	const name = "001-pr/feat"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "feat.txt", "feat\n")
	c1 := h.verify(wt)
	created := prCommand[prView](t, h, wt, "pr", "create", "--title", "初版", "--desc", "初始描述")
	if created.ID != "pr-001" || created.Commit != c1 || !created.HeadMatchesPR {
		t.Fatalf("创建 PR 的结果不对：%+v", created)
	}

	// 分支上新提交后，PR 记录的提交号落后于分支 HEAD。
	h.commitFile(wt, "more.txt", "more\n")
	c2 := gitOut(t, wt, "rev-parse", "HEAD")
	if c2 == c1 {
		t.Fatal("新提交后 HEAD 应当变化")
	}
	shown := prCommand[prView](t, h, root, "pr", "show", "pr-001")
	if shown.HeadMatchesPR || shown.CurrentHead != c2 || shown.Commit != c1 {
		t.Fatalf("分支变更后 PR 应落后于分支 HEAD：%+v", shown)
	}

	// 新提交未自测通过时不能同步提交号。
	if reason := h.failed(root, "pr", "update", "pr-001", "--sync"); !strings.Contains(reason, "没有自测通过记录") {
		t.Fatalf("未重新自测通过时应拒绝同步，实际原因：%s", reason)
	}

	// 只改标题不校验自测记录，提交号保持 c1。
	updated := prCommand[prView](t, h, root, "pr", "update", "pr-001", "--title", "新标题")
	if updated.Title != "新标题" || updated.Commit != c1 || updated.Description != "初始描述" {
		t.Fatalf("只改标题应保持提交号 c1 与描述：%+v", updated)
	}

	// 重新自测通过后同步提交号并更新描述。
	if verified := h.verify(wt); verified != c2 {
		t.Fatalf("重新自测应针对 %s，实际 %s", c2, verified)
	}
	synced := prCommand[prView](t, h, root, "pr", "update", "pr-001", "--sync", "--desc", "更新描述")
	if synced.Commit != c2 || !synced.HeadMatchesPR || synced.Title != "新标题" || synced.Description != "更新描述" {
		t.Fatalf("同步提交号后的 PR 不对：%+v", synced)
	}
}

// TestPRLifecycleAndRetire 覆盖关闭、重开、外部手动合入后标记合并，以及退役分支后历史 PR 仍可查阅。
func TestPRLifecycleAndRetire(t *testing.T) {
	h := newHarness(t)
	root, src := h.newSpace("prlifecycle", nil)
	const name = "001-pr/feat"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "feat.txt", "feat\n")
	commit := h.verify(wt)
	if created := prCommand[prView](t, h, wt, "pr", "create", "--title", "生命周期", "--desc", "验证状态流转"); created.ID != "pr-001" {
		t.Fatalf("创建 PR 的结果不对：%+v", created)
	}

	// 关闭：记录备注，默认列表看不到，closed 列表能看到。
	closed := prCommand[prView](t, h, root, "pr", "close", name, "--note", "先暂缓")
	if closed.Status != "closed" || closed.Note != "先暂缓" {
		t.Fatalf("关闭 PR 的结果不对：%+v", closed)
	}
	if items := prCommand[prListResponse](t, h, root, "pr", "list").Items; len(items) != 0 {
		t.Fatalf("关闭后默认列表应为空：%+v", items)
	}
	if items := prCommand[prListResponse](t, h, root, "pr", "list", "--status", "closed").Items; len(items) != 1 || items[0].ID != "pr-001" {
		t.Fatalf("closed 列表应含 pr-001：%+v", items)
	}

	// 重新打开。
	if reopened := prCommand[prView](t, h, root, "pr", "reopen", "pr-001"); reopened.Status != "open" {
		t.Fatalf("重新打开后应为 open：%+v", reopened)
	}

	// 在源码仓库手动合入一个提交，模拟外部合并后标记 PR 为 merged。
	h.commitFile(src, "merged.txt", "merged\n")
	merged := prCommand[prView](t, h, root, "pr", "merge", "pr-001", "--note", "已手动合并到 trunk")
	if merged.Status != "merged" || merged.Note != "已手动合并到 trunk" {
		t.Fatalf("标记合并的结果不对：%+v", merged)
	}

	// merged 是终态：不能再关闭或修改标题。
	if reason := h.failed(root, "pr", "close", "pr-001"); !strings.Contains(reason, "已合并") {
		t.Fatalf("merged 的 PR 不能关闭，实际原因：%s", reason)
	}
	if reason := h.failed(root, "pr", "update", "pr-001", "--title", "x"); !strings.Contains(reason, "已合并") {
		t.Fatalf("merged 的 PR 不能修改，实际原因：%s", reason)
	}

	// 退役分支后历史 PR 仍可查阅，但分支动态信息标记为不存在。
	h.succeeded(root, "branch", "retire", name)
	retired := prCommand[prView](t, h, root, "pr", "show", "pr-001")
	if retired.Status != "merged" || retired.Commit != commit || retired.BranchExists || retired.HeadMatchesPR {
		t.Fatalf("退役后应保留历史 PR 且标记分支不存在：%+v", retired)
	}
}

// spaceStatus 是 eucli-cf status 输出中测试关心的字段。
type spaceStatus struct {
	MainCommit string   `json:"mainCommit"`
	Problems   []string `json:"problems"`
	Branches   []struct {
		Name string `json:"name"`
	} `json:"branches"`
}

// requireNoProblems 执行 eucli-cf status 并要求没有任何一致性问题，返回状态。
func requireNoProblems(t *testing.T, h *harness, dir string) spaceStatus {
	t.Helper()
	st := prCommand[spaceStatus](t, h, dir, "status")
	if len(st.Problems) != 0 {
		t.Fatalf("开发空间的 problems 应为空：%v", st.Problems)
	}
	return st
}

// TestExternalFreeEditAndManualMerge 覆盖外部合并者的自由操作：直接改分支工作树、
// 自建未登记的工作树与分支、在源码仓库手动合并推进主分支，全程 status 无问题；
// 最后标记 PR 合并并退役分支，历史 PR 仍可查阅。
func TestExternalFreeEditAndManualMerge(t *testing.T) {
	h := newHarness(t)
	root, src := h.newSpace("extmerge", nil)
	const branchA, branchB = "001-ext/a", "001-ext/b"

	wtA := h.openBranch(root, branchA)
	h.commitFile(wtA, "a.txt", "a\n")
	commitA := h.verify(wtA)
	wtB := h.openBranch(root, branchB)
	h.commitFile(wtB, "b.txt", "b\n")
	commitB := h.verify(wtB)
	for _, in := range []struct{ wt, title string }{{wtA, "分支 A"}, {wtB, "分支 B"}} {
		if created := prCommand[prView](t, h, in.wt, "pr", "create", "--title", in.title, "--desc", "外部合并测试"); created.Status != "open" {
			t.Fatalf("创建 PR 的结果不对：%+v", created)
		}
	}

	// 1. 外部直接修改分支 A 的工作树并提交：PR 落后于分支 HEAD，但状态没有问题。
	h.commitFile(wtA, "a.txt", "a-external\n")
	headA := gitOut(t, wtA, "rev-parse", "HEAD")
	shown := prCommand[prView](t, h, root, "pr", "show", "pr-001")
	if shown.Commit != commitA || shown.CurrentHead != headA || shown.HeadMatchesPR {
		t.Fatalf("外部提交后 pr-001 应落后于分支 HEAD：%+v", shown)
	}
	requireNoProblems(t, h, root)

	// 2. 外部自建未登记的工作树与分支：不报问题，也不妨碍新开分支与自测。
	externalWT := filepath.Join(root, "worktrees", "external", "tmp")
	gitRun(t, src, "worktree", "add", "-b", "external/tmp", externalWT, "trunk")
	requireNoProblems(t, h, root)
	const branchC = "001-ext/c"
	wtC := h.openBranch(root, branchC)
	h.commitFile(wtC, "c.txt", "c\n")
	h.verify(wtC)
	h.succeeded(root, "branch", "retire", branchC)

	// 3. 外部在源码仓库手动合并两个分支推进主分支：status 无问题，mainCommit 为最新提交。
	gitRun(t, src, "merge", "--no-ff", branchA, "-m", "manual merge a")
	gitRun(t, src, "merge", "--no-ff", branchB, "-m", "manual merge b")
	mainHead := gitOut(t, src, "rev-parse", "HEAD")
	st := requireNoProblems(t, h, root)
	if st.MainCommit != mainHead {
		t.Fatalf("mainCommit 应为最新提交 %s，实际 %q", mainHead, st.MainCommit)
	}

	// 4. 标记两条 PR 合并并退役两个分支，全空间仍无异常，历史 PR 仍可查阅。
	for _, id := range []string{"pr-001", "pr-002"} {
		if merged := prCommand[prView](t, h, root, "pr", "merge", id, "--note", "已手动合并"); merged.Status != "merged" {
			t.Fatalf("标记合并的结果不对：%+v", merged)
		}
	}
	h.succeeded(root, "branch", "retire", branchA)
	h.succeeded(root, "branch", "retire", branchB)
	st = requireNoProblems(t, h, root)
	if len(st.Branches) != 0 {
		t.Fatalf("退役后不应再有登记的分支：%+v", st.Branches)
	}
	for id, commit := range map[string]string{"pr-001": commitA, "pr-002": commitB} {
		got := prCommand[prView](t, h, root, "pr", "show", id)
		if got.Status != "merged" || got.Commit != commit || got.BranchExists || got.HeadMatchesPR {
			t.Fatalf("退役后 %s 应保留并使用为空的分支动态信息：%+v", id, got)
		}
	}
	// 外部自建的工作树仍然存在，且其中可直接继续工作。
	if _, err := os.Stat(filepath.Join(externalWT, "README.md")); err != nil {
		t.Fatalf("外部自建工作树应保持可用：%v", err)
	}
}
