package app

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	fileview "eucli-repodesk/internal/fileview/domain"
)

type fakeWatchCloser struct {
	closed atomic.Bool
}

func (c *fakeWatchCloser) Close() error {
	c.closed.Store(true)
	return nil
}

func TestChangesOnDemandWatchDebounceAndIdleRelease(t *testing.T) {
	var mu sync.Mutex
	var onChange func()
	var watchedDirs []string
	var closers []*fakeWatchCloser

	svc := New(Deps{
		Resolver: &fakeResolver{loc: fileview.SpaceLocation{
			Root: "/tmp/demo-folder",
		}},
		Watch: func(dir string, cb func(), _ func(error)) (io.Closer, error) {
			mu.Lock()
			defer mu.Unlock()
			watchedDirs = append(watchedDirs, dir)
			onChange = cb
			c := &fakeWatchCloser{}
			closers = append(closers, c)
			return c, nil
		},
		Debounce: 25 * time.Millisecond,
		PollWait: 2 * time.Second,
		Idle:     80 * time.Millisecond,
	})
	defer svc.Close()

	// 1. 首次长轮询（since=0）立即挂载按需监听并返回初始版本号 > 0。
	v1, err := svc.Changes(context.Background(), "sp1", "", fileview.ScopeSpace, "", 0)
	if err != nil || v1 == 0 {
		t.Fatalf("首次 Changes 应返回非零初始版本：v1=%d err=%v", v1, err)
	}
	mu.Lock()
	if len(watchedDirs) != 1 || watchedDirs[0] != "/tmp/demo-folder" {
		mu.Unlock()
		t.Fatalf("应仅监听当前目录：%+v", watchedDirs)
	}
	notify := onChange
	firstCloser := closers[0]
	mu.Unlock()

	// 2. 发起挂起长轮询，短时间内多次写入防抖合并为一次版本推进并唤醒。
	done := make(chan uint64, 1)
	go func() {
		v2, perr := svc.Changes(context.Background(), "sp1", "", fileview.ScopeSpace, "", v1)
		if perr == nil {
			done <- v2
		}
	}()
	time.Sleep(15 * time.Millisecond)
	notify()
	notify()
	notify()

	select {
	case v2 := <-done:
		if v2 <= v1 {
			t.Fatalf("文件变化后版本号应递增：v1=%d v2=%d", v1, v2)
		}
	case <-time.After(time.Second):
		t.Fatal("文件变化后长轮询未被及时唤醒")
	}

	// 3. 停止轮询后，空闲超过 Idle 自动卸载系统目录监听并关闭句柄。
	deadline := time.Now().Add(time.Second)
	for !firstCloser.closed.Load() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !firstCloser.closed.Load() {
		t.Fatal("离开目录停止轮询后，空闲监听必须自动关闭释放句柄")
	}
}

func TestChangesRejectsGitSnapshotScope(t *testing.T) {
	svc := New(Deps{
		Resolver: &fakeResolver{loc: fileview.SpaceLocation{
			Root:     "/tmp/ws",
			RepoRoot: "/tmp/ws/repo",
			Targets: []fileview.Target{
				{Name: "archive/ref", CheckedOut: false, Head: "abc1234"},
			},
		}},
		Watch: func(string, func(), func(error)) (io.Closer, error) {
			t.Fatal("未检出分支快照不应挂载磁盘目录监听")
			return &fakeWatchCloser{}, nil
		},
	})
	defer svc.Close()

	if _, err := svc.Changes(context.Background(), "sp1", "", fileview.ScopeTarget, "archive/ref", 0); err == nil {
		t.Fatal("未检出分支 Git 快照不支持磁盘目录监听，应明确返回错误")
	}
}
