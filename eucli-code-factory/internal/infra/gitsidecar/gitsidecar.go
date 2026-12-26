// Package gitsidecar 管理只读 Git 视图子进程 eucli-cfd-gitview：首次调用时启动，之后常驻复用；
// 经标准输入输出逐行交换 JSON，请求以 id 对应响应，可并发。
//
// 子进程意外退出时，在途请求全部报错，下一次调用重新启动；服务器关闭时结束子进程。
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
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"eucli-code-factory/internal/infra/proclife"
)

// ExecutableName 是子进程程序名，与 eucli-cfd 放在同一目录。
func ExecutableName() string {
	if runtime.GOOS == "windows" {
		return "eucli-cfd-gitview.exe"
	}
	return "eucli-cfd-gitview"
}

// Locate 返回与当前程序同目录的子进程路径；文件不存在时报错。
func Locate() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位服务器程序失败：%w", err)
	}
	path := filepath.Join(filepath.Dir(self), ExecutableName())
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("找不到 Git 视图程序 %s：%w", path, err)
	}
	return path, nil
}

// maxLine 是单行响应的上限：两个文件各 2 MiB，转义后可能翻倍，留足余量。
const maxLine = 64 << 20

// ErrClosed 表示客户端已关闭。
var ErrClosed = errors.New("Git 视图子进程已关闭")

// Client 是子进程的客户端，可并发使用。
type Client struct {
	program string
	logger  *log.Logger

	mu      sync.Mutex
	closed  bool
	proc    *process
	nextID  uint64
	pending map[uint64]chan reply
}

type reply struct {
	result json.RawMessage
	err    error
}

type process struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	release func() // 释放生命周期绑定（子进程退出后调用）
	done    chan struct{}
}

// New 创建客户端；子进程在第一次调用时才启动。logger 接收子进程的标准错误。
func New(program string, logger *log.Logger) *Client {
	return &Client{program: program, logger: logger, pending: map[uint64]chan reply{}}
}

// Call 调用子进程的 method，把结果解码到 out。
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	ch, id, err := c.send(method, params)
	if err != nil {
		return err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return r.err
		}
		if err := json.Unmarshal(r.result, out); err != nil {
			return fmt.Errorf("解析 Git 视图 %s 的结果失败：%w", method, err)
		}
		return nil
	case <-ctx.Done():
		c.forget(id)
		return ctx.Err()
	}
}

// send 确保子进程在运行，登记等待并写出一行请求。
func (c *Client) send(method string, params any) (chan reply, uint64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, 0, ErrClosed
	}
	if c.proc == nil {
		p, err := c.start()
		if err != nil {
			return nil, 0, err
		}
		c.proc = p
	}
	c.nextID++
	id := c.nextID
	line, err := json.Marshal(struct {
		ID     uint64 `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{id, method, params})
	if err != nil {
		return nil, 0, fmt.Errorf("编码 Git 视图请求失败：%w", err)
	}
	ch := make(chan reply, 1)
	c.pending[id] = ch
	if _, err := c.proc.stdin.Write(append(line, '\n')); err != nil {
		delete(c.pending, id)
		return nil, 0, fmt.Errorf("向 Git 视图子进程发送请求失败：%w", err)
	}
	return ch, id, nil
}

func (c *Client) forget(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, id)
}

// start 启动子进程与读取它输出的 goroutine。调用方持有 c.mu。
func (c *Client) start() (*process, error) {
	cmd := exec.Command(c.program)
	proclife.Configure(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("创建 Git 视图子进程输入管道失败：%w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("创建 Git 视图子进程输出管道失败：%w", err)
	}
	cmd.Stderr = c.logger.Writer()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 Git 视图子进程 %s 失败：%w", c.program, err)
	}
	release, err := proclife.BindLifetime(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("绑定 Git 视图子进程的生命周期失败：%w", err)
	}
	p := &process{cmd: cmd, stdin: stdin, release: release, done: make(chan struct{})}
	go c.read(p, stdout)
	return p, nil
}

// read 逐行读取响应并交给等待者；输出结束即视为子进程退出，在途请求全部报错。
func (c *Client) read(p *process, stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxLine)
	for scanner.Scan() {
		var r struct {
			ID     uint64          `json:"id"`
			OK     bool            `json:"ok"`
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			c.logger.Printf("Git 视图子进程输出了无法解析的一行：%v", err)
			continue
		}
		c.mu.Lock()
		ch, ok := c.pending[r.ID]
		delete(c.pending, r.ID)
		c.mu.Unlock()
		if !ok {
			continue
		}
		if r.OK {
			ch <- reply{result: r.Result}
		} else {
			ch <- reply{err: errors.New(r.Error)}
		}
	}
	exit := scanner.Err()
	if exit != nil {
		// 读不下去（如单行超限）时子进程可能卡在写输出上，必须结束它才能等到退出。
		_ = p.cmd.Process.Kill()
	}
	waitErr := p.cmd.Wait()
	p.release()
	if exit == nil {
		exit = waitErr
	}
	c.mu.Lock()
	if c.proc == p {
		c.proc = nil
	}
	failed := c.pending
	c.pending = map[uint64]chan reply{}
	closing := c.closed
	c.mu.Unlock()
	if !closing {
		c.logger.Printf("Git 视图子进程退出：%v", exit)
	}
	exitErr := errors.New("Git 视图子进程退出")
	if exit != nil {
		exitErr = fmt.Errorf("Git 视图子进程退出：%w", exit)
	}
	for _, ch := range failed {
		ch <- reply{err: exitErr}
	}
	close(p.done)
}

// Close 关闭子进程的标准输入让它退出，并等待退出完成。
func (c *Client) Close() error {
	c.mu.Lock()
	c.closed = true
	p := c.proc
	c.mu.Unlock()
	if p == nil {
		return nil
	}
	_ = p.stdin.Close()
	<-p.done
	return nil
}
