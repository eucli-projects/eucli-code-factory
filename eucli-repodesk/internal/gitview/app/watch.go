package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	gitview "eucli-repodesk/internal/gitview/domain"
)

// recomputeTimeout 是后台重算一次工作区状态的上限。
const recomputeTimeout = 30 * time.Second

type watchKey struct {
	space  string
	repo   string
	target string
}

// watches 管理正在被查看的目标：监听工作树与仓库元数据，变化后（节流 Debounce）重算状态，
// 只有结果真的变了才推进版本号并唤醒等待者。没人轮询超过 Idle 的目标停止监听。
type watches struct {
	d       Deps
	version atomic.Uint64 // 全局版本号：只增不减，重新开始监听也不会重复

	mu      sync.Mutex
	entries map[watchKey]*entry
	closed  bool
	stop    chan struct{}
	reaped  chan struct{}
}

// entry 是一个被查看的目标。
type entry struct {
	target   gitview.Target
	closers  []io.Closer
	signal   chan struct{} // 有文件变化（容量 1，合并多次变化）
	quit     chan struct{} // 关闭时结束重算 goroutine
	finished chan struct{} // 重算 goroutine 已退出

	// 以下字段由 watches.mu 保护。
	version  uint64
	print    string        // 上一次状态的指纹
	changed  chan struct{} // 版本推进时关闭并换新，唤醒全部等待者
	lastPoll time.Time
	waiting  int
	dead     bool
}

func newWatches(d Deps) *watches {
	w := &watches{d: d, entries: map[watchKey]*entry{}, stop: make(chan struct{}), reaped: make(chan struct{})}
	go w.reap()
	return w
}

// poll 实现长轮询：确保目标在监听中，版本号与 since 不同就立即返回，否则等到变化、超时或取消。
func (w *watches) poll(ctx context.Context, key watchKey, t gitview.Target, since uint64) (uint64, error) {
	e, err := w.ensure(ctx, key, t)
	if err != nil {
		return 0, err
	}
	w.mu.Lock()
	e.lastPoll = time.Now()
	if e.version != since || e.dead {
		v := e.version
		w.mu.Unlock()
		return v, nil
	}
	changed := e.changed
	e.waiting++
	w.mu.Unlock()

	timer := time.NewTimer(w.d.PollWait)
	defer timer.Stop()
	select {
	case <-changed:
	case <-timer.C:
	case <-ctx.Done():
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	e.waiting--
	e.lastPoll = time.Now()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return e.version, nil
}

// ensure 返回目标的监听；尚未监听时先算一次状态作为基准，再开始监听。
func (w *watches) ensure(ctx context.Context, key watchKey, t gitview.Target) (*entry, error) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil, fmt.Errorf("Git 视图服务已关闭")
	}
	if e, ok := w.entries[key]; ok && !e.dead && e.target.Worktree == t.Worktree && e.target.CheckedOut == t.CheckedOut {
		w.mu.Unlock()
		return e, nil
	}
	w.mu.Unlock()

	print, err := w.fingerprint(ctx, key, t)
	if err != nil {
		return nil, err
	}
	e := &entry{target: t, signal: make(chan struct{}, 1), quit: make(chan struct{}),
		finished: make(chan struct{}), print: print, changed: make(chan struct{}), lastPoll: time.Now()}
	for _, dir := range watchDirs(t) {
		c, err := w.d.Watch(dir, e.notify, func(err error) { w.fail(key, e, err) })
		if err != nil {
			e.closeWatchers()
			return nil, err
		}
		e.closers = append(e.closers, c)
	}

	w.mu.Lock()
	if old, ok := w.entries[key]; (ok && !old.dead && old.target.Worktree == t.Worktree && old.target.CheckedOut == t.CheckedOut) || w.closed {
		// 并发的另一次调用抢先建好了（或服务已关闭）：放弃这一份。
		w.mu.Unlock()
		e.closeWatchers()
		if w.closed {
			return nil, fmt.Errorf("Git 视图服务已关闭")
		}
		return old, nil
	}
	old := w.entries[key]
	e.version = w.version.Add(1)
	w.entries[key] = e
	w.mu.Unlock()
	if old != nil {
		w.retire(old)
	}
	go w.run(key, e)
	return e, nil
}

// notify 记下一次文件变化；多次变化合并为一次。
func (e *entry) notify() {
	select {
	case e.signal <- struct{}{}:
	default:
	}
}

