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

// Timeouts 是各命令的时限，以及等待实例就绪的上限与轮询间隔。
type Timeouts struct {
	Deps, Build, Start, Health, Stop, Test time.Duration
	SchemaVersion, Migrate                 time.Duration
	SeedVersion, Seed                      time.Duration
	Ready, HealthInterval                  time.Duration
}

// DefaultTimeouts 返回默认时限。
func DefaultTimeouts() Timeouts {
	return Timeouts{
		Deps: 10 * time.Minute, Build: 30 * time.Minute, Start: 2 * time.Minute,
		Health: 30 * time.Second, Stop: 2 * time.Minute, Test: 30 * time.Minute,
		SchemaVersion: 2 * time.Minute, Migrate: 30 * time.Minute,
		SeedVersion: 2 * time.Minute, Seed: 30 * time.Minute,
		Ready: 2 * time.Minute, HealthInterval: time.Second,
	}
}

// StepError 表示实例的某一步失败。
type StepError struct {
	Step   adapter.Command
	Reason string
}

func (e *StepError) Error() string { return fmt.Sprintf("%s 失败：%s", e.Step, e.Reason) }

// Steps 执行实例的各个步骤：准备目录、依赖、构建、schema 版本、迁移、启动、等待就绪、测试、停止。
// 实例测试与种子更新都由这些步骤组合而成。
type Steps struct {
	adapter      Adapter
	dirs         Dirs
	acquireBuild func(ctx context.Context) (release func(), err error)
	t            Timeouts
}

// NewSteps 创建实例步骤。acquireBuild 用于限制同时运行的构建数量。
func NewSteps(a Adapter, dirs Dirs, acquireBuild func(ctx context.Context) (func(), error), t Timeouts) *Steps {
	return &Steps{adapter: a, dirs: dirs, acquireBuild: acquireBuild, t: t}
}

// On 返回实例 c 上的步骤：按清单 m 调用适配器，命令的日志写入 logDir。
func (s *Steps) On(m adapter.Manifest, c adapter.Context, logDir string) Instance {
	return Instance{s: s, m: m, c: c, logDir: logDir}
}

// Instance 是一个实例上的步骤，清单、注入信息与日志目录已确定。只能通过 Steps.On 取得。
type Instance struct {
	s      *Steps
	m      adapter.Manifest
	c      adapter.Context
	logDir string
}

// Context 返回实例的注入信息。
func (i Instance) Context() adapter.Context { return i.c }

// LogDir 返回实例各步骤日志所在的目录。
func (i Instance) LogDir() string { return i.logDir }

// PrepareDirs 清空构建产物目录、数据根与日志目录，并确保依赖目录与快速构建目录存在。
func (i Instance) PrepareDirs() error {
	for _, p := range []string{i.c.Runtime.Build, i.c.Runtime.Instance, i.logDir} {
		if err := i.s.dirs.Reset(p); err != nil {
			return err
		}
	}
	return i.s.dirs.Ensure(i.c.Runtime.Deps, i.c.Runtime.QuickBuild)
}

// Deps 准备依赖。
func (i Instance) Deps(ctx context.Context) error {
	_, err := i.step(ctx, adapter.CmdDeps, i.s.t.Deps)
	return err
}

// Build 在构建名额内正式构建。
func (i Instance) Build(ctx context.Context) error {
	release, err := i.s.acquireBuild(ctx)
	if err != nil {
		return fmt.Errorf("等待构建名额时中断：%w", err)
	}
	defer release()
	_, err = i.step(ctx, adapter.CmdBuild, i.s.t.Build)
	return err
}

// SchemaVersion 取得构建产物的 schema 版本（D13）；not-applicable 时 applicable 为 false，应用没有 schema。
func (i Instance) SchemaVersion(ctx context.Context) (version int, applicable bool, err error) {
	out, err := i.run(ctx, adapter.CmdSchemaVersion, i.s.t.SchemaVersion)
	if err == nil {
		version, applicable, err = adapter.SchemaVersion(out)
	}
	if err != nil {
		return 0, false, &StepError{Step: adapter.CmdSchemaVersion, Reason: err.Error()}
	}
	return version, applicable, nil
}

