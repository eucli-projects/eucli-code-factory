package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	branch "eucli-code-factory/internal/branch/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	space "eucli-code-factory/internal/space/domain"
)

func runRound(t *testing.T, f *fixture) RoundSummary {
	t.Helper()
	res, err := f.svc.RunRound(context.Background(), spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Idle || res.Round == nil {
		t.Fatalf("应执行一轮：%+v", res)
	}
	return *res.Round
}

func rejectedReason(t *testing.T, s RoundSummary, name string) string {
	t.Helper()
	for _, r := range s.Rejected {
		if r.Branch == name {
			return r.Reason
		}
	}
	t.Fatalf("分支 %s 应被退回：%+v", name, s.Rejected)
	return ""
}

// checkAdvanced 检查 main 快进到了测试通过的提交，integration 已重置到新的 main，
// 新的 main 恰好包含 want 中的分支提交。
func checkAdvanced(t *testing.T, f *fixture, s RoundSummary, want ...string) {
	t.Helper()
	main := f.mainCommit()
	if s.MainBefore != f.main0 || s.MainAfter != main || main == f.main0 {
		t.Fatalf("main 应从 %s 前进：摘要 %+v，实际 main %s", f.main0, s, main)
	}
	if !slices.Contains(f.tester.tested, main) {
		t.Fatalf("main 应快进到测试过的提交 %v 之一，实际 %s", f.tester.tested, main)
	}
	if f.integrationHead() != main {
		t.Fatalf("integration 应重置到新的 main：%s ≠ %s", f.integrationHead(), main)
	}
	if got := f.git.contents[main]; len(got) != len(want)+1 {
		t.Fatalf("main 应包含 %d 个分支提交：%v", len(want), got)
	}
	for _, c := range want {
		if !f.git.includes(main, c) {
			t.Fatalf("main 应包含 %s", c)
		}
	}
	if f.queue(t).Main() != main {
		t.Fatal("合并队列应记录新的 main")
	}
}

func TestRoundIdle(t *testing.T) {
	f := newFixture(t)
	res, err := f.svc.RunRound(context.Background(), spaceID)
	if err != nil || !res.Idle || res.Round != nil {
		t.Fatalf("空队列应返回没有可处理的分支：%+v，%v", res, err)
	}
	if len(f.queue(t).Rounds()) != 0 || len(f.tester.tested) != 0 {
		t.Fatal("空队列不应测试，也不应写轮次记录")
	}
}

func TestRoundAllPass(t *testing.T) {
	f := newFixture(t)
	a, b := f.addBranch("012-a/x"), f.addBranch("013-b/y")
	f.enqueue(t, "012-a/x", "013-b/y")

	s := runRound(t, f)
	if s.Number != 1 || strings.Join(s.Merged, ",") != "012-a/x,013-b/y" || len(s.Rejected) != 0 ||
		len(s.RetireFailures) != 0 || s.DurationMs <= 0 {
		t.Fatalf("本轮摘要不对：%+v", s)
	}
	checkAdvanced(t, f, s, a, b)
	if len(f.tester.tested) != 1 {
		t.Fatalf("整批通过时只需测试一次：%d", len(f.tester.tested))
	}
	if strings.Join(f.branches.retired, ",") != "012-a/x,013-b/y" {
		t.Fatalf("进入 main 的分支应退役：%v", f.branches.retired)
	}
	if f.git.messages[0] != "eucli-cfd 第 1 轮：合并 012-a/x" {
		t.Fatalf("合并提交说明不对：%v", f.git.messages)
	}

	c := f.tester.contexts[0]
	integration := space.IntegrationCell()
	if c.Worktree != f.sp.Layout.Worktree(integration) || c.Runtime != f.sp.Layout.Runtime(integration) ||
		c.Suffix != "integration" || c.PortBase != 20010 || c.PortCount != 2 || c.Shared != f.sp.Layout.Shared() {
		t.Fatalf("集成测试的注入信息不对：%+v", c)
	}

	q := f.queue(t)
	rounds := q.Rounds()
	if len(q.Items()) != 0 || len(rounds) != 1 || rounds[0].MainAfter != f.mainCommit() || !rounds[0].End.After(rounds[0].Start) {
		t.Fatalf("轮次记录不对：%+v", q.State())
	}
	if q.NextRound() != 2 {
		t.Fatal("下一轮应为第 2 轮")
	}
}

func TestRoundLocatesBadBranch(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.addBranch("012-a/x"), f.addBranch("013-b/y"), f.addBranch("015-c/z")
	f.tester.bad[b] = true
	f.enqueue(t, "012-a/x", "013-b/y", "015-c/z")

	s := runRound(t, f)
	if strings.Join(s.Merged, ",") != "012-a/x,015-c/z" || len(s.Rejected) != 1 {
		t.Fatalf("有问题的分支应被退回，其余进入 main：%+v", s)
	}
	reason := rejectedReason(t, s, "013-b/y")
	if !strings.Contains(reason, mergequeue.CauseAlone.Describe()) || !strings.Contains(reason, "有问题") ||
		!strings.Contains(reason, "日志") {
		t.Fatalf("退回原因应附单独测试的失败原因：%s", reason)
	}
	checkAdvanced(t, f, s, a, c)
	if strings.Join(f.branches.retired, ",") != "012-a/x,015-c/z" {
		t.Fatalf("只有进入 main 的分支退役：%v", f.branches.retired)
	}
	name, _ := branch.ParseName("013-b/y")
	if rj, ok := f.queue(t).LastRejection(name); !ok || rj.Round != 1 {
		t.Fatalf("应记录最近一次退回结果：%+v", rj)
	}
}

func TestRoundCombinationFailure(t *testing.T) {
	f := newFixture(t)
	a, b := f.addBranch("012-a/x"), f.addBranch("013-b/y")
	f.tester.badPairs = [][2]string{{a, b}}
	f.enqueue(t, "012-a/x", "013-b/y")

	s := runRound(t, f)
	if strings.Join(s.Merged, ",") != "012-a/x" {
		t.Fatalf("组合失败时先叠加的分支进入 main：%+v", s)
	}
	reason := rejectedReason(t, s, "013-b/y")
	if !strings.Contains(reason, mergequeue.CauseCombination.Describe()) || !strings.Contains(reason, "在 012-a/x 之后加入") ||
		!strings.Contains(reason, "组合后有问题") {
		t.Fatalf("退回原因应附逐个叠加时的失败原因：%s", reason)
	}
	checkAdvanced(t, f, s, a)
}

func TestRoundConflict(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.addBranch("012-a/x"), f.addBranch("013-b/y"), f.addBranch("015-c/z")
	f.git.conflicts[c] = a
	f.enqueue(t, "012-a/x", "013-b/y", "015-c/z")

	s := runRound(t, f)
	if strings.Join(s.Merged, ",") != "012-a/x,013-b/y" || len(s.Rejected) != 1 {
		t.Fatalf("冲突的分支应被退回，其余照常：%+v", s)
	}
	if reason := rejectedReason(t, s, "015-c/z"); !strings.Contains(reason, "冲突") || !strings.Contains(reason, "shared.go") {
		t.Fatalf("退回原因应写明冲突文件：%s", reason)
	}
	checkAdvanced(t, f, s, a, b)
}

func TestRoundRejectsMovedOrMissingBranch(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.addBranch("013-b/y")
	f.addBranch("015-c/z")
	f.enqueue(t, "012-a/x", "013-b/y", "015-c/z")
	f.git.refs["refs/heads/012-a/x"] = commitOf("newer")
	delete(f.git.refs, "refs/heads/013-b/y")

	s := runRound(t, f)
	if reason := rejectedReason(t, s, "012-a/x"); !strings.Contains(reason, "排队后又有新提交") {
		t.Fatalf("排队后有新提交的分支应被退回：%s", reason)
	}
	if reason := rejectedReason(t, s, "013-b/y"); !strings.Contains(reason, "分支已不存在") {
		t.Fatalf("已不存在的分支应被退回：%s", reason)
	}
	if strings.Join(s.Merged, ",") != "015-c/z" || s.Rejected[0].Branch != "012-a/x" {
		t.Fatalf("其余分支照常进入 main，退回按排队先后排列：%+v", s)
	}
}

func TestRoundNoMergeWhenAllRejected(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.manifests.err = errors.New("适配器清单不合法：缺少 app-name")
	f.enqueue(t, "012-a/x")

	s := runRound(t, f)
	if len(s.Merged) != 0 || s.MainAfter != f.main0 || f.mainCommit() != f.main0 {
		t.Fatalf("没有分支进入时 main 不动：%+v", s)
	}
	if reason := rejectedReason(t, s, "012-a/x"); !strings.Contains(reason, "缺少 app-name") {
		t.Fatalf("清单不合法应视为不通过：%s", reason)
	}
	if f.integrationHead() != f.main0 || len(f.branches.retired) != 0 {
		t.Fatal("integration 应重置到 main，且没有分支退役")
	}
	if len(f.queue(t).Rounds()) != 1 {
		t.Fatal("应写入轮次记录")
	}
}

func TestRoundRejectsBranchWithoutChanges(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.git.refs["refs/heads/012-a/x"], f.branches.queueable["012-a/x"] = f.main0, f.main0
	f.enqueue(t, "012-a/x")

	s := runRound(t, f)
	if reason := rejectedReason(t, s, "012-a/x"); !strings.Contains(reason, "没有任何改动") {
		t.Fatalf("没有带来改动的分支应被退回：%s", reason)
	}
	if len(f.tester.tested) != 0 || f.mainCommit() != f.main0 {
		t.Fatal("没有候选分支时不应测试，main 不动")
	}
}

func TestRoundFailsWhenMainMoved(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	moved := commitOf("elsewhere")
	f.git.refs[f.git.mainRef], f.git.contents[moved] = moved, []string{moved}

	_, err := f.svc.RunRound(context.Background(), spaceID)
	var mm *mergequeue.MainMovedError
	if !errors.As(err, &mm) {
		t.Fatalf("main 被其他途径移动时整轮失败，实际：%v", err)
	}
	q := f.queue(t)
	if len(q.Rounds()) != 0 || len(q.Items()) != 1 || len(f.tester.tested) != 0 {
		t.Fatalf("整轮失败时不写记录、队列不变、不测试：%+v", q.State())
	}
}

func TestRoundFailsWhenMainMovesDuringRound(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	moved := commitOf("elsewhere")
	f.tester.during = func() { f.git.refs[f.git.mainRef], f.git.contents[moved] = moved, []string{moved} }

	if _, err := f.svc.RunRound(context.Background(), spaceID); err == nil || !strings.Contains(err.Error(), "main 被其他途径移动") {
		t.Fatalf("快进前发现 main 被移动时整轮失败，实际：%v", err)
	}
	if f.mainCommit() != moved || len(f.queue(t).Rounds()) != 0 || len(f.branches.retired) != 0 {
		t.Fatal("不应快进、退役或写记录")
	}
}

func TestRoundFailsWhenIntegrationOffBranch(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	f.git.branchOf[f.sp.Layout.Worktree(space.IntegrationCell())] = "other"

	if _, err := f.svc.RunRound(context.Background(), spaceID); err == nil || !strings.Contains(err.Error(), "应在分支 integration 上") {
		t.Fatalf("integration 工作树不在 integration 分支上时整轮失败，实际：%v", err)
	}
	if len(f.queue(t).Rounds()) != 0 {
		t.Fatal("整轮失败时不写记录")
	}
}

func TestRoundRecordsRetireFailure(t *testing.T) {
	f := newFixture(t)
	a, b := f.addBranch("012-a/x"), f.addBranch("013-b/y")
	f.branches.retireErr["012-a/x"] = errors.New("工作树被占用")
	f.enqueue(t, "012-a/x", "013-b/y")

	s := runRound(t, f)
	if len(s.RetireFailures) != 1 || s.RetireFailures[0].Branch != "012-a/x" ||
		!strings.Contains(s.RetireFailures[0].Reason, "工作树被占用") {
		t.Fatalf("退役失败应记入本轮：%+v", s)
	}
	checkAdvanced(t, f, s, a, b)
	if r := f.queue(t).Rounds()[0]; len(r.RetireFailures) != 1 || len(r.Merged) != 2 {
		t.Fatalf("轮次记录应包含退役失败：%+v", r)
	}
}

func TestRoundInterrupted(t *testing.T) {
	f := newFixture(t)
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	ctx, cancel := context.WithCancel(context.Background())
	f.tester.during = cancel

	if _, err := f.svc.RunRound(ctx, spaceID); !errors.Is(err, context.Canceled) {
		t.Fatalf("被中断时整轮失败，不当作测试不通过，实际：%v", err)
	}
	if q := f.queue(t); len(q.Rounds()) != 0 || len(q.Items()) != 1 {
		t.Fatal("被中断时不写记录、队列不变")
	}
}

func TestRoundConflictContextAndPriorityRequeue(t *testing.T) {
	f := newFixture(t)
	a := f.addBranch("012-a/a")
	b := f.addBranch("012-a/b")
	f.git.conflicts[b] = a
	f.enqueue(t, "012-a/a")
	f.enqueue(t, "012-a/b")

	res, err := f.svc.RunRound(context.Background(), spaceID)
	if err != nil {
		t.Fatal(err)
	}
	checkAdvanced(t, f, *res.Round, a)
	if len(res.Round.Rejected) != 1 || res.Round.Rejected[0].Branch != "012-a/b" {
		t.Fatalf("b 应因冲突被退回：%+v", res.Round.Rejected)
	}
	reason := res.Round.Rejected[0].Reason
	if !strings.Contains(reason, "012-a/a") || !strings.Contains(reason, shortCommit(a)) || !strings.Contains(reason, shortCommit(f.main0)) {
		t.Fatalf("冲突退回原因应说明与 main 及先叠加的分支及提交号，实际：%s", reason)
	}

	// 新分支 c 先排队，随后冲突退回的 b 重新排队应优先置顶到第 1 位。
	f.addBranch("012-a/c")
	qc, err := f.svc.Enqueue(context.Background(), spaceID, "012-a/c")
	if err != nil {
		t.Fatal(err)
	}
	qb, err := f.svc.Enqueue(context.Background(), spaceID, "012-a/b")
	if err != nil {
		t.Fatal(err)
	}
	if qc.Position != 1 || qc.Priority || qb.Position != 1 || !qb.Priority {
		t.Fatalf("冲突退回重排的 b 应优先置顶：c=%+v，b=%+v", qc, qb)
	}
	st, err := f.svc.Status(spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 2 || st.Items[0].Branch != "012-a/b" || !st.Items[0].Priority || st.Items[1].Branch != "012-a/c" {
		t.Fatalf("队列状态顺序不对：%+v", st.Items)
	}
	if len(st.Rejections) != 1 || !st.Rejections[0].Conflict {
		t.Fatalf("退回状态应标记 conflict=true：%+v", st.Rejections)
	}
}
