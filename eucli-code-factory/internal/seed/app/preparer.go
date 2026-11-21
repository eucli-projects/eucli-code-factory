// Package app 实现种子的用例：实例测试启动前按选用规则准备种子数据并判定是否需要校准，main 前进后更新种子，从零重铸，列出种子。
package app

import (
	"context"

	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
)

// Preparer 为实例测试准备种子数据，实现 instanceapp.SeedPreparer。
type Preparer struct {
	store Reader
}

var _ instanceapp.SeedPreparer = (*Preparer)(nil)

// NewPreparer 创建种子准备者。
func NewPreparer(s Reader) *Preparer {
	return &Preparer{store: s}
}

// Prepare 按选用规则准备数据根：取得 schema 版本与基线脚本版本，schema 不适用时不做任何事；
// 适用时把 schema 版本不高于它的序号最大的种子校验指纹并复制到数据根，没有符合的种子时数据根保持为空；
// 返回实例就绪后是否需要调用 seed 命令校准基线数据。调用时数据根必须已被清空。
func (p *Preparer) Prepare(ctx context.Context, inst instanceapp.Instance) (bool, error) {
	version, applicable, err := inst.SchemaVersion(ctx)
	if err != nil {
		return false, err
	}
	if !applicable {
		return false, nil
	}
	seedVer, hasSeedVer, err := inst.SeedVersion(ctx)
	if err != nil {
		return false, err
	}

	c := inst.Context()
	catalog, err := p.store.LoadSeeds(c.Shared.Seeds)
	if err != nil {
		return false, err
	}
	chosen, ok := catalog.Select(version)
	if ok {
		if err := p.store.CopySeedData(c.Shared.Seeds, chosen.Number, c.Runtime.Instance); err != nil {
			return false, err
		}
	}
	return seed.NeedsCalibration(chosen, ok, seedVer, hasSeedVer), nil
}
