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
	for _, kind := range []Kind{KindOpen, KindVerify, KindRetire} {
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

func TestAdmitSeed(t *testing.T) {
	space, other := "0123456789abcdef", "fedcba9876543210"
	running := func(id ID, kind Kind) Job {
		j := New(id, kind, space, "", t0)
		j.State = StateRunning
		return j
	}
	cases := []struct{ active, candidate Kind }{
		{KindRound, KindSeed}, {KindSeed, KindRound}, {KindSeed, KindSeed},
	}
	for _, c := range cases {
		active := running("j-1", c.active)
		err := Admit(New("j-2", c.candidate, space, "", t0), []Job{active})
		var conflict *ConflictError
		if !errors.As(err, &conflict) || conflict.Active.ID != "j-1" || conflict.Candidate != c.candidate {
			t.Errorf("同一开发空间中 %s 作业进行时应拒绝 %s 作业并指出冲突的作业，实际：%v", c.active, c.candidate, err)
		}
		if err := Admit(New("j-3", c.candidate, other, "", t0), []Job{active}); err != nil {
			t.Errorf("不同开发空间的 %s 与 %s 作业可以并行：%v", c.active, c.candidate, err)
		}
	}
	seed := running("j-1", KindSeed)
	for _, kind := range []Kind{KindOpen, KindVerify, KindRetire} {
		if err := Admit(New("j-4", kind, space, "012-a/x", t0), []Job{seed}); err != nil {
			t.Errorf("seed 作业不阻挡 %s 作业：%v", kind, err)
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
