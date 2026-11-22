package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

func commit(c byte) string { return strings.Repeat(string(c), 40) }

var t0 = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

func name(t *testing.T, s string) branch.Name {
	t.Helper()
	return names(t, s)[0]
}

func newQueue(t *testing.T, main string) *Queue {
	t.Helper()
	q, err := NewQueue(main)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func enqueue(t *testing.T, q *Queue, raw string, c byte) {
	t.Helper()
	if _, err := q.Enqueue(Item{Branch: name(t, raw), Commit: commit(c), Time: t0}); err != nil {
		t.Fatal(err)
	}
}

func TestEnqueue(t *testing.T) {
	if _, err := NewQueue("abc"); err == nil {
		t.Fatal("main 提交号不合法时应报错")
	}
	q := newQueue(t, commit('0'))
	enqueue(t, q, "001-demo/b", 'b')
	enqueue(t, q, "001-demo/a", 'a')
	if got := q.Items(); len(got) != 2 || got[0].Branch.Topic() != "b" || got[1].Branch.Topic() != "a" {
		t.Fatalf("应按排队先后保存：%+v", got)
	}
	if _, err := q.Enqueue(Item{Branch: name(t, "001-demo/b"), Commit: commit('c'), Time: t0}); err == nil ||
		!strings.Contains(err.Error(), "重复排队") {
		t.Fatalf("重复排队应报错，实际：%v", err)
	}
	if _, err := q.Enqueue(Item{Branch: name(t, "001-demo/c"), Commit: "abc", Time: t0}); err == nil {
		t.Fatal("提交号不合法时应报错")
	}
	if _, err := q.Enqueue(Item{Branch: name(t, "001-demo/c"), Commit: commit('c')}); err == nil {
		t.Fatal("缺少排队时间时应报错")
	}
	if it, ok := q.Item(name(t, "001-demo/a")); !ok || it.Commit != commit('a') {
		t.Fatalf("查询排队项不对：%+v", it)
	}
}

func TestEnqueueConflictPriority(t *testing.T) {
	q := newQueue(t, commit('0'))
	enqueue(t, q, "001-demo/a", 'a')
	enqueue(t, q, "001-demo/b", 'b')
	enqueue(t, q, "001-demo/c", 'c')
	r1 := Round{
		Number: 1, Start: t0, End: t0.Add(time.Minute), MainBefore: commit('0'), MainAfter: commit('1'),
		Merged: names(t, "001-demo/a"),
		Rejected: []BranchReason{
			{Branch: name(t, "001-demo/b"), Reason: "冲突", Conflict: true},
			{Branch: name(t, "001-demo/c"), Reason: "测试失败", Conflict: false},
		},
	}
	if err := q.RecordRound(r1); err != nil {
		t.Fatal(err)
	}

	// 普通新分支 d 先排队，非冲突退回分支 c 再排队；随后冲突退回分支 b 重排应自动置顶到第 1 位。
	if pos, err := q.Enqueue(Item{Branch: name(t, "001-demo/d"), Commit: commit('d'), Time: t0}); err != nil || pos != 1 {
		t.Fatalf("d 应排第 1：%d、%v", pos, err)
	}
	if pos, err := q.Enqueue(Item{Branch: name(t, "001-demo/c"), Commit: commit('c'), Time: t0}); err != nil || pos != 2 {
		t.Fatalf("非冲突退回的 c 应排第 2：%d、%v", pos, err)
	}
	if pos, err := q.Enqueue(Item{Branch: name(t, "001-demo/b"), Commit: commit('b'), Time: t0}); err != nil || pos != 1 {
		t.Fatalf("冲突退回重排的 b 应优先置顶到第 1 位：%d、%v", pos, err)
	}
	got := q.Items()
	if len(got) != 3 || got[0].Branch.Topic() != "b" || !got[0].Priority || got[1].Branch.Topic() != "d" || got[2].Branch.Topic() != "c" {
		t.Fatalf("队列顺序不对：%+v", got)
	}
}

func TestCheckMain(t *testing.T) {
	q := newQueue(t, commit('0'))
	if err := q.CheckMain(commit('0')); err != nil {
		t.Fatal(err)
	}
	err := q.CheckMain(commit('9'))
	var moved *MainMovedError
	if !errors.As(err, &moved) || moved.Recorded != commit('0') || moved.Actual != commit('9') {
		t.Fatalf("main 被移动时应返回 *MainMovedError，实际：%v", err)
	}
	if !strings.Contains(err.Error(), "被其他途径移动") {
		t.Fatalf("错误信息应说明 main 被其他途径移动：%v", err)
	}
}

func round(t *testing.T, n int, before, after string, merged []string, rejected ...string) Round {
	t.Helper()
	r := Round{Number: n, Start: t0, End: t0.Add(time.Minute), MainBefore: before, MainAfter: after,
		Merged: names(t, merged...)}
	for _, s := range rejected {
		r.Rejected = append(r.Rejected, BranchReason{Branch: name(t, s), Reason: "集成测试失败"})
	}
	return r
}

func TestRecordRound(t *testing.T) {
	q := newQueue(t, commit('0'))
	enqueue(t, q, "001-demo/a", 'a')
	enqueue(t, q, "001-demo/b", 'b')
	enqueue(t, q, "001-demo/c", 'c')

	bad := []struct {
		name string
		r    Round
		want string
	}{
		{"轮次号不对", round(t, 2, commit('0'), commit('1'), []string{"001-demo/a"}), "下一轮应为第 1 轮"},
		{"main 前提交号不符", round(t, 1, commit('9'), commit('1'), []string{"001-demo/a"}), "不符"},
		{"分支不在队列", round(t, 1, commit('0'), commit('1'), []string{"001-demo/z"}), "不在合并队列中"},
		{"分支出现两次", round(t, 1, commit('0'), commit('1'), []string{"001-demo/a"}, "001-demo/a"), "出现多次"},
		{"有分支进入但 main 未前进", round(t, 1, commit('0'), commit('0'), []string{"001-demo/a"}), "main 应当"},
		{"没有处理任何分支", round(t, 1, commit('0'), commit('0'), nil), "至少处理一个分支"},
		{"退役失败的分支未进入 main", func() Round {
			r := round(t, 1, commit('0'), commit('1'), []string{"001-demo/a"}, "001-demo/b")
			r.RetireFailures = []BranchReason{{Branch: name(t, "001-demo/b"), Reason: "x"}}
			return r
		}(), "不在进入 main 的分支中"},
	}
	for _, c := range bad {
		if err := q.RecordRound(c.r); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：应报错含 %q，实际：%v", c.name, c.want, err)
		}
	}
	if len(q.Items()) != 3 || q.Main() != commit('0') || len(q.Rounds()) != 0 {
		t.Fatal("写入失败时不应改变队列")
	}

	r1 := round(t, 1, commit('0'), commit('1'), []string{"001-demo/a"}, "001-demo/b")
	r1.RetireFailures = []BranchReason{{Branch: name(t, "001-demo/a"), Reason: "删除工作树失败"}}
	if err := q.RecordRound(r1); err != nil {
		t.Fatal(err)
	}
	if got := q.Items(); len(got) != 1 || got[0].Branch.Topic() != "c" {
		t.Fatalf("处理过的分支应移出队列：%+v", got)
	}
	if q.Main() != commit('1') || q.NextRound() != 2 {
		t.Fatalf("main 应前进到 main 后提交号：%s，下一轮 %d", q.Main(), q.NextRound())
	}
	rj, ok := q.LastRejection(name(t, "001-demo/b"))
	if !ok || rj.Round != 1 || rj.Reason != "集成测试失败" || !rj.Time.Equal(r1.End) {
		t.Fatalf("应记录 b 的退回结果：%+v", rj)
	}
	if got := q.Rounds(); len(got) != 1 || !reflect.DeepEqual(got[0], r1) || got[0].Duration() != time.Minute {
		t.Fatalf("轮次记录不对：%+v", got)
	}

	enqueue(t, q, "001-demo/b", 'd')
	if err := q.RecordRound(round(t, 2, commit('1'), commit('2'), []string{"001-demo/b"})); err != nil {
		t.Fatal(err)
	}
	if _, ok := q.LastRejection(name(t, "001-demo/b")); ok {
		t.Fatal("进入 main 后应清除退回结果")
	}
	if err := q.RecordRound(round(t, 3, commit('2'), commit('2'), nil, "001-demo/c")); err != nil {
		t.Fatal(err)
	}
	if rj, ok := q.LastRejection(name(t, "001-demo/c")); !ok || rj.Round != 3 {
		t.Fatalf("应记录 c 在第 3 轮的退回结果：%+v", rj)
	}
}

