// Package process 启动外部进程：捕获输出、超时控制，超时或取消时结束整棵进程树。
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Spec 描述一次外部进程调用。Program 与 Shell 必须且只能提供一个。
type Spec struct {
	Program string   // 直接执行的程序
	Args    []string // Program 的参数
	Shell   string   // 通过系统 shell 执行的命令行
	Dir     string
	Env     []string      // 追加在当前进程环境变量之后，同名时以这里为准
	Timeout time.Duration // 0 表示不限时
	Stderr  io.Writer     // 为空时捕获到 Result.Stderr
}

// Result 是进程结束后的结果。
type Result struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
}

// ErrTimeout 表示进程超时，整棵进程树已被结束。
var ErrTimeout = errors.New("进程超时")

// waitDelay 是进程退出后等待输出管道关闭的上限：留在后台的子进程可能继承了管道。
const waitDelay = 2 * time.Second

// Run 运行进程直到结束。进程正常退出时（无论退出码）返回 nil 错误；
// 无法启动、超时或被取消时返回错误，此时整棵进程树已被结束。
// 进程正常退出后，它留在后台的子进程不受影响。
func Run(ctx context.Context, spec Spec) (Result, error) {
	if (spec.Program == "") == (spec.Shell == "") {
		return Result{}, errors.New("process: Program 与 Shell 必须且只能提供一个")
	}
	var cmd *exec.Cmd
	if spec.Shell != "" {
		cmd = shellCommand(spec.Shell)
	} else {
		cmd = exec.Command(spec.Program, spec.Args...)
	}
	cmd.Dir = spec.Dir
	cmd.Env = append(os.Environ(), spec.Env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if spec.Stderr != nil {
		cmd.Stderr = spec.Stderr
	}
	cmd.WaitDelay = waitDelay
	configure(cmd)

	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("启动 %s 失败：%w", describe(spec), err)
	}
	tree, err := attachTree(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return Result{}, fmt.Errorf("接管 %s 的进程树失败：%w", describe(spec), err)
	}
	defer tree.release()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var timeout <-chan time.Time
	if spec.Timeout > 0 {
		timer := time.NewTimer(spec.Timeout)
		defer timer.Stop()
		timeout = timer.C
	}

	select {
	case err := <-done:
		return finish(cmd, err, &stdout, &stderr, spec)
	case <-timeout:
		tree.kill()
		waitErr := <-done
		return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()},
			fmt.Errorf("%s 运行超过 %s：%w", describe(spec), spec.Timeout, errors.Join(ErrTimeout, waitErr))
	case <-ctx.Done():
		tree.kill()
		waitErr := <-done
		return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()},
			fmt.Errorf("%s 被取消：%w", describe(spec), errors.Join(ctx.Err(), waitErr))
	}
}

func finish(cmd *exec.Cmd, err error, stdout, stderr *bytes.Buffer, spec Spec) (Result, error) {
	res := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	var exitErr *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		res.ExitCode = cmd.ProcessState.ExitCode()
		return res, nil
	case errors.As(err, &exitErr):
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	default:
		return res, fmt.Errorf("等待 %s 结束失败：%w", describe(spec), err)
	}
}

func describe(spec Spec) string {
	if spec.Shell != "" {
		return fmt.Sprintf("命令 %q", spec.Shell)
	}
	return fmt.Sprintf("程序 %q", strings.TrimSpace(spec.Program+" "+strings.Join(spec.Args, " ")))
}
