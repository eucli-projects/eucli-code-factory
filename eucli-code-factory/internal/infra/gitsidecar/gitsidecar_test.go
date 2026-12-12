package gitsidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// 测试程序自己充当子进程替身：设置了这个环境变量时，TestMain 转去运行 fakeSidecar。
const fakeEnv = "GITSIDECAR_FAKE"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		fakeSidecar()
		return
	}
	os.Exit(m.Run())
}

// fakeSidecar 的方法：echo 原样返回参数；fail 返回错误；crash 立即退出；slow 等 200ms 再回。
func fakeSidecar() {
	out := bufio.NewWriter(os.Stdout)
	var mu sync.Mutex
	var wg sync.WaitGroup
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var req struct {
			ID     uint64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			os.Exit(2)
		}
		if req.Method == "crash" {
			os.Exit(3)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if req.Method == "slow" {
				time.Sleep(200 * time.Millisecond)
			}
			resp := map[string]any{"id": req.ID, "ok": true, "result": req.Params}
			if req.Method == "fail" {
				resp = map[string]any{"id": req.ID, "ok": false, "error": "故意失败"}
			}
			line, _ := json.Marshal(resp)
			mu.Lock()
			defer mu.Unlock()
			_, _ = out.Write(append(line, '\n'))
			_ = out.Flush()
		}()
	}
	wg.Wait()
}

func newFake(t *testing.T) *Client {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "1")
	c := New(self, log.New(io.Discard, "", 0))
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestCallRoundTripAndConcurrency(t *testing.T) {
	c := newFake(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			method := "echo"
			if i%3 == 0 {
				method = "slow"
			}
			var got struct{ N int }
			if err := c.Call(ctx, method, map[string]int{"N": i}, &got); err != nil {
				errs <- err
				return
			}
			if got.N != i {
				errs <- fmt.Errorf("请求 %d 收到了 %d 的结果", i, got.N)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCallReportsSidecarError(t *testing.T) {
	c := newFake(t)
	var out any
	err := c.Call(context.Background(), "fail", nil, &out)
	if err == nil || !strings.Contains(err.Error(), "故意失败") {
		t.Fatalf("应带回子进程的错误，实际 %v", err)
	}
}

func TestCrashFailsPendingAndRestarts(t *testing.T) {
	c := newFake(t)
	ctx := context.Background()
	slow := make(chan error, 1)
	go func() {
		var out any
		slow <- c.Call(ctx, "slow", 1, &out)
	}()
	time.Sleep(50 * time.Millisecond)
	var out any
	if err := c.Call(ctx, "crash", nil, &out); err == nil {
		t.Fatal("子进程崩溃时应报错")
	}
	select {
	case err := <-slow:
		if err == nil {
			t.Fatal("崩溃时在途的请求应报错")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("崩溃后在途请求没有结束")
	}
	var got int
	if err := c.Call(ctx, "echo", 7, &got); err != nil || got != 7 {
		t.Fatalf("崩溃后应自动重启，实际 %v %v", got, err)
	}
}

func TestCallHonorsContextAndClose(t *testing.T) {
	c := newFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	var out any
	if err := c.Call(ctx, "slow", 1, &out); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("应因超时返回，实际 %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(context.Background(), "echo", 1, &out); !errors.Is(err, ErrClosed) {
		t.Fatalf("关闭后应返回 ErrClosed，实际 %v", err)
	}
}
