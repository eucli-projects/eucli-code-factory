// Package app 实现种子的用例：实例测试启动前按选用规则准备种子数据。
package app

import (
	"context"
	"path/filepath"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
)

// Adapter 执行适配器命令。
type Adapter interface {
	Run(ctx context.Context, m adapter.Manifest, cmd adapter.Command, c adapter.Context,
		timeout time.Duration, logPath string) (adapter.Outcome, error)
}

// Store 读取种子目录（共享区 seeds\）中的种子。
type Store interface {
	// LoadSeeds 列出种子目录 dir 中的全部种子。
	LoadSeeds(dir string) (seed.Catalog, error)
	// CopySeedData 把种子目录 dir 中第 number 号种子的数据复制到已存在的空目录 dest。
	CopySeedData(dir string, number int, dest string) error
}

// DefaultSchemaVersionTimeout 是 schema-version 命令的默认时限。
const DefaultSchemaVersionTimeout = 2 * time.Minute

// Preparer 为实例测试准备种子数据，实现 instanceapp.SeedPreparer。
type Preparer struct {
	adapter              Adapter
	store                Store
	schemaVersionTimeout time.Duration
}

// NewPreparer 创建种子准备者。
func NewPreparer(a Adapter, s Store, schemaVersionTimeout time.Duration) *Preparer {
	return &Preparer{adapter: a, store: s, schemaVersionTimeout: schemaVersionTimeout}
}

// Prepare 按选用规则（D15）准备数据根：调用 schema-version，不适用时不做任何事；
// 适用时把 schema 版本不高于它的序号最大的种子复制到数据根，没有符合的种子时数据根保持为空。
// 调用时数据根必须已被清空。schema-version 的日志与实例测试的其他步骤放在一起。
func (p *Preparer) Prepare(ctx context.Context, m adapter.Manifest, c adapter.Context) error {
	logPath := filepath.Join(instanceapp.LogDir(c), string(adapter.CmdSchemaVersion)+".log")
	out, err := p.adapter.Run(ctx, m, adapter.CmdSchemaVersion, c, p.schemaVersionTimeout, logPath)
	var (
		version    int
		applicable bool
	)
	if err == nil {
		version, applicable, err = adapter.SchemaVersion(out)
	}
	if err != nil {
		return &instanceapp.StepError{Step: adapter.CmdSchemaVersion, Reason: err.Error()}
	}
	if !applicable {
		return nil
	}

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
