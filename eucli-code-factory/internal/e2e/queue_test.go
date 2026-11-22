package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// roundTimeout 是等待一轮结束的上限。
const roundTimeout = 3 * time.Minute

// roundDelaySeconds 是测试用的凑批时间（秒）：留出两次排队之间的时间窗口，让两个分支进入同一轮。
const roundDelaySeconds = 3

// queueStatus 返回开发空间的合并队列状态。
func (h *harness) queueStatus(root string) map[string]any {
	h.t.Helper()
	code, st := h.cli(root, "queue", "status")
	if code != 0 {
		h.t.Fatalf("queue status 失败：%v", st)
	}
	return st
}

// queued 把当前目录所在的分支加入合并队列并要求成功，返回排队结果。
func (h *harness) queued(worktree string) map[string]any {
	h.t.Helper()
	code, q := h.cli(worktree, "queue", "add")
	if code != 0 {
		h.t.Fatalf("queue add 失败：%v", q)
	}
	return q
}

// integrationWorktree 返回开发空间中 integration 工作树的路径（按开发空间布局推导，不经服务器）。
func integrationWorktree(root string) string {
	return filepath.Join(root, "worktrees", "integration")
}

// queueItems 返回排队中的分支名，按排队先后排列。
func queueItems(st map[string]any) []string {
	items, _ := st["items"].([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			if b, ok := m["branch"].(string); ok {
				out = append(out, b)
			}
		}
	}
	return out
}

