// Package app 实现实例的步骤，以及由它们组成的门禁实例测试与开发期送水送电操作。
package app

import (
	"context"
	"encoding/json"
	"path/filepath"

	adapter "eucli-code-factory/internal/adapter/domain"
)

// Tester 执行门禁实例测试（分支自测与集成测试）。
type Tester struct {
	steps *Steps
}

// NewTester 创建实例测试执行者。
func NewTester(steps *Steps) *Tester {
	return &Tester{steps: steps}
}

// LogDir 返回门禁实例测试日志所在的目录。
func LogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "verify") }

// SeedLogDir 返回开发期 data seed 日志所在的目录。
func SeedLogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "seed") }

// DebugLogDir 返回开发期调试实例启停日志所在的目录。
func DebugLogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "instance") }

// Run 执行一次门禁实例测试，全部通过时返回 nil。
// 从空数据根起步，构建后启动并等待就绪、按当前分支脚本执行 seed、执行 test，无论成败都停止实例。
func (t *Tester) Run(ctx context.Context, m adapter.Manifest, c adapter.Context) error {
	inst := t.steps.On(m, c, LogDir(c))
	if err := inst.PrepareDirs(); err != nil {
		return err
	}
	if err := inst.Deps(ctx); err != nil {
		return err
	}
	if err := inst.Build(ctx); err != nil {
		return err
	}
	return inst.WhileRunning(ctx, func(ctx context.Context) error {
		if _, err := inst.Seed(ctx); err != nil {
			return err
		}
		return inst.Test(ctx)
	})
}

// RunDataSeed 在开发期清空数据根并按当前分支的 seed 脚本生成基线数据（完成后停止实例）。
func (t *Tester) RunDataSeed(ctx context.Context, m adapter.Manifest, c adapter.Context) (applicable bool, err error) {
	inst := t.steps.On(m, c, SeedLogDir(c))
	if err := inst.PrepareDirs(); err != nil {
		return false, err
	}
	if err := inst.Deps(ctx); err != nil {
		return false, err
	}
	if err := inst.Build(ctx); err != nil {
		return false, err
	}
	err = inst.WhileRunning(ctx, func(ctx context.Context) error {
		var serr error
		applicable, serr = inst.Seed(ctx)
		return serr
	})
	return applicable, err
}

// StartDebug 在开发期构建并启动调试实例挂在后台运行；withSeed 为真时先清空数据根并在就绪后执行 seed。
func (t *Tester) StartDebug(ctx context.Context, m adapter.Manifest, c adapter.Context, withSeed bool) (applicable bool, startData json.RawMessage, err error) {
	inst := t.steps.On(m, c, DebugLogDir(c))
	if withSeed {
		if err := inst.PrepareDirs(); err != nil {
			return false, nil, err
		}
	} else {
		if err := inst.PrepareKeepData(); err != nil {
			return false, nil, err
		}
	}
	if err := inst.Deps(ctx); err != nil {
		return false, nil, err
	}
	if err := inst.Build(ctx); err != nil {
		return false, nil, err
	}
	return inst.StartAndKeepRunning(ctx, withSeed)
}

// StopDebug 停止分支的调试实例。
func (t *Tester) StopDebug(ctx context.Context, m adapter.Manifest, c adapter.Context) error {
	return t.steps.On(m, c, DebugLogDir(c)).Stop(ctx)
}
