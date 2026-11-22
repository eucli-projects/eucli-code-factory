package domain

import (
	"errors"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)

func TestNewID(t *testing.T) {
	if id := NewID([IDBytes]byte{0xde, 0xad, 0xbe, 0xef, 0x00, 0x01}); id != "j-deadbeef0001" {
		t.Fatalf("NewID = %s", id)
	}
}

func TestLifecycle(t *testing.T) {
	j := New("j-1", KindVerify, "0123456789abcdef", "012-a/x", t0)
	if j.State != StateQueued {
		t.Fatalf("新作业应为排队中，实际：%s", j.State)
	}
	if err := j.Succeed(t0, nil); err == nil {
		t.Error("排队中的作业不能直接成功")
	}
	if err := j.Start(t0); err != nil {
		t.Fatal(err)
	}
	if err := j.Start(t0); err == nil {
		t.Error("运行中的作业不能再次开始")
	}
	if err := j.Succeed(t0.Add(time.Minute), []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	if !j.Done() || j.Finished != t0.Add(time.Minute) || string(j.Result) != `{"ok":true}` {
		t.Errorf("作业应已结束：%+v", j)
	}
	if err := j.Fail(t0, "迟到的失败"); err == nil {
		t.Error("已结束的作业不能再标记为失败")
	}
}

func TestFailRequiresReason(t *testing.T) {
	j := New("j-1", KindInit, "", "E:/x", t0)
	if err := j.Fail(t0, " "); err == nil {
		t.Error("没有原因的失败应被拒绝")
	}
	if err := j.Fail(t0, "服务器重启，作业中断"); err != nil {
		t.Errorf("排队中的作业可以直接失败：%v", err)
	}
}

func TestAdmit(t *testing.T) {
	space := "0123456789abcdef"
	running := New("j-1", KindVerify, space, "012-a/x", t0)
	running.State = StateRunning
	finished := New("j-2", KindVerify, space, "012-a/y", t0)
	finished.State = StateSucceeded
	active := []Job{running, finished}

	if err := Admit(New("j-3", KindVerify, space, "012-a/x", t0), active); err == nil {
		t.Error("同一分支同时只允许一个自测")
	}
	if err := Admit(New("j-4", KindVerify, space, "012-a/y", t0), active); err != nil {
		t.Errorf("已结束的作业不应阻挡新作业：%v", err)
	}
	if err := Admit(New("j-5", KindVerify, space, "012-a/z", t0), active); err != nil {
		t.Errorf("不同分支的自测可以并行：%v", err)
	}
	if err := Admit(New("j-6", KindVerify, "fedcba9876543210", "012-a/x", t0), active); err != nil {
		t.Errorf("不同开发空间互不影响：%v", err)
	}
	if err := Admit(New("j-9", KindRetire, space, "012-a/x", t0), active); err == nil {
		t.Error("分支正在自测时不能退役")
	}

	initA := New("j-7", KindInit, "", "E:/spaces/my-app-dev-space", t0)
	if err := Admit(New("j-8", KindInit, "", "E:/spaces/my-app-dev-space", t0), []Job{initA}); err == nil {
		t.Error("同一目标路径同时只允许一个创建作业")
	}
}

func TestAdmitRound(t *testing.T) {
	space, other := "0123456789abcdef", "fedcba9876543210"
	round := New("j-1", KindRound, space, "", t0)
	round.State = StateRunning
	active := []Job{round}

	if err := Admit(New("j-2", KindRound, space, "", t0), active); err == nil {
		t.Error("同一开发空间同时只允许一个 round 作业")
	}
	if err := Admit(New("j-3", KindRound, other, "", t0), active); err != nil {
		t.Errorf("不同开发空间的 round 作业可以并行：%v", err)
	}
	for _, kind := range []Kind{KindOpen, KindDataSeed, KindInstanceStart, KindInstanceStop, KindVerify, KindRetire} {
		if err := Admit(New("j-4", kind, space, "012-a/x", t0), active); err != nil {
			t.Errorf("round 作业不阻挡 %s 作业：%v", kind, err)
		}
	}
	finished := round
	finished.State = StateFailed
	if err := Admit(New("j-5", KindRound, space, "", t0), []Job{finished}); err != nil {
		t.Errorf("已结束的 round 作业不应阻挡新的一轮：%v", err)
	}
}

func TestAdmitBranchDevKindsConflict(t *testing.T) {
	space := "0123456789abcdef"
	branchKinds := []Kind{KindOpen, KindDataSeed, KindInstanceStart, KindInstanceStop, KindVerify, KindRetire}
	for _, a := range branchKinds {
		active := New("j-1", a, space, "012-a/x", t0)
		active.State = StateRunning
		for _, b := range branchKinds {
			err := Admit(New("j-2", b, space, "012-a/x", t0), []Job{active})
			var conflict *ConflictError
			if !errors.As(err, &conflict) || conflict.Active.ID != "j-1" || conflict.Candidate != b {
				t.Errorf("同一分支 %s 进行时应拒绝 %s，实际：%v", a, b, err)
			}
			if err := Admit(New("j-3", b, space, "012-a/y", t0), []Job{active}); err != nil {
				t.Errorf("不同分支 %s 与 %s 可以并行：%v", a, b, err)
			}
		}
	}
}

func TestLimits(t *testing.T) {
	if err := (Limits{MaxBuilds: 0}).Validate(); err == nil {
		t.Error("构建上限为 0 应当失败")
	}
	if err := (Limits{MaxBuilds: 2}).Validate(); err != nil {
		t.Error(err)
	}
}

func TestFilterValidate(t *testing.T) {
	for _, ok := range []Filter{
		{Limit: 1},
		{State: StateFilterActive, Limit: 200},
		{State: StateFilterDone, Limit: 50},
		{State: StateFilterAll, Limit: 50},
	} {
		if err := ok.Validate(); err != nil {
			t.Errorf("%+v 应当通过：%v", ok, err)
		}
	}
	cases := []struct {
		label  string
		filter Filter
		reason string
	}{
		{"状态不合法", Filter{State: "bad", Limit: 50}, `作业状态筛选 "bad" 不合法：应为 active、done 或 all`},
		{"条数为 0", Filter{Limit: 0}, "作业条数 0 不合法：应在 1～200 之间"},
		{"条数超过上限", Filter{Limit: 201}, "作业条数 201 不合法：应在 1～200 之间"},
	}
	for _, c := range cases {
		if err := c.filter.Validate(); err == nil {
			t.Errorf("%s：应当失败", c.label)
		} else if err.Error() != c.reason {
			t.Errorf("%s：错误文案 = %q，应为 %q", c.label, err, c.reason)
		}
	}
}

func TestFilterMatch(t *testing.T) {
	space, other := "0123456789abcdef", "fedcba9876543210"
	queued := New("j-1", KindVerify, space, "012-a/x", t0)
	running := New("j-2", KindVerify, space, "012-a/y", t0)
	running.State = StateRunning
	succeeded := New("j-3", KindVerify, other, "012-a/x", t0)
	succeeded.State = StateSucceeded
	failed := New("j-4", KindVerify, other, "012-a/y", t0)
	failed.State = StateFailed

	if !(Filter{Space: space, State: StateFilterActive, Limit: 50}).Match(running) {
		t.Error("同一开发空间的运行中作业应匹配 active")
	}
	if (Filter{Space: space, State: StateFilterActive, Limit: 50}).Match(succeeded) {
		t.Error("不同开发空间的作业不应匹配")
	}
	if (Filter{Space: space, State: StateFilterDone, Limit: 50}).Match(running) {
		t.Error("运行中的作业不应匹配 done")
	}

	active := Filter{State: StateFilterActive, Limit: 50}
	if !active.Match(queued) || !active.Match(running) || active.Match(succeeded) || active.Match(failed) {
		t.Error("active 应只匹配排队中与运行中的作业")
	}
	done := Filter{State: StateFilterDone, Limit: 50}
	if done.Match(queued) || done.Match(running) || !done.Match(succeeded) || !done.Match(failed) {
		t.Error("done 应只匹配已成功与已失败的作业")
	}
	all := Filter{Limit: 50}
	for _, j := range []Job{queued, running, succeeded, failed} {
		if !all.Match(j) {
			t.Errorf("状态为空时应匹配全部作业：%s", j.State)
		}
	}
}