// fill 写入 n 轮，每轮一个分支被退回，返回队列。
func fill(t *testing.T, n int) *Queue {
	t.Helper()
	q := newQueue(t, commit('0'))
	for i := 1; i <= n; i++ {
		enqueue(t, q, "001-demo/x", 'a')
		if err := q.RecordRound(round(t, i, commit('0'), commit('0'), nil, "001-demo/x")); err != nil {
			t.Fatal(err)
		}
	}
	return q
}

func TestRoundsKeepLatest(t *testing.T) {
	q := fill(t, MaxRounds+5)
	rounds := q.Rounds()
	if len(rounds) != MaxRounds || rounds[0].Number != 6 || rounds[MaxRounds-1].Number != MaxRounds+5 {
		t.Fatalf("应只保留最近 %d 轮：共 %d 轮，%d–%d", MaxRounds, len(rounds), rounds[0].Number, rounds[len(rounds)-1].Number)
	}
	if q.NextRound() != MaxRounds+6 {
		t.Fatalf("下一轮应为 %d，实际 %d", MaxRounds+6, q.NextRound())
	}
}

func sampleQueue(t *testing.T) *Queue {
	t.Helper()
	q := newQueue(t, commit('0'))
	enqueue(t, q, "001-demo/a", 'a')
	enqueue(t, q, "001-demo/b", 'b')
	enqueue(t, q, "002-other/c", 'c')
	r1 := round(t, 1, commit('0'), commit('1'), []string{"001-demo/a"}, "001-demo/b")
	r1.RetireFailures = []BranchReason{{Branch: name(t, "001-demo/a"), Reason: "删除工作树失败"}}
	if err := q.RecordRound(r1); err != nil {
		t.Fatal(err)
	}
	if err := q.RecordRound(round(t, 2, commit('1'), commit('2'), []string{"002-other/c"})); err != nil {
		t.Fatal(err)
	}
	enqueue(t, q, "001-demo/b", 'e')
	return q
}

