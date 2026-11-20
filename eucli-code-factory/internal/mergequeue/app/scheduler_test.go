package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	space "eucli-code-factory/internal/space/domain"
)

const (
	otherSpace  space.ID = "fedcba9876543210"
	brokenSpace space.ID = "0000000000000000"
	batchDelay           = 30 * time.Millisecond
	settle               = 150 * time.Millisecond // 足以让调度器处理完凑批与后续调度
)

// fakeRounds 模拟合并队列：每个开发空间只记排队数。一轮处理开始时的全部排队项，期间新排队的留在队列中。
type fakeRounds struct {
	mu     sync.Mutex
	items  map[space.ID]int
	runs   map[space.ID]int
	fail   error         // 一轮开始时非空，则该轮整轮失败，队列不变
	block  chan struct{} // 一轮开始时非空，则该轮等它关闭后才结束
	broken map[space.ID]bool
}

func newFakeRounds() *fakeRounds {
	return &fakeRounds{items: map[space.ID]int{}, runs: map[space.ID]int{}, broken: map[space.ID]bool{brokenSpace: true}}
}

func (f *fakeRounds) Enqueue(_ context.Context, id space.ID, branch string) (Queued, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken[id] {
		return Queued{}, fmt.Errorf("开发空间 %s 打不开", id)
	}
	f.items[id]++
	return Queued{Branch: branch, Position: f.items[id]}, nil
}

func (f *fakeRounds) Pending(id space.ID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken[id] {
		return false, fmt.Errorf("开发空间 %s 打不开", id)
	}
	return f.items[id] > 0, nil
}

func (f *fakeRounds) RunRound(ctx context.Context, id space.ID) (RoundResult, error) {
	f.mu.Lock()
	f.runs[id]++
	taken, block, fail := f.items[id], f.block, f.fail
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	if fail != nil {
		return RoundResult{}, fail
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[id] -= taken
	return RoundResult{Idle: taken == 0}, nil
}

func (f *fakeRounds) set(change func(*fakeRounds)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *fakeRounds) count(id space.ID) (items, runs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.items[id], f.runs[id]
}

// fakeJobs 模拟作业管理：在后台执行作业；同一开发空间已有进行中的 round 或 seed 作业时以 *BusyError 拒绝，
// 与作业管理的冲突规则及服务器入口的转换一致。
type fakeJobs struct {
	mu        sync.Mutex
	submitted map[space.ID]int
	attempts  map[space.ID]int
	active    map[space.ID]*BusyError
	done      map[string]chan struct{}
	succeeded map[string]bool
}

func newFakeJobs() *fakeJobs {
	return &fakeJobs{submitted: map[space.ID]int{}, attempts: map[space.ID]int{}, active: map[space.ID]*BusyError{},
		done: map[string]chan struct{}{}, succeeded: map[string]bool{}}
}

func (f *fakeJobs) SubmitRound(id space.ID, run func(ctx context.Context) (any, error)) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts[id]++
	if a := f.active[id]; a != nil {
		return "", a
	}
	f.submitted[id]++
	jobID := fmt.Sprintf("j-%s-%d", id, f.submitted[id])
	done := make(chan struct{})
	f.active[id], f.done[jobID] = &BusyError{JobID: jobID, Kind: "round"}, done
	go func() {
		_, err := run(context.Background())
		f.mu.Lock()
		f.succeeded[jobID] = err == nil
		delete(f.active, id)
		f.mu.Unlock()
		close(done)
	}()
	return jobID, nil
}

// startSeed 模拟开发空间中开始一个 seed 作业，返回结束它的函数。
func (f *fakeJobs) startSeed(id space.ID) (finish func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	jobID := fmt.Sprintf("j-seed-%s", id)
	done := make(chan struct{})
	f.active[id], f.done[jobID] = &BusyError{JobID: jobID, Kind: "seed"}, done
	return func() {
		f.mu.Lock()
		f.succeeded[jobID] = true
		delete(f.active, id)
		f.mu.Unlock()
		close(done)
	}
}

