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

// UpdateResult 是一次种子更新或重铸的结果。
type UpdateResult struct {
	Applicable bool      `json:"applicable"`        // 应用有 schema：schema-version 不是 not-applicable
	UpToDate   bool      `json:"upToDate"`          // 最新种子的 schema 版本与基线脚本版本均无需更新
	Seed       *SeedInfo `json:"seed,omitempty"`    // 新生成的种子；没有生成时为空
	Skipped    string    `json:"skipped,omitempty"` // 没有生成新种子的原因
}

// UpdateLogDir 返回种子更新或重铸时各步骤日志所在的目录。
func UpdateLogDir(c adapter.Context) string { return filepath.Join(c.Runtime.Tools, "seed") }

// Update 用 main 常规更新开发空间的种子（迁移 + 幂等全校准）：
// 清理残留临时目录，在源码仓库上正式构建并取得 schema 版本与基线脚本版本；
// 需要更新时，校验并复制最新种子（没有则为空）到数据根，migrate 后启动就绪、按需调用 seed 校准、停止，再存为新种子。
// 调用方保证同一开发空间同时只有一次种子更新/重铸，且期间 main 不会前进。
func (s *Service) Update(ctx context.Context, id space.ID) (UpdateResult, error) {
	return s.generate(ctx, id, false)
}

// Rebuild 用 main 从零重铸开发空间的种子：跳过复制旧种子，直接从空数据根起步执行迁移、启动就绪、按需调用 seed 校准、停止，
// 再计算指纹并存为下一个序号的新种子。用于现有种子损坏、指纹校验失败或清理历史残留。
func (s *Service) Rebuild(ctx context.Context, id space.ID) (UpdateResult, error) {
	return s.generate(ctx, id, true)
}

func (s *Service) generate(ctx context.Context, id space.ID, rebuild bool) (UpdateResult, error) {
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
	res, err := s.runGenerate(ctx, inst, dir, commit, rebuild)
	if err != nil {
		action := "种子更新失败"
		if rebuild {
			action = "种子重铸失败"
		}
		return UpdateResult{}, fmt.Errorf("%s：%w（日志：%s）", action, err, inst.LogDir())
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

// runGenerate 在 main 的实例上构建、判断是否需要新种子，需要时迁移、启动就绪、按需校准并保存。
func (s *Service) runGenerate(ctx context.Context, inst instanceapp.Instance, dir, commit string, rebuild bool) (UpdateResult, error) {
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
	seedVer, hasSeedVer, err := inst.SeedVersion(ctx)
	if err != nil {
		return UpdateResult{}, err
	}

	catalog, err := s.d.Store.LoadSeeds(dir)
	if err != nil {
		return UpdateResult{}, err
	}
	latest, ok := catalog.Latest()
	if !rebuild {
		need, skipped := seed.NeedsUpdate(latest, ok, version, seedVer, hasSeedVer)
		if !need {
			return UpdateResult{Applicable: true, UpToDate: true, Skipped: skipped}, nil
		}
	}

	data := inst.Context().Runtime.Instance
	if !rebuild && ok {
		if err := s.d.Store.CopySeedData(dir, latest.Number, data); err != nil {
			return UpdateResult{}, err
		}
	}
	if err := inst.Migrate(ctx); err != nil {
		return UpdateResult{}, err
	}
	if hasSeedVer {
		if err := inst.WhileRunning(ctx, inst.Seed); err != nil {
			return UpdateResult{}, err
		}
	} else {
		if err := inst.Smoke(ctx); err != nil {
			return UpdateResult{}, err
		}
	}

	mode := seed.ModeMigrate
	if rebuild {
		mode = seed.ModeRebuild
	}
	created := seed.Seed{
		Number: catalog.NextNumber(),
		Label: seed.Label{
			Schema:      version,
			SeedVersion: seedVer,
			Mode:        mode,
			Commit:      commit,
			Time:        s.d.Now(),
		},
	}
	saved, err := s.d.Store.SaveSeed(dir, created, data)
	if err != nil {
		return UpdateResult{}, err
	}
	info := seedInfo(saved)
	return UpdateResult{Applicable: true, Seed: &info}, nil
}
