// Package app 实现实例测试：准备依赖、正式构建、准备种子数据、启动、等待就绪、测试、停止。
package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
)

// Adapter 执行适配器命令。
type Adapter interface {
	Run(ctx context.Context, m adapter.Manifest, cmd adapter.Command, c adapter.Context,
		timeout time.Duration, logPath string) (adapter.Outcome, error)
}

// Dirs 操作运行区目录。
type Dirs interface {
	Ensure(paths ...string) error
	Reset(path string) error
}

// SeedPreparer 在构建之后、启动之前为实例准备数据根中的种子数据。调用时数据根已被清空。
type SeedPreparer interface {
	Prepare(ctx context.Context, m adapter.Manifest, c adapter.Context) error
}

// Timeouts 是各命令的时限，以及等待实例就绪的上限与轮询间隔。
type Timeouts struct {
	Deps, Build, Start, Health, Stop, Test time.Duration
	Ready, HealthInterval                  time.Duration
}

// DefaultTimeouts 返回默认时限。
func DefaultTimeouts() Timeouts {
	return Timeouts{
		Deps: 10 * time.Minute, Build: 30 * time.Minute, Start: 2 * time.Minute,
		Health: 30 * time.Second, Stop: 2 * time.Minute, Test: 30 * time.Minute,
		Ready: 2 * time.Minute, HealthInterval: time.Second,
	}
}

// StepError 表示实例测试在某一步失败。
type StepError struct {
	Step   adapter.Command
	Reason string
}

func (e *StepError) Error() string { return fmt.Sprintf("%s 失败：%s", e.Step, e.Reason) }

// Tester 执行实例测试。
type Tester struct {
	adapter      Adapter
	dirs         Dirs
	seeds        SeedPreparer
	acquireBuild func(ctx context.Context) (release func(), err error)
	t            Timeouts
}

// NewTester 创建实例测试执行者。seeds 准备实例启动时的种子数据；acquireBuild 用于限制同时运行的构建数量。
func NewTester(a Adapter, dirs Dirs, seeds SeedPreparer, acquireBuild func(ctx context.Context) (func(), error), t Timeouts) *Tester {
	return &Tester{adapter: a, dirs: dirs, seeds: seeds, acquireBuild: acquireBuild, t: t}
}

// LogDir 返回实例测试日志所在的目录。
func LogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "verify") }

// Run 执行一次实例测试，全部通过时返回 nil。启动成功后无论结果如何都会停止实例。
func (t *Tester) Run(ctx context.Context, m adapter.Manifest, c adapter.Context) (err error) {
	logDir := LogDir(c)
	for _, p := range []string{c.Runtime.Build, c.Runtime.Instance, logDir} {
		if err := t.dirs.Reset(p); err != nil {
			return err
		}
	}
	if err := t.dirs.Ensure(c.Runtime.Deps, c.Runtime.QuickBuild); err != nil {
		return err
	}

	step := func(cmd adapter.Command, timeout time.Duration) (adapter.Outcome, error) {
		out, err := t.adapter.Run(ctx, m, cmd, c, timeout, filepath.Join(logDir, string(cmd)+".log"))
		if err != nil {
			return out, &StepError{Step: cmd, Reason: err.Error()}
		}
		if out.Status == adapter.StatusFailed {
			return out, &StepError{Step: cmd, Reason: out.Reason}
		}
		return out, nil
	}

	if _, err := step(adapter.CmdDeps, t.t.Deps); err != nil {
		return err
	}
	release, err := t.acquireBuild(ctx)
	if err != nil {
		return fmt.Errorf("等待构建名额时中断：%w", err)
	}
	_, err = step(adapter.CmdBuild, t.t.Build)
	release()
	if err != nil {
		return err
	}
	if err := t.seeds.Prepare(ctx, m, c); err != nil {
		return err
	}

	started, err := step(adapter.CmdStart, t.t.Start)
	if err != nil {
		return err
	}
	if started.Status == adapter.StatusOK {
		defer func() {
			// 停止实例不受测试过程取消的影响：实例不能留在后台。
			stopCtx := context.WithoutCancel(ctx)
			out, serr := t.adapter.Run(stopCtx, m, adapter.CmdStop, c, t.t.Stop, filepath.Join(logDir, "stop.log"))
			if serr == nil && out.Status == adapter.StatusFailed {
				serr = errors.New(out.Reason)
			}
			if serr != nil {
				err = errors.Join(err, &StepError{Step: adapter.CmdStop, Reason: serr.Error()})
			}
		}()
		if err := t.waitReady(ctx, m, c, logDir); err != nil {
			return err
		}
	}

	_, err = step(adapter.CmdTest, t.t.Test)
	return err
}

// waitReady 轮询 health，直到实例就绪或超过等待上限。
func (t *Tester) waitReady(ctx context.Context, m adapter.Manifest, c adapter.Context, logDir string) error {
	deadline := time.Now().Add(t.t.Ready)
	for {
		out, err := t.adapter.Run(ctx, m, adapter.CmdHealth, c, t.t.Health, filepath.Join(logDir, "health.log"))
		if err != nil {
			return &StepError{Step: adapter.CmdHealth, Reason: err.Error()}
		}
		if out.Status != adapter.StatusFailed {
			return nil
		}
		if time.Now().After(deadline) {
			return &StepError{Step: adapter.CmdHealth, Reason: fmt.Sprintf("%s 内未就绪：%s", t.t.Ready, out.Reason)}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(t.t.HealthInterval):
		}
	}
}
