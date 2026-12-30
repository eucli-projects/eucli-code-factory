package app

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	fileview "eucli-repodesk/internal/fileview/domain"
)

const (
	defaultFileWatchDebounce = 300 * time.Millisecond
	defaultFileWatchPollWait = 25 * time.Second
	defaultFileWatchIdle     = 15 * time.Second
)

// Watch 递归监听磁盘目录：有文件或子目录增删改时调用 onChange；监听异常中止时调用一次 onFail。
type Watch func(dir string, onChange func(), onFail func(error)) (io.Closer, error)

type fileWatchKey struct {
	space  string
	repo   string
	scope  fileview.Scope
	target string
}

// fileWatches 按需管理正在被文件页浏览的本地目录监听：
// 1. 只有收到该目录的 Changes 长轮询时才挂载系统级目录监听；
// 2. 收到变化后防抖合并为一次版本号推进并唤醒全部等待者；
// 3. 离开页面没人继续轮询后，空闲超过 Idle 自动卸载监听并释放句柄。
type fileWatches struct {
	watch        Watch
	debounce     time.Duration
	pollWait     time.Duration
	idle         time.Duration
	onWatchError func(error)
	version      atomic.Uint64

	mu      sync.Mutex
	entries map[fileWatchKey]*fileWatchEntry
	closed  bool
	stop    chan struct{}
	reaped  chan struct{}
}

type fileWatchEntry struct {
	dir      string
	closer   io.Closer
	signal   chan struct{}
	quit     chan struct{}
	finished chan struct{}

	version  uint64
	changed  chan struct{}
	lastPoll time.Time
	waiting  int
	dead     bool
}

func newFileWatches(d Deps) *fileWatches {
	if d.Watch == nil {
		return nil
	}
	debounce := d.Debounce
	if debounce <= 0 {
		debounce = defaultFileWatchDebounce
	}
	pollWait := d.PollWait
	if pollWait <= 0 {
		pollWait = defaultFileWatchPollWait
	}
	idle := d.Idle
	if idle <= 0 {
		idle = defaultFileWatchIdle
	}
	onErr := d.OnWatchError
	if onErr == nil {
		onErr = func(error) {}
	}
	w := &fileWatches{
		watch:        d.Watch,
		debounce:     debounce,
		pollWait:     pollWait,
		idle:         idle,
		onWatchError: onErr,
		entries:      map[fileWatchKey]*fileWatchEntry{},
		stop:         make(chan struct{}),
		reaped:       make(chan struct{}),
	}
	go w.reap()
	return w
}

func (w *fileWatches) poll(ctx context.Context, key fileWatchKey, dir string, since uint64) (uint64, error) {
	e, err := w.ensure(key, dir)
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

	timer := time.NewTimer(w.pollWait)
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

func (w *fileWatches) ensure(key fileWatchKey, dir string) (*fileWatchEntry, error) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil, fmt.Errorf("文件视图监听服务已关闭")
	}
	if e, ok := w.entries[key]; ok && !e.dead && e.dir == dir {
		w.mu.Unlock()
		return e, nil
	}
	w.mu.Unlock()

	e := &fileWatchEntry{
		dir:      dir,
		signal:   make(chan struct{}, 1),
		quit:     make(chan struct{}),
		finished: make(chan struct{}),
		changed:  make(chan struct{}),
		lastPoll: time.Now(),
	}
	closer, err := w.watch(dir, e.notify, func(err error) { w.fail(key, e, err) })
	if err != nil {
		return nil, err
	}
	e.closer = closer

	w.mu.Lock()
	if old, ok := w.entries[key]; (ok && !old.dead && old.dir == dir) || w.closed {
		w.mu.Unlock()
		_ = e.closer.Close()
		if w.closed {
			return nil, fmt.Errorf("文件视图监听服务已关闭")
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
	go w.run(e)
	return e, nil
}

func (e *fileWatchEntry) notify() {
	select {
	case e.signal <- struct{}{}:
	default:
	}
}

func (w *fileWatches) run(e *fileWatchEntry) {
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
		case <-time.After(w.debounce):
		}
		select {
		case <-e.signal:
		default:
		}
		w.mu.Lock()
		if !e.dead {
			w.bump(e)
		}
		w.mu.Unlock()
	}
}

func (w *fileWatches) bump(e *fileWatchEntry) {
	e.version = w.version.Add(1)
	close(e.changed)
	e.changed = make(chan struct{})
}

func (w *fileWatches) fail(key fileWatchKey, e *fileWatchEntry, err error) {
	w.onWatchError(err)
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

func (w *fileWatches) retire(e *fileWatchEntry) {
	if e.closer != nil {
		_ = e.closer.Close()
		e.closer = nil
	}
	close(e.quit)
	<-e.finished
}

func (w *fileWatches) reap() {
	defer close(w.reaped)
	interval := w.idle / 2
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
		}
		var idle []*fileWatchEntry
		w.mu.Lock()
		for key, e := range w.entries {
			if e.waiting == 0 && time.Since(e.lastPoll) > w.idle {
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

func (w *fileWatches) close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	all := make([]*fileWatchEntry, 0, len(w.entries))
	for key, e := range w.entries {
		delete(w.entries, key)
		if !e.dead {
			e.dead = true
			w.bump(e)
		}
		all = append(all, e)
	}
	w.mu.Unlock()

	close(w.stop)
	<-w.reaped
	for _, e := range all {
		w.retire(e)
	}
}