// run 是目标的重算循环：收到变化后等待 Debounce（期间的变化合并），再重算并比较指纹。
func (w *watches) run(key watchKey, e *entry) {
	defer close(e.finished)
	for {
		select {
		case <-e.quit:
			return
		case <-e.signal:
		}
		select {
		case <-e.quit:
			return
		case <-time.After(w.d.Debounce):
		}
		select {
		case <-e.signal:
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), recomputeTimeout)
		print, err := w.fingerprint(ctx, key, e.target)
		cancel()
		if err != nil {
			w.d.OnWatchError(fmt.Errorf("重算 %s 的状态失败：%w", key.target, err))
			continue
		}
		w.mu.Lock()
		if print != e.print && !e.dead {
			e.print = print
			w.bump(e)
		}
		w.mu.Unlock()
	}
}

// bump 推进版本号并唤醒等待者。调用方持有 w.mu。
func (w *watches) bump(e *entry) {
	e.version = w.version.Add(1)
	close(e.changed)
	e.changed = make(chan struct{})
}

// fail 处理监听中止（如分支退役、工作树被删）：移除该目标并唤醒等待者，下次轮询会重新校验目标。
// 在监听的内部 goroutine 中调用，不能同步关闭监听。
func (w *watches) fail(key watchKey, e *entry, err error) {
	w.d.OnWatchError(err)
	w.mu.Lock()
	if w.entries[key] == e {
		delete(w.entries, key)
	}
	alreadyDead := e.dead
	if !alreadyDead {
		e.dead = true
		w.bump(e)
	}
	w.mu.Unlock()
	if !alreadyDead {
		go w.retire(e)
	}
}

// retire 停止一个已从表中移除的目标：关闭监听并等重算循环退出。
func (w *watches) retire(e *entry) {
	e.closeWatchers()
	close(e.quit)
	<-e.finished
}

func (e *entry) closeWatchers() {
	for _, c := range e.closers {
		_ = c.Close()
	}
	e.closers = nil
}

// reap 定期停止没人轮询的目标。
func (w *watches) reap() {
	defer close(w.reaped)
	ticker := time.NewTicker(w.d.Idle / 2)
	defer ticker.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
		}
		var idle []*entry
		w.mu.Lock()
		for key, e := range w.entries {
			if e.waiting == 0 && time.Since(e.lastPoll) > w.d.Idle {
				delete(w.entries, key)
				e.dead = true
				idle = append(idle, e)
			}
		}
		w.mu.Unlock()
		for _, e := range idle {
			w.retire(e)
		}
	}
}

// close 停止全部监听。
func (w *watches) close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	all := make([]*entry, 0, len(w.entries))
	for key, e := range w.entries {
		delete(w.entries, key)
		e.dead = true
		w.bump(e)
		all = append(all, e)
	}
	w.mu.Unlock()
	close(w.stop)
	<-w.reaped
	for _, e := range all {
		w.retire(e)
	}
}

// fingerprint 计算目标当前状态的指纹：
// 已检出工作树取工作区状态（含 HEAD）序列化文本；未检出本地分支取该分支当前 HEAD 提交号。
func (w *watches) fingerprint(ctx context.Context, key watchKey, t gitview.Target) (string, error) {
	if !t.CheckedOut || t.Worktree == "" {
		targets, err := w.d.Targets.Targets(ctx, key.space, key.repo)
		if err != nil {
			return "", err
		}
		for _, item := range targets {
			if item.Name == key.target {
				return "branch:" + item.Head, nil
			}
		}
		return "branch:missing", nil
	}
	st, err := w.d.Reader.Status(ctx, t.Worktree)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return "", fmt.Errorf("编码状态失败：%w", err)
	}
	return string(data), nil
}

// watchDirs 返回需要监听的位置：只监听仓库元数据目录，不监听工作树。
//
// 提交、切换分支、暂存、合并都会动 .git 里的东西，监听它代价极低；
// 而工作区里改文件不动 .git，改成由界面在看的时候主动来问。
// 曾经递归监听整棵工作树：一份六万文件的工作树，一次状态检查约三百毫秒，
// 写代码时文件几乎每秒都在变，后台就一直做全盘扫描——整机卡顿而 CPU 不高，
// 时间全花在磁盘上。这条边界就是为此划的。
func watchDirs(t gitview.Target) []string {
	return []string{t.GitDir}
}
