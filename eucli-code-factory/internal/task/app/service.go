// Package app 实现管理区任务的轻量生命周期：顺延编号建目录、列出任务与安全归档（拦截仍有活跃分支的任务）。
// 任务目录内的文档编写与独立 Git 提交完全由人与 AI 自由掌控，本服务不介入。
package app

import (
	"fmt"
	"strings"

	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
	task "eucli-code-factory/internal/task/domain"
)

// Spaces 提供打开开发空间与按开发空间串行化的能力。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
	Serialize(id space.ID, fn func() error) error
}

// ActiveBranches 查询指定任务下尚未收尾（仍在登记表中）的活跃分支。
type ActiveBranches interface {
	BranchesForTask(spaceRoot, taskName string) ([]string, error)
}

// Dirs 提供管理区目录的读写与移动能力。
type Dirs interface {
	Ensure(paths ...string) error
	Exists(path string) (bool, error)
	ListDirs(path string) ([]string, error)
	Move(src, dst string) error
}

// Deps 汇集任务用例依赖的外部能力。
type Deps struct {
	Spaces   Spaces
	Branches ActiveBranches
	Dirs     Dirs
}

// Service 管理开发空间 management\ 中的任务目录。
type Service struct {
	d Deps
}

// New 创建任务管理服务。
func New(d Deps) *Service { return &Service{d: d} }

// NewTask 在 management\tasks\ 中自动顺延三位编号创建新任务目录。
func (s *Service) NewTask(id space.ID, rawSlug string) (task.Info, error) {
	if _, err := task.ValidateSlug(rawSlug); err != nil {
		return task.Info{}, err
	}
	var created task.Info
	err := s.d.Spaces.Serialize(id, func() error {
		sp, err := s.d.Spaces.Open(id)
		if err != nil {
			return err
		}
		active, err := s.d.Dirs.ListDirs(sp.Layout.ManagementTasks())
		if err != nil {
			return err
		}
		archived, err := s.d.Dirs.ListDirs(sp.Layout.ManagementArchive())
		if err != nil {
			return err
		}
		existing := make([]string, 0, len(active)+len(archived))
		existing = append(existing, active...)
		existing = append(existing, archived...)

		name, err := task.NextName(existing, rawSlug)
		if err != nil {
			return err
		}
		dir := sp.Layout.TaskDir(name.String())
		if exists, err := s.d.Dirs.Exists(dir); err != nil {
			return err
		} else if exists {
			return fmt.Errorf("任务目录 %s 已存在", dir)
		}
		if err := s.d.Dirs.Ensure(dir); err != nil {
			return err
		}
		created = task.Info{
			Name:   name.String(),
			Number: name.Number(),
			Status: task.StatusActive,
			Path:   dir,
		}
		return nil
	})
	return created, err
}

// List 列出开发空间管理区中的任务目录，按状态筛选（active、archived 或 all）。
func (s *Service) List(id space.ID, rawStatus string) ([]task.Info, error) {
	want, err := task.ParseStatusFilter(rawStatus)
	if err != nil {
		return nil, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return nil, err
	}
	var out []task.Info
	collect := func(dir string, status task.Status, pathFn func(string) string) error {
		names, err := s.d.Dirs.ListDirs(dir)
		if err != nil {
			return err
		}
		for _, raw := range names {
			parsed, parseErr := task.ParseName(raw)
			num := 0
			if parseErr == nil {
				num = parsed.Number()
			}
			info := task.Info{
				Name:   raw,
				Number: num,
				Status: status,
				Path:   pathFn(raw),
			}
			if status == task.StatusActive && s.d.Branches != nil {
				branches, err := s.d.Branches.BranchesForTask(sp.Layout.Root(), raw)
				if err != nil {
					return err
				}
				info.ActiveBranches = branches
			}
			out = append(out, info)
		}
		return nil
	}
	if want == "" || want == task.StatusActive {
		if err := collect(sp.Layout.ManagementTasks(), task.StatusActive, sp.Layout.TaskDir); err != nil {
			return nil, err
		}
	}
	if want == "" || want == task.StatusArchived {
		if err := collect(sp.Layout.ManagementArchive(), task.StatusArchived, sp.Layout.ArchivedTaskDir); err != nil {
			return nil, err
		}
	}
	task.SortInfos(out)
	return out, nil
}

// Archive 将已完结的任务目录从 management\tasks\ 移动到 management\archive\。
// 若该任务名下仍有未收尾的活跃分支，直接拦截并列出受影响的分支，防止误归档。
func (s *Service) Archive(id space.ID, rawTask string) (task.Info, error) {
	name, err := task.ParseName(rawTask)
	if err != nil {
		return task.Info{}, err
	}
	var archived task.Info
	err = s.d.Spaces.Serialize(id, func() error {
		sp, err := s.d.Spaces.Open(id)
		if err != nil {
			return err
		}
		src := sp.Layout.TaskDir(name.String())
		dst := sp.Layout.ArchivedTaskDir(name.String())

		srcExists, err := s.d.Dirs.Exists(src)
		if err != nil {
			return err
		}
		if !srcExists {
			if dstExists, err := s.d.Dirs.Exists(dst); err == nil && dstExists {
				return fmt.Errorf("任务 %s 已经归档，位于 %s", name.String(), dst)
			}
			return fmt.Errorf("在 %s 中找不到进行中的任务 %s", sp.Layout.ManagementTasks(), name.String())
		}
		if dstExists, err := s.d.Dirs.Exists(dst); err != nil {
			return err
		} else if dstExists {
			return fmt.Errorf("归档目标 %s 已存在，无法覆盖", dst)
		}

		if s.d.Branches != nil {
			active, err := s.d.Branches.BranchesForTask(sp.Layout.Root(), name.String())
			if err != nil {
				return err
			}
			if len(active) > 0 {
				return fmt.Errorf("任务 %s 下仍有未收尾的活跃分支：%s；请先合并或退役这些分支后再归档",
					name.String(), strings.Join(active, "、"))
			}
		}

		if err := s.d.Dirs.Move(src, dst); err != nil {
			return err
		}
		archived = task.Info{
			Name:   name.String(),
			Number: name.Number(),
			Status: task.StatusArchived,
			Path:   dst,
		}
		return nil
	})
	return archived, err
}
