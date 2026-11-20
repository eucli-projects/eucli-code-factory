// Package app 实现种子的用例：实例测试启动前按选用规则准备种子数据，main 前进后更新种子，列出种子。
package app

import (
	"context"

	instanceapp "eucli-code-factory/internal/instance/app"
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

// Prepare 按选用规则（D15）准备数据根：取得 schema 版本，不适用时不做任何事；
// 适用时把 schema 版本不高于它的序号最大的种子复制到数据根，没有符合的种子时数据根保持为空。
// 调用时数据根必须已被清空。
func (p *Preparer) Prepare(ctx context.Context, inst instanceapp.Instance) error {
	version, applicable, err := inst.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	if !applicable {
		return nil
	}

	c := inst.Context()
	catalog, err := p.store.LoadSeeds(c.Shared.Seeds)
	if err != nil {
		return err
	}
	chosen, ok := catalog.Select(version)
	if !ok {
		return nil
	}
	return p.store.CopySeedData(c.Shared.Seeds, chosen.Number, c.Runtime.Instance)
}
