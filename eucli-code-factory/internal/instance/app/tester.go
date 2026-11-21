// Package app 实现实例的步骤，以及由它们组成的实例测试：准备依赖、正式构建、准备种子数据、启动、等待就绪、测试、停止。
package app

import (
	"context"
	"path/filepath"

	adapter "eucli-code-factory/internal/adapter/domain"
)

// SeedPreparer 在构建之后、启动之前为实例准备数据根中的种子数据，并返回实例就绪后是否需要调用 seed 校准。
// 调用时数据根已被清空。
type SeedPreparer interface {
	Prepare(ctx context.Context, inst Instance) (needSeed bool, err error)
}

// Tester 执行实例测试。
type Tester struct {
	steps *Steps
	seeds SeedPreparer
}

// NewTester 创建实例测试执行者。seeds 准备实例启动时的种子数据。
func NewTester(steps *Steps, seeds SeedPreparer) *Tester {
	return &Tester{steps: steps, seeds: seeds}
}

// LogDir 返回实例测试日志所在的目录。
func LogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "verify") }

// Run 执行一次实例测试，全部通过时返回 nil。启动成功后无论结果如何都会停止实例。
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
	needSeed, err := t.seeds.Prepare(ctx, inst)
	if err != nil {
		return err
	}
	return inst.WhileRunning(ctx, func(ctx context.Context) error {
		if needSeed {
			if err := inst.Seed(ctx); err != nil {
				return err
			}
		}
		return inst.Test(ctx)
	})
}
