package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	branch "eucli-code-factory/internal/branch/domain"
	space "eucli-code-factory/internal/space/domain"
)

func TestEnqueue(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.addBranch("012-a/x")
	f.addBranch("013-b/y")

	got, err := f.svc.Enqueue(ctx, spaceID, "012-a/x")
	if err != nil || got != (Queued{Branch: "012-a/x", Commit: a, Position: 1}) {
		t.Fatalf("排队结果不对：%+v，%v", got, err)
	}
	if got, err := f.svc.Enqueue(ctx, spaceID, "013-b/y"); err != nil || got.Position != 2 {
		t.Fatalf("第二个分支应排在第 2 位：%+v，%v", got, err)
	}
	if _, err := f.svc.Enqueue(ctx, spaceID, "012-a/x"); err == nil || !strings.Contains(err.Error(), "不能重复排队") {
		t.Fatalf("同一分支不能重复排队，实际：%v", err)
	}
	items := f.queue(t).Items()
	if len(items) != 2 || items[0].Commit != a || items[0].Time.IsZero() {
		t.Fatalf("队列内容不对：%+v", items)
	}
}

func TestEnqueueRejected(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.addBranch("012-a/x")
	f.branches.refuse["012-a/x"] = errors.New("当前提交没有自测通过记录")
	if _, err := f.svc.Enqueue(ctx, spaceID, "012-a/x"); err == nil ||
		!strings.Contains(err.Error(), "不能排队") || !strings.Contains(err.Error(), "自测通过记录") {
		t.Fatalf("分支检查不通过时应拒绝排队，实际：%v", err)
	}
	if _, err := f.svc.Enqueue(ctx, spaceID, "015-c/z"); err == nil || !strings.Contains(err.Error(), "未登记") {
		t.Fatalf("未登记的分支应拒绝排队，实际：%v", err)
	}
	if _, err := f.svc.Enqueue(ctx, spaceID, "bad name"); err == nil {
		t.Fatal("不合法的分支名应拒绝排队")
	}
	if n := len(f.queue(t).Items()); n != 0 {
		t.Fatalf("拒绝排队时不应写入队列，实际有 %d 项", n)
	}
}

func TestRetireGuard(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	guard := RetireGuard{Spaces: f.spaces, Queues: f.queues}
	name, _ := branch.ParseName("012-a/x")

	if err := guard.CheckRetire(ctx, spaceID, name); err == nil || !strings.Contains(err.Error(), "不能手动退役") {
		t.Fatalf("在合并队列中的分支不能手动退役，实际：%v", err)
	}
	if _, err := f.svc.RunRound(ctx, spaceID); err != nil {
		t.Fatal(err)
	}
	if len(f.branches.retired) != 1 || !f.branches.retiredInQ[0] {
		t.Fatalf("一轮中的自动退役应在分支仍在队列中时完成：%v，%v", f.branches.retired, f.branches.retiredInQ)
	}
	if err := guard.CheckRetire(ctx, spaceID, name); err != nil {
		t.Fatalf("本轮结束后分支已移出队列，不应再阻止退役：%v", err)
	}
}

func TestStatus(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.addBranch("012-a/x")
	bad := f.addBranch("013-b/y")
	f.tester.bad[bad] = true
	f.enqueue(t, "012-a/x", "013-b/y")
	if _, err := f.svc.RunRound(ctx, spaceID); err != nil {
		t.Fatal(err)
	}
	f.addBranch("015-c/z")
	f.enqueue(t, "015-c/z")

	st, err := f.svc.Status(spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Main != f.mainCommit() || len(st.Items) != 1 || st.Items[0].Branch != "015-c/z" {
		t.Fatalf("main 与排队项不对：%+v", st)
	}
	if len(st.Rounds) != 1 || st.Rounds[0].Number != 1 || len(st.Rounds[0].Merged) != 1 {
		t.Fatalf("轮次记录不对：%+v", st.Rounds)
	}
	if len(st.Rejections) != 1 || st.Rejections[0].Branch != "013-b/y" || st.Rejections[0].Round != 1 ||
		!strings.Contains(st.Rejections[0].Reason, "单独测试失败") {
		t.Fatalf("最近一次退回结果不对：%+v", st.Rejections)
	}
}

func TestStatusShowsRecentRounds(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for i := range StatusRounds + 2 {
		name := "012-a/x" + strings.Repeat("y", i)
		f.addBranch(name)
		f.enqueue(t, name)
		if _, err := f.svc.RunRound(ctx, spaceID); err != nil {
			t.Fatal(err)
		}
	}
	st, err := f.svc.Status(spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Rounds) != StatusRounds || st.Rounds[0].Number != 3 || st.Rounds[StatusRounds-1].Number != StatusRounds+2 {
		t.Fatalf("应只显示最近 %d 轮，按轮次号递增：%+v", StatusRounds, st.Rounds)
	}
	if st.Main != f.mainCommit() || len(st.Items) != 0 || len(st.Rejections) != 0 {
		t.Fatalf("状态不对：%+v", st)
	}
}

func TestStatusUnknownSpace(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Status(space.ID("ffffffffffffffff")); err == nil {
		t.Fatal("未登记的开发空间应报错")
	}
}

func TestPending(t *testing.T) {
	f := newFixture(t)
	if pending, err := f.svc.Pending(spaceID); err != nil || pending {
		t.Fatalf("空队列应无排队分支：%v，%v", pending, err)
	}
	f.addBranch("012-a/x")
	f.enqueue(t, "012-a/x")
	if pending, err := f.svc.Pending(spaceID); err != nil || !pending {
		t.Fatalf("排队后应有排队分支：%v，%v", pending, err)
	}
	if _, err := f.svc.Pending(space.ID("ffffffffffffffff")); err == nil {
		t.Fatal("未登记的开发空间应报错")
	}
}