func (f *fakeJobs) AwaitJob(ctx context.Context, jobID string) (bool, error) {
	f.mu.Lock()
	done, ok := f.done[jobID]
	f.mu.Unlock()
	if !ok {
		return false, fmt.Errorf("作业 %s 不存在", jobID)
	}
	select {
	case <-done:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.succeeded[jobID], nil
}

func (f *fakeJobs) count(id space.ID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.submitted[id]
}

func (f *fakeJobs) attemptCount(id space.ID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts[id]
}

// logs 收集调度器的日志。
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logs) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func (l *logs) contains(s string) bool {
	for _, line := range l.all() {
		if strings.Contains(line, s) {
			return true
		}
	}
	return false
}

type schedFixture struct {
	rounds *fakeRounds
	jobs   *fakeJobs
	logs   *logs
	sched  *Scheduler
}

func newSchedFixture(t *testing.T, delay time.Duration) *schedFixture {
	t.Helper()
	f := &schedFixture{rounds: newFakeRounds(), jobs: newFakeJobs(), logs: &logs{}}
	f.sched = NewScheduler(f.rounds, f.jobs, delay, f.logs.printf)
	t.Cleanup(f.sched.Close)
	return f
}

func (f *schedFixture) enqueue(t *testing.T, id space.ID, n int) {
	t.Helper()
	for i := range n {
		if _, err := f.sched.Enqueue(context.Background(), id, fmt.Sprintf("012-a/x%d", i)); err != nil {
			t.Fatal(err)
		}
	}
}

// eventually 在期限内反复检查条件。
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("超时：%s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// idle 等待队列清空、没有进行中的一轮，并多等一段时间确认没有后续提交。
func (f *schedFixture) idle(t *testing.T, id space.ID) {
	t.Helper()
	eventually(t, "队列清空", func() bool {
		items, _ := f.rounds.count(id)
		return items == 0 && f.sched.running(id) == ""
	})
	time.Sleep(settle)
}

func TestSchedulerSubmitsRoundAfterEnqueue(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	f.enqueue(t, spaceID, 1)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("排队后应提交一轮，实际提交 %d 次", n)
	}
	if _, runs := f.rounds.count(spaceID); runs != 1 {
		t.Fatalf("应执行一轮，实际 %d 轮", runs)
	}
}

func TestSchedulerBatchesWithinDelay(t *testing.T) {
	f := newSchedFixture(t, 100*time.Millisecond)
	f.enqueue(t, spaceID, 3)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("凑批时间内多次排队应只提交一轮，实际提交 %d 次", n)
	}
}

func TestSchedulerResubmitsWhenQueueRemains(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	block := make(chan struct{})
	f.rounds.set(func(r *fakeRounds) { r.block = block })
	f.enqueue(t, spaceID, 1)
	eventually(t, "第一轮开始", func() bool { _, runs := f.rounds.count(spaceID); return runs == 1 })

	f.enqueue(t, spaceID, 2)
	time.Sleep(settle)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("已有进行中的一轮时不应重复提交，实际提交 %d 次", n)
	}
	if jobID, err := f.sched.RunNow(spaceID); err != nil || jobID != f.sched.running(spaceID) {
		t.Fatalf("手动执行时应返回进行中的一轮：%s，%v", jobID, err)
	}

	f.rounds.set(func(r *fakeRounds) { r.block = nil })
	close(block)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 2 {
		t.Fatalf("一轮成功后队列仍非空应再提交一轮，实际提交 %d 次", n)
	}
}

func TestSchedulerDoesNotRetryFailedRound(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	f.rounds.set(func(r *fakeRounds) { r.fail = errors.New("main 被其他途径移动") })
	f.enqueue(t, spaceID, 1)
	eventually(t, "一轮结束", func() bool {
		_, runs := f.rounds.count(spaceID)
		return runs == 1 && f.sched.running(spaceID) == ""
	})
	time.Sleep(settle)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("一轮失败后不应自动重试，实际提交 %d 次", n)
	}
	if !f.logs.contains("不再自动重试") {
		t.Errorf("失败后应记录不再自动重试，日志：%v", f.logs.all())
	}

	f.rounds.set(func(r *fakeRounds) { r.fail = nil })
	f.enqueue(t, spaceID, 1)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 2 {
		t.Fatalf("失败后新的排队应重新开始调度，实际提交 %d 次", n)
	}
}