func TestStateRoundTrip(t *testing.T) {
	q := sampleQueue(t)
	got, err := RestoreQueue(q.State())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.State(), q.State()) {
		t.Fatalf("恢复后不一致：\n%+v\n%+v", got.State(), q.State())
	}
	if _, ok := got.LastRejection(name(t, "001-demo/b")); !ok {
		t.Fatal("恢复后应保留退回结果")
	}
}

func TestRestoreDetectsCorruption(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(s *QueueState)
		want   string
	}{
		{"main 提交号不合法", func(s *QueueState) { s.Main = "abc" }, "main 的提交号"},
		{"重复排队", func(s *QueueState) { s.Items = append(s.Items, s.Items[0]) }, "重复排队"},
		{"排队提交号不合法", func(s *QueueState) { s.Items[0].Commit = commit('A') }, "提交号"},
		{"分支名不合法", func(s *QueueState) { s.Items[0].Branch = "bad" }, "分支名"},
		{"轮次号不连续", func(s *QueueState) { s.Rounds[1].Number = 3 }, "应为第 2 轮"},
		{"main 前后不衔接", func(s *QueueState) { s.Rounds[1].MainBefore = commit('9') }, "不一致"},
		{"main 与最后一轮不符", func(s *QueueState) { s.Main = commit('9') }, "不一致"},
		{"轮次记录不合法", func(s *QueueState) { s.Rounds[0].Rejected[0].Reason = " " }, "缺少原因"},
		{"退回结果指向不存在的轮次", func(s *QueueState) { s.Rejections[0].Round = 7 }, "超出已有轮次"},
		{"退回结果重复", func(s *QueueState) { s.Rejections = append(s.Rejections, s.Rejections[0]) }, "多条退回结果"},
		{"轮次超过上限", func(s *QueueState) { *s = fill(t, MaxRounds).State(); s.Rounds = append(s.Rounds, s.Rounds[0]) }, "超过保留上限"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sampleQueue(t).State()
			c.mutate(&s)
			_, err := RestoreQueue(s)
			if err == nil || !strings.Contains(err.Error(), "合并队列状态损坏") || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("应报告损坏并含 %q，实际：%v", c.want, err)
			}
		})
	}
}
