package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	space "eucli-code-factory/internal/space/domain"
)

// Rounds 是调度器驱动的合并队列用例，由 Service 实现。
type Rounds interface {
	Enqueue(ctx context.Context, id space.ID, branch string) (Queued, error)
	Pending(id space.ID) (bool, error)
	RunRound(ctx context.Context, id space.ID) (RoundResult, error)
}

var _ Rounds = (*Service)(nil)

// Scheduler 自动调度合并队列的轮次（D12），也是提交一轮的唯一入口：
//   - 排队成功、一轮作业成功结束、服务器启动时，安排一次调度：等待凑批时间后，队列非空且没有进行中的一轮，就提交一轮；
//     等待期间再有需要不重复安排。
//   - 一轮作业失败后不自动重试，避免同一错误反复空转；之后的排队或手动执行会重新开始调度。
//     一轮进行中又有分支排队时，结束后无论成败都再安排一次。
//   - 提交时开发空间中有与一轮互斥的作业（如种子更新）正在进行，等它结束后再安排一次，期间不重复尝试。
//   - 每个开发空间同时只有一轮；手动执行时已有进行中的一轮，返回它的作业号。
type Scheduler struct {
	rounds Rounds
	jobs   RoundJobs
	delay  time.Duration
	logf   func(format string, args ...any)
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu    sync.Mutex
	slots map[space.ID]*slot
}

// slot 是一个开发空间的调度状态。
type slot struct {
	waiting bool   // 正在等待凑批时间
	job     string // 进行中的一轮的作业号；没有时为空
	again   bool   // 一轮进行中又有分支排队
	blocker string // 正在等待结束的互斥作业的作业号；没有时为空
}

// NewScheduler 创建调度器。delay 是凑批时间。
func NewScheduler(rounds Rounds, jobs RoundJobs, delay time.Duration, logf func(format string, args ...any)) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{rounds: rounds, jobs: jobs, delay: delay, logf: logf, ctx: ctx, cancel: cancel,
		slots: map[space.ID]*slot{}}
}

// Enqueue 把分支加入合并队列，成功后安排一次调度。
func (s *Scheduler) Enqueue(ctx context.Context, id space.ID, branch string) (Queued, error) {
	queued, err := s.rounds.Enqueue(ctx, id, branch)
	if err != nil {
		return Queued{}, err
	}
	s.request(id)
	return queued, nil
}

// RunNow 立即提交一轮，返回作业号。已有进行中的一轮时返回它的作业号；队列为空时报错；
// 有互斥作业正在进行时报错，并在它结束后自动安排一轮。
func (s *Scheduler) RunNow(id space.ID) (string, error) {
	if jobID := s.running(id); jobID != "" {
		return jobID, nil
	}
	pending, err := s.rounds.Pending(id)
	if err != nil {
		return "", err
	}
	if !pending {
		return "", errors.New("合并队列为空，没有需要执行的一轮；请先用 eucli-cf queue add 排队")
	}
	return s.start(id)
}

// Resume 在服务器启动时为各开发空间安排一次调度：上次的一轮可能因重启中断。
// 开发空间打不开时记录日志并跳过，不影响其他开发空间。
func (s *Scheduler) Resume(ids []space.ID) {
	for _, id := range ids {
		s.request(id)
	}
}

// Close 停止调度：取消等待中的调度，不再提交新的一轮，并等待调度器的协程结束。进行中的作业由作业管理负责结束。
func (s *Scheduler) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Scheduler) slotLocked(id space.ID) *slot {
	sl, ok := s.slots[id]
	if !ok {
		sl = &slot{}
		s.slots[id] = sl
	}
	return sl
}

func (s *Scheduler) running(id space.ID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.slotLocked(id).job
}

// request 安排一次调度；一轮进行中时记下，等它结束后再安排；正在等待互斥作业时，它结束后自会安排。
func (s *Scheduler) request(id space.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slotLocked(id)
	if sl.job != "" {
		sl.again = true
		return
	}
	if sl.blocker != "" {
		return
	}
	s.armLocked(id, sl)
}