// Migrate 以只迁移模式把数据根中的数据升级到构建产物的 schema 版本。
func (i Instance) Migrate(ctx context.Context) error {
	_, err := i.step(ctx, adapter.CmdMigrate, i.s.t.Migrate)
	return err
}

// SeedVersion 取得基线数据脚本的版本标识；契约 1 或命令返回 not-applicable 时 applicable 为 false。
func (i Instance) SeedVersion(ctx context.Context) (version string, applicable bool, err error) {
	if i.m.Contract == adapter.ContractV1 {
		return "", false, nil
	}
	out, err := i.run(ctx, adapter.CmdSeedVersion, i.s.t.SeedVersion)
	if err == nil {
		version, applicable, err = adapter.SeedVersion(out)
	}
	if err != nil {
		return "", false, &StepError{Step: adapter.CmdSeedVersion, Reason: err.Error()}
	}
	return version, applicable, nil
}

// Seed 对运行中的实例执行基线数据全量幂等校准；契约 1 时不做任何事。
func (i Instance) Seed(ctx context.Context) error {
	if i.m.Contract == adapter.ContractV1 {
		return nil
	}
	_, err := i.step(ctx, adapter.CmdSeed, i.s.t.Seed)
	return err
}

// Test 执行测试。
func (i Instance) Test(ctx context.Context) error {
	_, err := i.step(ctx, adapter.CmdTest, i.s.t.Test)
	return err
}

// Smoke 冒烟检查：启动实例、等待就绪，然后停止。
func (i Instance) Smoke(ctx context.Context) error {
	return i.WhileRunning(ctx, func(context.Context) error { return nil })
}

// WhileRunning 启动实例，等待就绪后执行 during；启动成功后无论结果如何都会停止实例。
// start 为 not-applicable 时应用没有实例，不等待就绪也不停止，直接执行 during。
func (i Instance) WhileRunning(ctx context.Context, during func(ctx context.Context) error) (err error) {
	started, err := i.step(ctx, adapter.CmdStart, i.s.t.Start)
	if err != nil {
		return err
	}
	if started.Status == adapter.StatusOK {
		defer func() {
			if serr := i.stop(ctx); serr != nil {
				err = errors.Join(err, serr)
			}
		}()
		if err := i.waitReady(ctx); err != nil {
			return err
		}
	}
	return during(ctx)
}

// stop 停止实例。停止不受调用方取消的影响：实例不能留在后台。
func (i Instance) stop(ctx context.Context) error {
	_, err := i.step(context.WithoutCancel(ctx), adapter.CmdStop, i.s.t.Stop)
	return err
}

// waitReady 轮询 health，直到实例就绪或超过等待上限。
func (i Instance) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(i.s.t.Ready)
	for {
		out, err := i.run(ctx, adapter.CmdHealth, i.s.t.Health)
		if err != nil {
			return &StepError{Step: adapter.CmdHealth, Reason: err.Error()}
		}
		if out.Status != adapter.StatusFailed {
			return nil
		}
		if time.Now().After(deadline) {
			return &StepError{Step: adapter.CmdHealth, Reason: fmt.Sprintf("%s 内未就绪：%s", i.s.t.Ready, out.Reason)}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(i.s.t.HealthInterval):
		}
	}
}

// step 执行一条命令，执行出错或结果为 failed 时返回 *StepError。
func (i Instance) step(ctx context.Context, cmd adapter.Command, timeout time.Duration) (adapter.Outcome, error) {
	out, err := i.run(ctx, cmd, timeout)
	if err != nil {
		return out, &StepError{Step: cmd, Reason: err.Error()}
	}
	if out.Status == adapter.StatusFailed {
		return out, &StepError{Step: cmd, Reason: out.Reason}
	}
	return out, nil
}

// run 执行一条命令，标准错误写入日志目录中以命令命名的日志。
func (i Instance) run(ctx context.Context, cmd adapter.Command, timeout time.Duration) (adapter.Outcome, error) {
	return i.s.adapter.Run(ctx, i.m, cmd, i.c, timeout, filepath.Join(i.logDir, string(cmd)+".log"))
}
