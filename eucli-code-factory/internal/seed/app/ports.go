package app

import (
	"context"

	adapter "eucli-code-factory/internal/adapter/domain"
	seed "eucli-code-factory/internal/seed/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// Reader 读取种子目录（共享区 seeds\）中的种子。
type Reader interface {
	// LoadSeeds 列出种子目录 dir 中的全部种子。
	LoadSeeds(dir string) (seed.Catalog, error)
	// CopySeedData 校验指纹后，把种子目录 dir 中第 number 号种子的数据复制到已存在的空目录 dest。
	CopySeedData(dir string, number int, dest string) error
}

// Store 读写种子目录中的种子。
type Store interface {
	Reader
	// SaveSeed 把目录 src 的内容保存为种子目录 dir 中的种子 s，计算数据指纹并返回保存后的完整种子。
	SaveSeed(dir string, s seed.Seed, src string) (seed.Seed, error)
	// ClearStaging 删除种子目录 dir 中保存种子时残留的临时目录。
	ClearStaging(dir string) error
}

// Spaces 打开开发空间。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
}

// Manifests 读取工作树中的适配器清单。
type Manifests interface {
	LoadManifest(worktree string) (adapter.Manifest, error)
}

// Git 读取源码仓库所在的分支与当前提交。
type Git interface {
	CurrentBranch(ctx context.Context, dir string) (string, error)
	Head(ctx context.Context, dir string) (string, error)
}