// rounds 返回轮次记录，按轮次号递增排列。
func rounds(st map[string]any) []map[string]any {
	list, _ := st["rounds"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// waitRound 轮询 queue status，等到轮次数多于 before 且队列已空，再等这一轮的作业结束，返回新增的最后一条轮次记录；超时后失败。
// 写入轮次记录后，一轮作业还会紧接着更新种子（D23）；此时队列已空，queue run 只会返回进行中的一轮或报告队列为空。
func (h *harness) waitRound(root string, before int, timeout time.Duration) map[string]any {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		st := h.queueStatus(root)
		list := rounds(st)
		if len(list) > before && len(queueItems(st)) == 0 {
			h.waitRoundJob(root)
			return list[len(list)-1]
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("%s 内没有等到一轮结束：%v", timeout, st)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// waitRoundJob 在队列为空时等待进行中的一轮作业结束；没有进行中的一轮时直接返回。
func (h *harness) waitRoundJob(root string) {
	h.t.Helper()
	code, v := h.cli(root, "queue", "run")
	if code == 0 {
		h.waitJob(root, v)
		return
	}
	if reason, _ := v["reason"].(string); !strings.Contains(reason, "合并队列为空") {
		h.t.Fatalf("等待一轮作业结束时 queue run 应返回进行中的一轮或报告队列为空，实际：%v", v)
	}
}

// branchReason 从 [{branch, reason}] 中取出指定分支的原因。
func branchReason(v any, branch string) (string, bool) {
	list, _ := v.([]any)
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if m["branch"] == branch {
			reason, _ := m["reason"].(string)
			return reason, true
		}
	}
	return "", false
}

// stringsOf 把 JSON 的字符串数组转成 []string。
func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// sameSet 判断两个字符串集合是否相同（顺序无关）。
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

// assertMerged 检查一轮记录中进入 main 的分支集合。
func assertMerged(t *testing.T, round map[string]any, want ...string) {
	t.Helper()
	if got := stringsOf(round["merged"]); !sameSet(got, want) {
		t.Fatalf("进入 main 的分支应为 %v，实际 %v（整轮：%v）", want, got, round)
	}
	if failures := stringsOf(round["retireFailures"]); len(failures) > 0 {
		t.Fatalf("进入 main 的分支退役不应失败：%v", round)
	}
}

// assertRejected 检查一轮记录中分支已被退回，且原因包含 want 中的全部片段，返回该原因。
func assertRejected(t *testing.T, round map[string]any, branch string, want ...string) string {
	t.Helper()
	reason, ok := branchReason(round["rejected"], branch)
	if !ok {
		t.Fatalf("分支 %s 应被退回（整轮：%v）", branch, round)
	}
	for _, w := range want {
		if !strings.Contains(reason, w) {
			t.Fatalf("分支 %s 的退回原因应包含 %q，实际：%s", branch, w, reason)
		}
	}
	return reason
}

// assertRetired 检查分支已从登记表移除且工作树已删除。
func (h *harness) assertRetired(root, branch, worktree string) {
	h.t.Helper()
	_, st := h.cli(root, "status")
	for _, b := range st["branches"].([]any) {
		if m, ok := b.(map[string]any); ok && m["name"] == branch {
			h.t.Fatalf("分支 %s 应已退役，实际仍在登记表中：%v", branch, st)
		}
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		h.t.Fatalf("分支 %s 退役后工作树 %s 应被删除：%v", branch, worktree, err)
	}
}

// assertRegistered 检查分支仍在登记表中且工作树存在。
func (h *harness) assertRegistered(root, branch, worktree string) {
	h.t.Helper()
	_, st := h.cli(root, "status")
	for _, b := range st["branches"].([]any) {
		if m, ok := b.(map[string]any); ok && m["name"] == branch {
			if _, err := os.Stat(worktree); err != nil {
				h.t.Fatalf("分支 %s 已登记，工作树应存在：%v", branch, err)
			}
			return
		}
	}
	h.t.Fatalf("分支 %s 应在登记表中：%v", branch, st)
}

// TestQueueMerge 覆盖正常合并：两个分支各自提交并自测通过后排队，自动调度执行一轮，
// 两者都进入 main 并自动退役，integration 与 main 指向同一提交，main 上的提交由 eucli-cfd 身份的合并提交构成。
func TestQueueMerge(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("merge", nil)
	mainBefore := gitOut(t, src, "rev-parse", "HEAD")

	first, second := "001-merge/alpha", "001-merge/beta"
	wts := map[string]string{first: h.openBranch(root, first), second: h.openBranch(root, second)}
	h.commitFile(wts[first], "alpha.txt", "alpha\n")
	h.commitFile(wts[second], "beta.txt", "beta\n")
	firstCommit, secondCommit := h.verify(wts[first]), h.verify(wts[second])

	// 两个分支依次排队；排队结果给出位置与排队时的提交号。
	if q := h.queued(wts[first]); q["position"] != float64(1) || q["commit"] != firstCommit {
		t.Fatalf("第一个分支的排队结果不对：%v", q)
	}
	if q := h.queued(wts[second]); q["position"] != float64(2) || q["commit"] != secondCommit {
		t.Fatalf("第二个分支的排队结果不对：%v", q)
	}
	if items := queueItems(h.queueStatus(root)); !sameSet(items, []string{first, second}) {
		t.Fatalf("队列中应为两个分支，实际 %v", items)
	}

	round := h.waitRound(root, 0, roundTimeout)
	assertMerged(t, round, first, second)
	if rejected := stringsOf(round["rejected"]); len(rejected) > 0 {
		t.Fatalf("正常合并时不应有被退回的分支：%v", round)
	}
	if round["number"] != float64(1) || round["mainBefore"] != mainBefore {
		t.Fatalf("轮次记录不对：%v", round)
	}
	mainAfter, _ := round["mainAfter"].(string)
	if mainAfter == "" || mainAfter == mainBefore {
		t.Fatalf("有分支进入 main 时轮次记录中的 main 应前进：%v", round)
	}

	// 队列已空，状态中的 main 位置与本轮结束时的 main 一致。
	st := h.queueStatus(root)
	if items := queueItems(st); len(items) != 0 {
		t.Fatalf("一轮结束后队列应为空：%v", st)
	}
	if st["main"] != mainAfter {
		t.Fatalf("队列状态中的 main 应为 %s，实际 %v", mainAfter, st["main"])
	}

	// 源码仓库（main）指向轮次记录中的提交，工作文件中有这两个文件。
	if got := gitOut(t, src, "rev-parse", "HEAD"); got != mainAfter {
		t.Fatalf("main 应位于 %s，实际 %s", mainAfter, got)
	}
	for _, name := range []string{"alpha.txt", "beta.txt"} {
		if _, err := os.Stat(filepath.Join(src, name)); err != nil {
			t.Fatalf("main 的工作文件应有 %s：%v", name, err)
		}
	}

	// main 上的历史：两个以 eucli-cfd <eucli-cfd@localhost> 身份创建的合并提交，并保留分支的原始提交。
	var merges, own []string
	for _, line := range lines(gitOut(t, src, "log", "--format=%H%x09%P%x09%an%x09%ae%x09%cn%x09%ce", mainAfter)) {
		fields := strings.SplitN(line, "\t", 6)
		if len(fields) != 6 {
			t.Fatalf("意外的 git log 输出：%q", line)
		}
		hash, parents := fields[0], fields[1]
		if strings.Contains(parents, " ") {
			merges = append(merges, hash)
			for _, id := range [][2]string{{fields[2], fields[3]}, {fields[4], fields[5]}} {
				if id[0] != "eucli-cfd" || id[1] != "eucli-cfd@localhost" {
					t.Fatalf("合并提交 %s 的作者与提交者都应为 eucli-cfd <eucli-cfd@localhost>，实际作者 %s <%s>、提交者 %s <%s>",
						hash, fields[2], fields[3], fields[4], fields[5])
				}
			}
			continue
		}
		if hash != mainBefore {
			own = append(own, hash)
		}
	}
	if len(merges) != 2 {
		t.Fatalf("main 上应有两个合并提交，实际 %d 个：%v", len(merges), merges)
	}
	if !sameSet(own, []string{firstCommit, secondCommit}) {
		t.Fatalf("main 上应保留分支的原始提交 %v，实际 %v", []string{firstCommit, secondCommit}, own)
	}

	// 合并提交的说明按 D1 写明轮次与分支。
	var subjects []string
	for _, hash := range merges {
		subjects = append(subjects, gitOut(t, src, "log", "--format=%s", "-1", hash))
	}
	wantSubjects := []string{
		fmt.Sprintf("eucli-cfd 第 %v 轮：合并 %s", round["number"], first),
		fmt.Sprintf("eucli-cfd 第 %v 轮：合并 %s", round["number"], second),
	}
	if !sameSet(subjects, wantSubjects) {
		t.Fatalf("合并提交的说明应为 %v，实际 %v", wantSubjects, subjects)
	}

	// integration 工作树与 main 指向同一提交，且已清理干净。
	integration := integrationWorktree(root)
	if got := gitOut(t, integration, "rev-parse", "HEAD"); got != mainAfter {
		t.Fatalf("integration 应位于 main 的提交 %s，实际 %s", mainAfter, got)
	}
	if got := gitOut(t, integration, "status", "--porcelain"); got != "" {
		t.Fatalf("integration 工作树应干净，实际：%s", got)
	}

	// 两个分支已自动退役：状态中没有它们，工作树已被删除。
	for _, name := range []string{first, second} {
		h.assertRetired(root, name, wts[name])
	}
}

// TestQueueCombination 覆盖组合问题：两个分支各加一个文件，各自自测都通过，但两个文件同时存在时集成测试失败。
// 后排队的那个分支应以“组合失败”退回，先排队的进入 main。
func TestQueueCombination(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("combine", nil)

	first, second := "001-combine/alpha", "001-combine/beta"
	firstWT, secondWT := h.openBranch(root, first), h.openBranch(root, second)
	h.commitFile(firstWT, "x.txt", "x\n")
	h.commitFile(secondWT, "y.txt", "y\n")

	// 各自自测都通过：分别只有 x.txt 或 y.txt。
	h.verify(firstWT)
	h.verify(secondWT)

	h.queued(firstWT)
	h.queued(secondWT)
	round := h.waitRound(root, 0, roundTimeout)

	// 后排队的第二个分支被退回，先排队的进入 main。
	assertMerged(t, round, first)
	reason := assertRejected(t, round, second, "组合", "x.txt", "y.txt")
	t.Logf("组合失败的分支退回原因：%s", reason)

	// 状态中显示该分支最近一次退回结果；被退回的分支仍在登记表中，工作树与改动保留。
	st := h.queueStatus(root)
	if r, ok := branchReason(st["rejections"], second); !ok || !strings.Contains(r, "组合") {
		t.Fatalf("状态中应有 %s 的退回结果：%v", second, st)
	}
	h.assertRegistered(root, second, secondWT)
	if _, err := os.Stat(filepath.Join(secondWT, "y.txt")); err != nil {
		t.Fatalf("被退回的分支工作树应保留它的改动：%v", err)
	}

	// 进入 main 的分支已退役；main 中只有先排队分支的 x.txt。
	h.assertRetired(root, first, firstWT)
	if _, err := os.Stat(filepath.Join(src, "x.txt")); err != nil {
		t.Fatalf("main 中应有先排队分支的 x.txt：%v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "y.txt")); err == nil {
		t.Fatalf("main 中不应有被退回分支的 y.txt")
	}

	// 被退回的分支可以手动退役。
	h.succeeded(root, "branch", "retire", second)
	h.assertRetired(root, second, secondWT)
}

// TestQueueConflict 覆盖叠加冲突：两个分支改同一文件的同一行，各自自测都通过；
// 后排队的那个因冲突被退回（原因里带冲突文件），另一个进入 main。
func TestQueueConflict(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("conflict", map[string]string{"shared.txt": "base\n"})

	first, second := "001-conflict/alpha", "001-conflict/beta"
	firstWT, secondWT := h.openBranch(root, first), h.openBranch(root, second)
	h.commitFile(firstWT, "shared.txt", "alpha\n")
	h.commitFile(secondWT, "shared.txt", "beta\n")
	h.verify(firstWT)
	h.verify(secondWT)

	h.queued(firstWT)
	h.queued(secondWT)
	round := h.waitRound(root, 0, roundTimeout)

	assertMerged(t, round, first)
	reason := assertRejected(t, round, second, "冲突", "shared.txt", first)
	t.Logf("冲突的分支退回原因：%s", reason)

	// main 中是先排队分支的内容；冲突已中止，integration 没有残留的合并状态。
	if got := strings.TrimSpace(readFile(t, filepath.Join(src, "shared.txt"))); got != "alpha" {
		t.Fatalf("main 的 shared.txt 应为先排队分支的内容，实际 %q", got)
	}
	if got := gitOut(t, integrationWorktree(root), "status", "--porcelain"); got != "" {
		t.Fatalf("integration 工作树应干净，实际：%s", got)
	}
	h.assertRetired(root, first, firstWT)

	// 冲突退回后重排优先置顶：新分支 third 先排队，随后 second 变基解冲突重测后重排应排到第 1 位（priority=true）。
	third := "001-conflict/gamma"
	thirdWT := h.openBranch(root, third)
	h.commitFile(thirdWT, "gamma.txt", "gamma\n")
	h.verify(thirdWT)

	gitRun(t, secondWT, "rebase", "trunk", "-X", "ours")
	h.commitFile(secondWT, "shared.txt", "alpha+beta\n")
	h.verify(secondWT)

	if q3 := h.queued(thirdWT); q3["position"] != float64(1) {
		t.Fatalf("普通分支 gamma 先排队应为第 1 位：%v", q3)
	}
	if q2 := h.queued(secondWT); q2["position"] != float64(1) || q2["priority"] != true {
		t.Fatalf("冲突退回后重排的 beta 应优先置顶到第 1 位并标记 priority=true：%v", q2)
	}
	round2 := h.waitRound(root, 1, roundTimeout)
	assertMerged(t, round2, second, third)
	h.assertRetired(root, second, secondWT)
	h.assertRetired(root, third, thirdWT)
}

// TestQueueRetireGuard 覆盖手动退役检查：在合并队列中的分支不能手动退役，并给出原因。
// 服务器用 3 秒的凑批时间，留出“已排队、一轮尚未开始”的时间窗口。
func TestQueueRetireGuard(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("guard", nil)

	name := "001-guard/alpha"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "guard.txt", "guard\n")
	h.verify(wt)
	h.queued(wt)
	if items := queueItems(h.queueStatus(root)); !sameSet(items, []string{name}) {
		t.Fatalf("分支应在队列中：%v", items)
	}

	// 一轮开始前，分支仍在队列中：手动退役应当失败并给出原因，工作树保留。
	reason := h.failedJob(root, "branch", "retire", name)
	if !strings.Contains(reason, "合并队列") || !strings.Contains(reason, name) {
		t.Fatalf("排队中的分支手动退役应失败并说明原因，实际：%s", reason)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("退役失败时工作树应保留：%v", err)
	}
	h.assertRegistered(root, name, wt)

	// 一轮结束后分支已自动退役，队列为空，登记表中没有分支。
	round := h.waitRound(root, 0, roundTimeout)
	assertMerged(t, round, name)
	h.assertRetired(root, name, wt)
	_, st := h.cli(root, "status")
	if got := st["branches"].([]any); len(got) != 0 {
		t.Fatalf("自动退役后应没有分支：%v", st)
	}
	if problems := st["problems"].([]any); len(problems) != 0 {
		t.Fatalf("自动退役后不应有问题：%v", st)
	}
}

// TestQueuePrerequisites 覆盖排队前提：未自测、自测后又提交、工作树有未提交改动的分支都不能排队；
// 同一分支不能重复排队；队列为空时手动执行一轮报错。
func TestQueuePrerequisites(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("prereq", nil)

	name := "001-prereq/alpha"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "prereq.txt", "1\n")

	// 未自测。
	reason := h.failed(wt, "queue", "add")
	if !strings.Contains(reason, "没有自测通过记录") {
		t.Fatalf("未自测的分支排队应失败并说明原因，实际：%s", reason)
	}

	// 自测后又提交。
	h.verify(wt)
	h.commitFile(wt, "prereq.txt", "2\n")
	reason = h.failed(wt, "queue", "add")
	if !strings.Contains(reason, "没有自测通过记录") || !strings.Contains(reason, "最近一次通过的是") {
		t.Fatalf("自测后又提交的分支排队应失败并指出最近一次通过的提交，实际：%s", reason)
	}

	// 有未提交的改动。
	stray := filepath.Join(wt, "stray.txt")
	writeFile(t, stray, "x")
	reason = h.failed(wt, "queue", "add")
	if !strings.Contains(reason, "未提交的改动") {
		t.Fatalf("有未提交改动的分支排队应失败并说明原因，实际：%s", reason)
	}
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}

	// 重新自测后可以排队；同一分支不能重复排队。
	h.verify(wt)
	h.queued(wt)
	reason = h.failed(wt, "queue", "add")
	if !strings.Contains(reason, "已在合并队列中") {
		t.Fatalf("重复排队应失败并说明原因，实际：%s", reason)
	}

	// 一轮结束后队列为空，手动执行一轮报错。
	round := h.waitRound(root, 0, roundTimeout)
	assertMerged(t, round, name)
	reason = h.failed(root, "queue", "run")
	if !strings.Contains(reason, "合并队列为空") {
		t.Fatalf("队列为空时 queue run 应失败并说明原因，实际：%s", reason)
	}
}

// TestQueueTipMoved 覆盖 D3 的轮次开始前筛查：排队后分支末端又有了新提交时，
// 这一轮把该分支退回（原因说明需重新自测后排队），main 不变。
func TestQueueTipMoved(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("tipmoved", nil)
	mainBefore := gitOut(t, src, "rev-parse", "HEAD")

	name := "001-tipmoved/alpha"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "tip.txt", "1\n")
	h.verify(wt)
	h.queued(wt)

	// 排队之后、一轮开始之前，分支上又有新提交（未重新自测）。
	h.commitFile(wt, "tip.txt", "2\n")

	st := h.queueStatus(root)
	before := len(rounds(st))
	round := h.waitRound(root, before, roundTimeout)
	if got := stringsOf(round["merged"]); len(got) > 0 {
		t.Fatalf("末端已变的分支不应进入 main：%v", round)
	}
	assertRejected(t, round, name, "排队后又有新提交", "需重新自测后排队")
	if round["mainAfter"] != mainBefore {
		t.Fatalf("没有分支进入 main 时 main 不应前进（前 %s，后 %v）", mainBefore, round["mainAfter"])
	}
	if got := gitOut(t, src, "rev-parse", "HEAD"); got != mainBefore {
		t.Fatalf("main 应保持在 %s，实际 %s", mainBefore, got)
	}
	if _, err := os.Stat(filepath.Join(src, "tip.txt")); err == nil {
		t.Fatalf("main 中不应有被退回分支的 tip.txt")
	}
	h.assertRegistered(root, name, wt)
}

// TestQueueRunManual 覆盖手动执行一轮（D22）：队列为空时报错；排队后立即执行一轮，
// 作业成功、分支进入 main 并自动退役。
func TestQueueRunManual(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("runmanual", nil)

	name := "001-runmanual/alpha"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "manual.txt", "manual\n")
	h.verify(wt)

	// 队列为空时手动执行一轮报错。
	reason := h.failed(root, "queue", "run")
	if !strings.Contains(reason, "合并队列为空") {
		t.Fatalf("队列为空时 queue run 应失败并说明原因，实际：%s", reason)
	}

	h.queued(wt)
	h.succeeded(root, "queue", "run")

	round := h.waitRound(root, 0, roundTimeout)
	assertMerged(t, round, name)
	h.assertRetired(root, name, wt)
	if _, err := os.Stat(filepath.Join(src, "manual.txt")); err != nil {
		t.Fatalf("main 中应有手动执行那一轮合并的 manual.txt：%v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return string(b)
}
