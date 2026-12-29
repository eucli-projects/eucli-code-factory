package console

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
	"strings"
	"sync"
	"time"

	"eucli-repodesk/internal/infra/proclife"
	"eucli-repodesk/internal/infra/serviceprofile"
)

const (
	builtinReadyTimeout = 20 * time.Second
	builtinStopTimeout  = 5 * time.Second
)

// BuiltinServer 抽象桌面包内置 eucli-rdd 服务器的托管能力。
type BuiltinServer interface {
	Available() bool
	EnsureRunning(ctx context.Context) (Connection, error)
	Stop() error
}

// BundledServerName 返回同目录内置 eucli-rdd 可执行文件名。
func BundledServerName() string {
	if runtime.GOOS == "windows" {
		return "eucli-rdd.exe"
	}
	return "eucli-rdd"
}

// LocateBundledServer 查找与当前控制台后台同目录的 eucli-rdd 可执行文件。
// 若同目录不存在该程序，返回空串（表示当前运行环境未附带内置服务器）。
func LocateBundledServer() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	candidate := filepath.Join(filepath.Dir(self), BundledServerName())
	info, err := os.Stat(candidate)
	if err != nil || info.IsDir() {
		return ""
	}
	return candidate
}

// BuiltinManager 托管随桌面客户端一起分发的独立 eucli-rdd 子进程。
// 通过标准 HTTP + Key 与其通信，不耦合服务器内部业务代码。
type BuiltinManager struct {
	serverBin      string
	dataDir        string
	listenOverride string
	logger         *log.Logger

	mu   sync.Mutex
	proc *builtinProcess
	conn Connection
}

type builtinProcess struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	release func()
	done    chan struct{}
}

// NewBuiltinManager 创建内置服务器托管器（默认按服务画像固定端口监听）。serverBin 为空时视为不可用。
func NewBuiltinManager(serverBin, dataDir string, logger *log.Logger) *BuiltinManager {
	return NewBuiltinManagerWithListen(serverBin, dataDir, "", logger)
}

// NewBuiltinManagerWithListen 创建支持显式覆写监听地址的内置服务器托管器；
// listenOverride 为空时遵循数据目录服务画像（service-profile.json）中的固定端口。
func NewBuiltinManagerWithListen(serverBin, dataDir, listenOverride string, logger *log.Logger) *BuiltinManager {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &BuiltinManager{
		serverBin:      serverBin,
		dataDir:        dataDir,
		listenOverride: strings.TrimSpace(listenOverride),
		logger:         logger,
	}
}

func builtinServeArgs(dataDir, listenOverride string) []string {
	args := []string{"serve", "--data", dataDir}
	if override := strings.TrimSpace(listenOverride); override != "" {
		args = append(args, "--listen", override)
	}
	args = append(args, "--watch-stdin")
	return args
}

// Available 报告同目录内置 eucli-rdd 是否存在可用。
func (m *BuiltinManager) Available() bool {
	if m == nil || m.serverBin == "" {
		return false
	}
	info, err := os.Stat(m.serverBin)
	return err == nil && !info.IsDir()
}

// EnsureRunning 确保内置 eucli-rdd 正在运行，并返回其本机监听地址与持久化 Key。
func (m *BuiltinManager) EnsureRunning(ctx context.Context) (Connection, error) {
	if !m.Available() {
		return Connection{}, errors.New("未找到内置 eucli-rdd 服务器程序")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc != nil {
		select {
		case <-m.proc.done:
			m.proc = nil
			m.conn = Connection{}
		default:
			return m.conn, nil
		}
	}

	proc, conn, err := m.startLocked(ctx)
	if err != nil {
		return Connection{}, err
	}
	m.proc = proc
	m.conn = conn
	return conn, nil
}

// Stop 优雅停止内置 eucli-rdd（先关闭 stdin 触发 --watch-stdin 退出，超时后强制结束）。
func (m *BuiltinManager) Stop() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	p := m.proc
	m.proc = nil
	m.conn = Connection{}
	m.mu.Unlock()
	if p == nil {
		return nil
	}
	_ = p.stdin.Close()
	timer := time.NewTimer(builtinStopTimeout)
	defer timer.Stop()
	select {
	case <-p.done:
		return nil
	case <-timer.C:
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		<-p.done
		return nil
	}
}

func (m *BuiltinManager) startLocked(ctx context.Context) (*builtinProcess, Connection, error) {
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		return nil, Connection{}, fmt.Errorf("创建内置服务器数据目录 %s 失败：%w", m.dataDir, err)
	}
	args := builtinServeArgs(m.dataDir, m.listenOverride)
	if m.listenOverride != "" {
		m.logger.Printf("使用显式覆写监听地址启动内置 eucli-rdd：%s", m.listenOverride)
	}
	cmd := exec.Command(m.serverBin, args...)
	proclife.Configure(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, Connection{}, fmt.Errorf("创建内置服务器输入管道失败：%w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, Connection{}, fmt.Errorf("创建内置服务器输出管道失败：%w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, Connection{}, fmt.Errorf("创建内置服务器日志管道失败：%w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, Connection{}, fmt.Errorf("启动内置 eucli-rdd 失败：%w", err)
	}
	release, err := proclife.BindLifetime(cmd)
	if err != nil {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, Connection{}, fmt.Errorf("绑定内置 eucli-rdd 生命周期失败：%w", err)
	}

	var stderrTail tailBuffer
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			stderrTail.append(line)
			m.logger.Printf("[eucli-rdd] %s", line)
		}
	}()

	readyCh := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			var frame struct {
				Type   string `json:"type"`
				Server string `json:"server"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &frame); err == nil && frame.Type == "ready" && frame.Server != "" {
				select {
				case readyCh <- frame.Server:
				default:
				}
			}
		}
	}()

	proc := &builtinProcess{cmd: cmd, stdin: stdin, release: release, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		release()
		close(proc.done)
	}()

	waitTimer := time.NewTimer(builtinReadyTimeout)
	defer waitTimer.Stop()
	var serverURL string
	select {
	case serverURL = <-readyCh:
	case <-proc.done:
		return nil, Connection{}, fmt.Errorf("内置 eucli-rdd 启动后意外退出：%s", stderrTail.summary())
	case <-waitTimer.C:
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-proc.done
		return nil, Connection{}, fmt.Errorf("等待内置 eucli-rdd 就绪超时：%s", stderrTail.summary())
	case <-ctx.Done():
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-proc.done
		return nil, Connection{}, ctx.Err()
	}

	profile, err := serviceprofile.Load(m.dataDir)
	if err != nil {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-proc.done
		return nil, Connection{}, fmt.Errorf("读取内置服务器服务画像失败：%w", err)
	}
	return proc, Connection{Mode: ModeBuiltin, Server: serverURL, Key: profile.Key}, nil
}

type tailBuffer struct {
	mu    sync.Mutex
	lines []string
}

func (b *tailBuffer) append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	const maxLines = 12
	if len(b.lines) >= maxLines {
		b.lines = b.lines[1:]
	}
	b.lines = append(b.lines, line)
}

func (b *tailBuffer) summary() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) == 0 {
		return "无日志输出"
	}
	return strings.Join(b.lines, " | ")
}