func TestSchedulerReschedulesAfterFailureWhenEnqueuedDuringRound(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	block := make(chan struct{})
	f.rounds.set(func(r *fakeRounds) { r.block, r.fail = block, errors.New("integration 不在 integration 分支上") })
	f.enqueue(t, spaceID, 1)
	eventually(t, "第一轮开始", func() bool { _, runs := f.rounds.count(spaceID); return runs == 1 })
	f.enqueue(t, spaceID, 1)

	f.rounds.set(func(r *fakeRounds) { r.block, r.fail = nil, nil })
	close(block)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 2 {
		t.Fatalf("一轮进行中又有分支排队，结束后应再安排一轮，实际提交 %d 次", n)
	}
}

func TestSchedulerRunNow(t *testing.T) {
	f := newSchedFixture(t, time.Hour)
	if _, err := f.sched.RunNow(spaceID); err == nil || !strings.Contains(err.Error(), "合并队列为空") {
		t.Fatalf("队列为空时手动执行应报错，实际：%v", err)
	}
	if _, err := f.sched.RunNow(brokenSpace); err == nil {
		t.Fatal("开发空间打不开时手动执行应报错")
	}
	f.enqueue(t, spaceID, 1)
	jobID, err := f.sched.RunNow(spaceID)
	if err != nil || jobID == "" {
		t.Fatalf("手动执行应立即提交一轮，不等凑批时间：%s，%v", jobID, err)
	}
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("应只提交一轮，实际提交 %d 次", n)
	}
}

func TestSchedulerResume(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	f.rounds.set(func(r *fakeRounds) { r.items[spaceID] = 2 })
	f.sched.Resume([]space.ID{brokenSpace, spaceID, otherSpace})
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("启动时队列非空的开发空间应提交一轮，实际提交 %d 次", n)
	}
	if n := f.jobs.count(otherSpace); n != 0 {
		t.Fatalf("队列为空的开发空间不应提交，实际提交 %d 次", n)
	}
	if !f.logs.contains(string(brokenSpace)) {
		t.Errorf("打不开的开发空间应记录日志，日志：%v", f.logs.all())
	}
}

func TestSchedulerCloseCancelsWaiting(t *testing.T) {
	f := newSchedFixture(t, time.Hour)
	f.enqueue(t, spaceID, 1)
	closed := make(chan struct{})
	go func() {
		f.sched.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close 应取消等待中的调度并立即返回")
	}
	if _, err := f.sched.RunNow(spaceID); err == nil {
		t.Fatal("停止后不应再提交一轮")
	}
	if n := f.jobs.count(spaceID); n != 0 {
		t.Fatalf("停止后不应提交，实际提交 %d 次", n)
	}
}

func TestSchedulerWaitsForSeedJob(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	finish := f.jobs.startSeed(spaceID)
	f.enqueue(t, spaceID, 1)
	eventually(t, "尝试提交一轮", func() bool { return f.jobs.attemptCount(spaceID) == 1 })

	f.enqueue(t, spaceID, 1)
	_, err := f.sched.RunNow(spaceID)
	var busy *BusyError
	if !errors.As(err, &busy) || busy.Kind != "seed" || !strings.Contains(err.Error(), "结束后服务器自动提交一轮") {
		t.Fatalf("seed 作业进行中时手动执行应说明需等它结束，实际：%v", err)
	}
	time.Sleep(settle)
	if n := f.jobs.count(spaceID); n != 0 {
		t.Fatalf("seed 作业进行中时不应提交一轮，实际提交 %d 次", n)
	}
	if n := f.jobs.attemptCount(spaceID); n != 2 {
		t.Fatalf("等待 seed 作业期间不应反复尝试（只有排队后与手动执行各一次），实际 %d 次", n)
	}
	if !f.logs.contains("等它结束后再提交一轮") {
		t.Errorf("应记录等待原因，日志：%v", f.logs.all())
	}

	finish()
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("seed 作业结束后应提交一轮，实际提交 %d 次", n)
	}
	if f.logs.contains("提交一轮失败") {
		t.Errorf("等待互斥作业不是提交失败，日志：%v", f.logs.all())
	}
}

func TestSchedulerSeedJobDoesNotBlockOtherSpaces(t *testing.T) {
	f := newSchedFixture(t, batchDelay)
	finish := f.jobs.startSeed(otherSpace)
	defer finish()
	f.enqueue(t, spaceID, 1)
	f.idle(t, spaceID)
	if n := f.jobs.count(spaceID); n != 1 {
		t.Fatalf("其他开发空间的 seed 作业不影响本开发空间，实际提交 %d 次", n)
	}
}