// armLocked 开始等待凑批时间，到时检查并提交一轮；已在等待或调度器已停止时不做任何事。
func (s *Scheduler) armLocked(id space.ID, sl *slot) {
	if sl.waiting || s.ctx.Err() != nil {
		return
	}
	sl.waiting = true
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		timer := time.NewTimer(s.delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			s.fire(id)
		case <-s.ctx.Done():
		}
	}()
}

// fire 在凑批时间结束时执行：没有进行中的一轮、没有在等待互斥作业且队列非空时提交一轮。
func (s *Scheduler) fire(id space.ID) {
	s.mu.Lock()
	sl := s.slotLocked(id)
	sl.waiting = false
	busy := sl.job != "" || sl.blocker != ""
	s.mu.Unlock()
	if busy {
		return
	}
	pending, err := s.rounds.Pending(id)
	if err != nil {
		s.logf("开发空间 %s：无法读取合并队列，未开始新的一轮：%v", id, err)
		return
	}
	if !pending {
		return
	}
	var blocked *BusyError
	if _, err := s.start(id); err != nil && !errors.As(err, &blocked) {
		s.logf("开发空间 %s：提交一轮失败：%v", id, err)
	}
}

// start 提交一轮并在后台等待它结束；已有进行中的一轮时返回它的作业号。
// 有互斥作业正在进行时，在后台等它结束后再安排一次，返回包含 *BusyError 的错误。
func (s *Scheduler) start(id space.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slotLocked(id)
	if sl.job != "" {
		return sl.job, nil
	}
	if s.ctx.Err() != nil {
		return "", errors.New("服务器正在关闭，不再开始新的一轮")
	}
	jobID, err := s.jobs.SubmitRound(id, func(ctx context.Context) (any, error) {
		return s.rounds.RunRound(ctx, id)
	})
	var blocked *BusyError
	if errors.As(err, &blocked) {
		s.awaitBlockerLocked(id, sl, blocked)
		return "", fmt.Errorf("%w；它结束后服务器自动提交一轮", blocked)
	}
	if err != nil {
		return "", fmt.Errorf("提交一轮作业失败：%w", err)
	}
	sl.job, sl.again = jobID, false
	s.wg.Add(1)
	go s.await(id, jobID)
	return jobID, nil
}

// awaitBlockerLocked 在后台等待互斥作业结束，然后安排一次调度；已在等待时不做任何事。
func (s *Scheduler) awaitBlockerLocked(id space.ID, sl *slot, blocked *BusyError) {
	if sl.blocker != "" {
		return
	}
	sl.blocker = blocked.JobID
	s.logf("开发空间 %s：%v，等它结束后再提交一轮", id, blocked)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		_, err := s.jobs.AwaitJob(s.ctx, blocked.JobID)
		if s.ctx.Err() != nil {
			return
		}
		if err != nil {
			s.logf("开发空间 %s：无法等待 %s 作业 %s 结束，直接重新安排调度：%v", id, blocked.Kind, blocked.JobID, err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		sl := s.slotLocked(id)
		sl.blocker = ""
		s.armLocked(id, sl)
	}()
}

// await 等待一轮作业结束：成功、或进行中又有分支排队时再安排一次；失败时不自动重试。
func (s *Scheduler) await(id space.ID, jobID string) {
	defer s.wg.Done()
	succeeded, err := s.jobs.AwaitJob(s.ctx, jobID)
	if s.ctx.Err() != nil {
		return
	}
	if err != nil {
		s.logf("开发空间 %s：无法取得一轮作业 %s 的结果，按失败处理：%v", id, jobID, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slotLocked(id)
	again := sl.again
	sl.job, sl.again = "", false
	if succeeded || again {
		s.armLocked(id, sl)
		return
	}
	s.logf("开发空间 %s：一轮作业 %s 失败，不再自动重试；新的排队或手动执行一轮会重新开始调度", id, jobID)
}
