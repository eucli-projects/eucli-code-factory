package app

import (
	"context"
	"fmt"
	"path/filepath"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	instance "eucli-code-factory/internal/instance/domain"
	seed "eucli-code-factory/internal/seed/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// UpdateResult 是一次种子更新的结果。
type UpdateResult struct {
	Applicable bool      `json:"applicable"`        // 应用有 schema：schema-version 不是 not-applicable
	UpToDate   bool      `json:"upToDate"`          // 最新种子的 schema 版本已不低于应用的 schema 版本
	Seed       *SeedInfo `json:"seed,omitempty"`    // 新生成的种子；没有生成时为空
	Skipped    string    `json:"skipped,omitempty"` // 没有生成新种子的原因
}

// UpdateLogDir 返回种子更新时各步骤日志所在的目录。
func UpdateLogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "seed") }

// Update 用 main 更新开发空间的种子（D16）：清理残留的临时目录；在源码仓库上用 main 的运行区、槽位与身份后缀
// 准备目录、依赖并正式构建，取得 schema 版本；应用没有 schema 或最新种子已不低于它时不生成。
// 否则把最新种子（没有则为空）复制到数据根，migrate 后冒烟，再把数据根存为新种子。
// 调用方保证同一开发空间同时只有一次种子更新，且期间 main 不会前进。
func (s *Service) Update(ctx context.Context, id space.ID) (UpdateResult, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return UpdateResult{}, err
	}
	dir := sp.Layout.Shared().Seeds
	if err := s.d.Store.ClearStaging(dir); err != nil {
		return UpdateResult{}, err
	}
	commit, err := s.mainCommit(ctx, sp)
	if err != nil {
		return UpdateResult{}, err
	}
	m, err := s.d.Manifests.LoadManifest(sp.Layout.SourceRepo())
	if err != nil {
		return UpdateResult{}, err
	}
	c, err := instance.AdapterContext(sp.Layout, space.MainCell(), branch.MainSlot, instance.MainSuffix, sp.Config.Ports, m.Ports)
	if err != nil {
		return UpdateResult{}, err
	}
	inst := s.d.Steps.On(m, c, UpdateLogDir(c))
	res, err := s.update(ctx, inst, dir, commit)
	if err != nil {
		return UpdateResult{}, fmt.Errorf("种子更新失败：%w（日志：%s）", err, inst.LogDir())
	}
	return res, nil
}

// mainCommit 检查源码仓库在 main 上，返回 main 当前的提交号：种子只用 main 的代码生成。
func (s *Service) mainCommit(ctx context.Context, sp spaceapp.Space) (string, error) {
	repo, main := sp.Layout.SourceRepo(), sp.Config.MainBranch
	current, err := s.d.Git.CurrentBranch(ctx, repo)
	if err != nil {
		return "", err
	}
	if current != main {
		return "", fmt.Errorf("源码仓库 %s 应在分支 %s 上，实际在 %s；种子只用 main 生成，请切回 %s", repo, main, current, main)
	}
	return s.d.Git.Head(ctx, repo)
}

// update 在 main 的实例上构建、判断是否需要新种子，需要时迁移、冒烟并保存。
func (s *Service) update(ctx context.Context, inst instanceapp.Instance, dir, commit string) (UpdateResult, error) {
	if err := inst.PrepareDirs(); err != nil {
		return UpdateResult{}, err
	}
	if err := inst.Deps(ctx); err != nil {
		return UpdateResult{}, err
	}
	if err := inst.Build(ctx); err != nil {
		return UpdateResult{}, err
	}
	version, applicable, err := inst.SchemaVersion(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	if !applicable {
		return UpdateResult{Skipped: "schema-version 为 not-applicable：应用没有 schema，不使用种子"}, nil
	}

	catalog, err := s.d.Store.LoadSeeds(dir)
	if err != nil {
		return UpdateResult{}, err
	}
	latest, ok := catalog.Latest()
	if ok && latest.Label.Schema >= version {
		return UpdateResult{Applicable: true, UpToDate: true, Skipped: fmt.Sprintf(
			"最新种子 %d 的 schema 版本 %d 不低于应用的 schema 版本 %d", latest.Number, latest.Label.Schema, version)}, nil
	}
	data := inst.Context().Runtime.Instance
	if ok {
		if err := s.d.Store.CopySeedData(dir, latest.Number, data); err != nil {
			return UpdateResult{}, err
		}
	}
	if err := inst.Migrate(ctx); err != nil {
		return UpdateResult{}, err
	}
	if err := inst.Smoke(ctx); err != nil {
		return UpdateResult{}, err
	}

	created := seed.Seed{Number: catalog.NextNumber(), Label: seed.Label{Schema: version, Commit: commit, Time: s.d.Now()}}
	if err := s.d.Store.SaveSeed(dir, created, data); err != nil {
		return UpdateResult{}, err
	}
	info := seedInfo(created)
	return UpdateResult{Applicable: true, Seed: &info}, nil
}
