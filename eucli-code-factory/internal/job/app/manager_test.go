package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	job "eucli-code-factory/internal/job/domain"
)

type memStore struct {
	mu   sync.Mutex
	jobs []job.Job
}

func (s *memStore) LoadJobs() ([]job.Job, error) { return append([]job.Job(nil), s.jobs...), nil }
func (s *memStore) SaveJobs(l []job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append([]job.Job(nil), l...)
	return nil
}

func newManager(t *testing.T, store *memStore, maxBuilds int) *Manager {
	t.Helper()
	n := 0
	var mu sync.Mutex
	m, err := NewManager(store, job.Limits{MaxBuilds: maxBuilds}, time.Now, func() (job.ID, error) {
		mu.Lock()
		defer mu.Unlock()
		n++
		return job.ID(fmt.Sprintf("j-%012d", n)), nil
	}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Shutdown)
	return m
}

func TestSubmitRunsAndRecordsResult(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	j, err := m.Submit(job.KindInit, "", "E:/x", func(ctx context.Context) (any, error) {
		return map[string]string{"id": "0123456789abcdef"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Wait(context.Background(), j.ID, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != job.StateSucceeded || string(got.Result) != `{"id":"0123456789abcdef"}` {
		t.Fatalf("作业结果不对：%+v", got)
	}
}

func TestFailureAndPanicBecomeFailedJobs(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	j1, _ := m.Submit(job.KindVerify, "s", "012-a/x", func(ctx context.Context) (any, error) {
		return nil, errors.New("test 失败：3 项不通过")
	})
	j2, _ := m.Submit(job.KindVerify, "s", "012-a/y", func(ctx context.Context) (any, error) {
		panic("boom")
	})
	for id, want := range map[job.ID]string{j1.ID: "test 失败：3 项不通过", j2.ID: "内部错误：boom"} {
		got, _ := m.Wait(context.Background(), id, 5*time.Second)
		if got.State != job.StateFailed || got.Reason != want {
			t.Errorf("作业 %s 应失败并记录原因 %q，实际：%+v", id, want, got)
		}
	}
}

func TestConflictingJobRejected(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	release := make(chan struct{})
	j, err := m.Submit(job.KindVerify, "s", "012-a/x", func(ctx context.Context) (any, error) {
		<-release
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Submit(job.KindRetire, "s", "012-a/x", func(ctx context.Context) (any, error) { return nil, nil }); err == nil {
		t.Error("分支自测期间退役应被拒绝")
	}
	close(release)
	if got, _ := m.Wait(context.Background(), j.ID, 5*time.Second); got.State != job.StateSucceeded {
		t.Fatalf("作业应成功：%+v", got)
	}
	if _, err := m.Submit(job.KindRetire, "s", "012-a/x", func(ctx context.Context) (any, error) { return nil, nil }); err != nil {
		t.Errorf("自测结束后应能退役：%v", err)
	}
}

func TestWaitReturnsCurrentStateOnTimeout(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	release := make(chan struct{})
	defer close(release)
	j, _ := m.Submit(job.KindVerify, "s", "012-a/x", func(ctx context.Context) (any, error) {
		<-release
		return nil, nil
	})
	got, err := m.Wait(context.Background(), j.ID, 50*time.Millisecond)
	if err != nil || got.Done() {
		t.Fatalf("超时时应返回未结束的作业：%+v，%v", got, err)
	}
	if _, err := m.Wait(context.Background(), "j-missing", time.Millisecond); err == nil {
		t.Error("不存在的作业应当报错")
	}
}

func TestAwaitReturnsFinishedJob(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	release := make(chan struct{})
	j, _ := m.Submit(job.KindRetire, "s", "012-a/x", func(ctx context.Context) (any, error) {
		<-release
		return nil, errors.New("分支退役失败")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := m.Await(ctx, j.ID); err == nil {
		t.Fatal("作业未结束而 ctx 先结束时应返回 ctx 的错误")
	}
	close(release)
	got, err := m.Await(context.Background(), j.ID)
	if err != nil || got.State != job.StateFailed || got.Reason != "分支退役失败" {
		t.Fatalf("应返回结束时的作业：%+v，%v", got, err)
	}
	if _, err := m.Await(context.Background(), "j-missing"); err == nil {
		t.Error("不存在的作业应当报错")
	}
}

func TestRestartFailsUnfinishedJobs(t *testing.T) {
	store := &memStore{jobs: []job.Job{job.New("j-000000000009", job.KindVerify, "s", "012-a/x", time.Now())}}
	m := newManager(t, store, 1)
	got, err := m.Get("j-000000000009")
	if err != nil || got.State != job.StateFailed || got.Reason != "服务器重启，作业中断" {
		t.Fatalf("重启后未结束的作业应标记为失败：%+v，%v", got, err)
	}
}

func TestBuildGateLimitsConcurrency(t *testing.T) {
	m := newManager(t, &memStore{}, 1)
	release, err := m.AcquireBuild(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := m.AcquireBuild(ctx); err == nil {
		t.Fatal("名额用完时应等待，直到超时")
	}
	release()
	r2, err := m.AcquireBuild(context.Background())
	if err != nil {
		t.Fatalf("释放后应能获得名额：%v", err)
	}
	r2()
}

// submitAndFinish 提交一个必定成功的作业并等它结束。
func submitAndFinish(t *testing.T, m *Manager, kind job.Kind, space, target string) job.Job {
	t.Helper()
	j, err := m.Submit(kind, space, target, func(ctx context.Context) (any, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Await(context.Background(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestListOrderAndFilters(t *testing.T) {
	m := newManager(t, &memStore{}, 2)
	spaceA, spaceB := "0123456789abcdef", "fedcba9876543210"
	first := submitAndFinish(t, m, job.KindInit, "", "E:/x")
	second := submitAndFinish(t, m, job.KindVerify, spaceA, "001-a/x")
	third := submitAndFinish(t, m, job.KindVerify, spaceB, "002-b/y")

	all, err := m.List(job.Filter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].ID != third.ID || all[1].ID != second.ID || all[2].ID != first.ID {
		t.Fatalf("应按创建时间倒序：%v", all)
	}

	bySpace, err := m.List(job.Filter{Space: spaceA, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(bySpace) != 1 || bySpace[0].ID != second.ID {
		t.Fatalf("空间筛选不对：%+v", bySpace)
	}

	// 提交一个仍在运行的作业，检查状态筛选。
	release := make(chan struct{})
	running, err := m.Submit(job.KindVerify, spaceA, "001-a/z", func(ctx context.Context) (any, error) {
		<-release
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	active, err := m.List(job.Filter{State: job.StateFilterActive, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].ID != running.ID {
		t.Fatalf("active 筛选不对：%+v", active)
	}
	done, err := m.List(job.Filter{State: job.StateFilterDone, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 3 {
		t.Fatalf("done 应只有已结束的 3 个作业：%+v", done)
	}
	close(release)
	if _, err := m.Await(context.Background(), running.ID); err != nil {
		t.Fatal(err)
	}

	limited, err := m.List(job.Filter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 || limited[0].ID != running.ID || limited[1].ID != third.ID {
		t.Fatalf("条数截断应取最新的 2 条：%+v", limited)
	}

	empty, err := m.List(job.Filter{Space: "missing", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("没有匹配的作业时应返回空切片而不是 nil：%v", empty)
	}

	if _, err := m.List(job.Filter{Limit: 0}); err == nil {
		t.Error("条数为 0 时应当报错")
	}
}

func TestHistoryIsBounded(t *testing.T) {
	store := &memStore{}
	m := newManager(t, store, 1)
	for i := 0; i < historyLimit+10; i++ {
		j, err := m.Submit(job.KindVerify, "s", fmt.Sprintf("012-a/x%d", i), func(ctx context.Context) (any, error) { return nil, nil })
		if err != nil {
			t.Fatal(err)
		}
		_, _ = m.Wait(context.Background(), j.ID, 5*time.Second)
	}
	m.mu.Lock()
	n := len(m.order)
	m.mu.Unlock()
	if n > historyLimit {
		t.Fatalf("保留的作业数 %d 超过上限 %d", n, historyLimit)
	}
}
