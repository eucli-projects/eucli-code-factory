// Package app 接纳、执行并记录作业，并限制同时运行的构建数量。
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	job "eucli-code-factory/internal/job/domain"
)

// Store 持久化作业记录。
type Store interface {
	LoadJobs() ([]job.Job, error)
	SaveJobs([]job.Job) error
}

// Run 是作业要执行的工作。成功时返回的结果会编码为 JSON 记录在作业上，可以为 nil。
type Run func(ctx context.Context) (any, error)

// historyLimit 是保留的已结束作业数量上限。
const historyLimit = 200

type entry struct {
	job  job.Job
	done chan struct{}
}

// Manager 接纳、执行并记录作业。
type Manager struct {
	store  Store
	now    func() time.Time
	newID  func() (job.ID, error)
	logf   func(format string, args ...any)
	builds chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu    sync.Mutex
	jobs  map[job.ID]*entry
	order []job.ID
}

// NewManager 创建作业管理器，并恢复作业记录：上次未结束的作业标记为失败。
func NewManager(store Store, limits job.Limits, now func() time.Time, newID func() (job.ID, error),
	logf func(format string, args ...any)) (*Manager, error) {
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	list, err := store.LoadJobs()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		store: store, now: now, newID: newID, logf: logf,
		builds: make(chan struct{}, limits.MaxBuilds),
		ctx:    ctx, cancel: cancel,
		jobs: map[job.ID]*entry{},
	}
	t := now()
	for _, j := range list {
		if !j.Done() {
			if err := j.Fail(t, "服务器重启，作业中断"); err != nil {
				cancel()
				return nil, err
			}
		}
		e := &entry{job: j, done: make(chan struct{})}
		close(e.done)
		m.jobs[j.ID] = e
		m.order = append(m.order, j.ID)
	}
	if err := m.persistLocked(); err != nil {
		cancel()
		return nil, err
	}
	return m, nil
}

// Submit 接纳作业并在后台执行。与正在进行的作业冲突时直接拒绝。
func (m *Manager) Submit(kind job.Kind, space, target string, run Run) (job.Job, error) {
	id, err := m.newID()
	if err != nil {
		return job.Job{}, fmt.Errorf("生成作业号失败：%w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return job.Job{}, errors.New("服务器正在关闭，不再接纳作业")
	}
	if _, dup := m.jobs[id]; dup {
		return job.Job{}, fmt.Errorf("作业号 %s 重复", id)
	}
	j := job.New(id, kind, space, target, m.now())
	if err := job.Admit(j, m.activeLocked()); err != nil {
		return job.Job{}, err
	}
	e := &entry{job: j, done: make(chan struct{})}
	m.jobs[id] = e
	m.order = append(m.order, id)
	if err := m.persistLocked(); err != nil {
		delete(m.jobs, id)
		m.order = m.order[:len(m.order)-1]
		return job.Job{}, err
	}
	m.wg.Add(1)
	go m.execute(e, run)
	return j, nil
}

func (m *Manager) activeLocked() []job.Job {
	var active []job.Job
	for _, id := range m.order {
		if j := m.jobs[id].job; !j.Done() {
			active = append(active, j)
		}
	}
	return active
}

func (m *Manager) execute(e *entry, run Run) {
	defer m.wg.Done()
	defer close(e.done)
	m.update(e, func(j *job.Job) error { return j.Start(m.now()) })

	result, err := safeRun(m.ctx, run)
	var encoded json.RawMessage
	if err == nil && result != nil {
		encoded, err = json.Marshal(result)
		if err != nil {
			err = fmt.Errorf("编码作业结果失败：%w", err)
		}
	}
	m.update(e, func(j *job.Job) error {
		if err != nil {
			return j.Fail(m.now(), err.Error())
		}
		return j.Succeed(m.now(), encoded)
	})
}

func safeRun(ctx context.Context, run Run) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("内部错误：%v", r)
		}
	}()
	return run(ctx)
}

// update 修改作业状态并持久化。状态流转由本管理器保证，流转失败说明程序有缺陷。
func (m *Manager) update(e *entry, change func(*job.Job) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := change(&e.job); err != nil {
		panic(fmt.Sprintf("作业状态流转失败：%v", err))
	}
	if err := m.persistLocked(); err != nil {
		m.logf("保存作业记录失败：%v", err)
	}
}

// persistLocked 保存作业记录：保留全部未结束的作业，以及最近的 historyLimit 个已结束作业。
func (m *Manager) persistLocked() error {
	done := 0
	for i := len(m.order) - 1; i >= 0; i-- {
		id := m.order[i]
		if !m.jobs[id].job.Done() {
			continue
		}
		done++
		if done > historyLimit {
			delete(m.jobs, id)
			m.order = append(m.order[:i], m.order[i+1:]...)
		}
	}
	list := make([]job.Job, 0, len(m.order))
	for _, id := range m.order {
		list = append(list, m.jobs[id].job)
	}
	return m.store.SaveJobs(list)
}

// List 按创建时间倒序列出满足条件的作业，最多 f.Limit 条。
func (m *Manager) List(f job.Filter) ([]job.Job, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]job.Job, 0, f.Limit)
	for i := len(m.order) - 1; i >= 0; i-- {
		j := m.jobs[m.order[i]].job
		if !f.Match(j) {
			continue
		}
		out = append(out, j)
		if len(out) == f.Limit {
			break
		}
	}
	return out, nil
}

// Get 查询作业。
func (m *Manager) Get(id job.ID) (job.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return job.Job{}, fmt.Errorf("作业 %s 不存在", id)
	}
	return e.job, nil
}

// Wait 等待作业结束，最多等待 timeout；到时仍未结束时返回作业当前状态。
func (m *Manager) Wait(ctx context.Context, id job.ID, timeout time.Duration) (job.Job, error) {
	e, err := m.entry(id)
	if err != nil {
		return job.Job{}, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-e.done:
	case <-timer.C:
	case <-ctx.Done():
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return e.job, nil
}

// Await 等待作业结束并返回结束时的作业；ctx 先结束时返回 ctx 的错误。
func (m *Manager) Await(ctx context.Context, id job.ID) (job.Job, error) {
	e, err := m.entry(id)
	if err != nil {
		return job.Job{}, err
	}
	select {
	case <-e.done:
	case <-ctx.Done():
		return job.Job{}, ctx.Err()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return e.job, nil
}

func (m *Manager) entry(id job.ID) (*entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return nil, fmt.Errorf("作业 %s 不存在", id)
	}
	return e, nil
}

// AcquireBuild 占用一个构建名额，直到调用返回的 release。
func (m *Manager) AcquireBuild(ctx context.Context) (release func(), err error) {
	select {
	case m.builds <- struct{}{}:
		return func() { <-m.builds }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Shutdown 取消正在执行的作业并等待它们结束。
func (m *Manager) Shutdown() {
	m.cancel()
	m.wg.Wait()
}
