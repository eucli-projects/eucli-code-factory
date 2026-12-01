// Package app 实现分支的用例：开分支、退役、刷新端口、查看状态，以及供 PR 与任务使用的只读查询。
package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// Git 是分支用例所需的 git 能力。
type Git interface {
	CurrentBranch(ctx context.Context, dir string) (string, error)
	Head(ctx context.Context, dir string) (string, error)
	ResolveCommit(ctx context.Context, repo, ref string) (string, error)
	BranchExists(ctx context.Context, repo, branch string) (bool, error)
	AddWorktree(ctx context.Context, repo, path, branch, startPoint string) error
	RemoveWorktree(ctx context.Context, repo, path string) error
	PruneWorktrees(ctx context.Context, repo string) error
	DeleteBranch(ctx context.Context, repo, branch string) error
	WorktreeBranches(ctx context.Context, repo string) (map[string]string, error)
}

// Spaces 打开开发空间，并串行化修改登记表的操作。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
	Serialize(id space.ID, fn func() error) error
}

// Registries 读写登记表。
type Registries interface {
	LoadRegistry(root string) (*branch.Registry, error)
	SaveRegistry(root string, r *branch.Registry) error
}

// Adapter 读取适配器相关文件并写入改写结果。路径一律相对工作树根、以 / 分隔。
type Adapter interface {
	ReadAtCommit(ctx context.Context, repo, commit, rel string) ([]byte, bool, error)
	ReadInWorktree(dir, rel string) ([]byte, bool, error)
	ParseManifest(data []byte, source string) (adapter.Manifest, error)
	Write(dir string, writes []adapter.Write) error
}

// Ports 是全局端口分配能力，端口按“开发空间 ID + 分支名”归属。
type Ports interface {
	Ensure(space, branch string, names []string) (map[string]int, error)
	Release(space, branch string) (map[string]int, error)
	Of(space, branch string) (map[string]int, error)
	OfSpace(space string) (map[string]map[string]int, error)
}

// Dirs 操作目录。
type Dirs interface {
	Remove(path string) error
	RemoveIfEmpty(path string) error
}

// Deps 汇集分支用例依赖的外部能力。
type Deps struct {
	Spaces     Spaces
	Registries Registries
	Git        Git
	Adapter    Adapter
	Ports      Ports
	Dirs       Dirs
}

// Service 实现分支用例。
type Service struct {
	d Deps
}

// New 创建分支服务。
func New(d Deps) *Service { return &Service{d: d} }

// RegistryInitializer 在创建开发空间时写入空登记表。
type RegistryInitializer struct {
	Registries Registries
}

// InitSpace 为新建的开发空间写入空登记表。
func (r RegistryInitializer) InitSpace(_ context.Context, sp spaceapp.Space) error {
	return r.Registries.SaveRegistry(sp.Layout.Root(), branch.NewRegistry())
}

// Opened 是开分支的结果。
type Opened struct {
	Branch   string
	Instance string
	Worktree string
	Commit   string         // 分支的起点提交
	Ports    map[string]int // 端口名 → 端口
	Files    []string       // 按适配器改写的文件
}

// Open 从 main 当前提交开出分支：先按起点提交中的适配器预检，再分配端口、创建工作树、改写文件并登记。
// 改写以工作树实际检出的内容为准（保留换行转换等检出行为），预检只用于在动手之前发现问题。
// 任一步失败都撤销本次已做的部分，不留下半个分支。
func (s *Service) Open(ctx context.Context, id space.ID, raw string) (Opened, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return Opened{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Opened{}, err
	}
	root, repo := sp.Layout.Root(), sp.Layout.SourceRepo()
	wt := sp.Layout.Worktree(name.Cell())

	var opened Opened
	err = s.d.Spaces.Serialize(id, func() error {
		reg, err := s.d.Registries.LoadRegistry(root)
		if err != nil {
			return err
		}
		if err := s.checkConsistency(ctx, sp, reg); err != nil {
			return err
		}
		if err := reg.Open(name); err != nil {
			return err
		}
		if exists, err := s.d.Git.BranchExists(ctx, repo, name.String()); err != nil {
			return err
		} else if exists {
			return fmt.Errorf("git 中已有分支 %s，但登记表中没有它；请先处理这个分支", name)
		}
		commit, err := s.d.Git.ResolveCommit(ctx, repo, sp.Config.MainBranch)
		if err != nil {
			return err
		}
		plan, err := s.planAtCommit(ctx, repo, commit)
		if err != nil {
			return err
		}
		ports, err := s.d.Ports.Ensure(id.String(), name.String(), plan.PortNames())
		if err != nil {
			return err
		}
		undoPorts := func(cause error) error {
			_, rerr := s.d.Ports.Release(id.String(), name.String())
			return errors.Join(cause, rerr)
		}
		if err := s.d.Git.AddWorktree(ctx, repo, wt, name.String(), commit); err != nil {
			return undoPorts(err)
		}
		undoAll := func(cause error) error {
			return undoPorts(errors.Join(cause, s.undoWorktree(ctx, repo, wt, name)))
		}
		writes, err := s.renderInWorktree(wt, name, ports, plan.PortNames())
		if err != nil {
			return undoAll(err)
		}
		if err := s.d.Adapter.Write(wt, writes); err != nil {
			return undoAll(err)
		}
		if err := s.d.Registries.SaveRegistry(root, reg); err != nil {
			return undoAll(err)
		}
		opened = Opened{Branch: name.String(), Instance: name.Instance().String(), Worktree: wt,
			Commit: commit, Ports: ports, Files: paths(writes)}
		return nil
	})
	if err != nil {
		return Opened{}, err
	}
	return opened, nil
}

// renderInWorktree 按工作树中的适配器与文件渲染改写结果；引用的端口必须与预检时一致。
func (s *Service) renderInWorktree(wt string, name branch.Name, ports map[string]int, want []string) ([]adapter.Write, error) {
	plan, err := s.planInWorktree(wt)
	if err != nil {
		return nil, err
	}
	if got := plan.PortNames(); strings.Join(got, ",") != strings.Join(want, ",") {
		return nil, fmt.Errorf("工作树中适配器引用的端口 %v 与起点提交中的 %v 不一致", got, want)
	}
	return plan.Render(vars(name, ports))
}

// planAtCommit 读取提交中的适配器清单与它引用的文件并预检。没有适配器时返回空计划。
func (s *Service) planAtCommit(ctx context.Context, repo, commit string) (adapter.Plan, error) {
	return s.plan(func(rel string) ([]byte, bool, error) {
		return s.d.Adapter.ReadAtCommit(ctx, repo, commit, rel)
	}, fmt.Sprintf("%s（提交 %s）", adapter.ManifestPath, short(commit)))
}

// planInWorktree 读取工作树中的适配器清单与它引用的文件并预检。没有适配器时返回空计划。
func (s *Service) planInWorktree(wt string) (adapter.Plan, error) {
	return s.plan(func(rel string) ([]byte, bool, error) {
		return s.d.Adapter.ReadInWorktree(wt, rel)
	}, filepath.Join(wt, filepath.FromSlash(adapter.ManifestPath)))
}

func (s *Service) plan(read func(rel string) ([]byte, bool, error), source string) (adapter.Plan, error) {
	data, ok, err := read(adapter.ManifestPath)
	if err != nil {
		return adapter.Plan{}, err
	}
	var m adapter.Manifest
	if ok {
		if m, err = s.d.Adapter.ParseManifest(data, source); err != nil {
			return adapter.Plan{}, err
		}
	}
	files := map[string][]byte{}
	for _, rel := range m.Sources() {
		content, ok, err := read(rel)
		if err != nil {
			return adapter.Plan{}, err
		}
		if ok {
			files[rel] = content
		}
	}
	return adapter.Prepare(m, files)
}

func vars(name branch.Name, ports map[string]int) adapter.Vars {
	return adapter.Vars{Branch: name.String(), Instance: name.Instance().String(), Ports: ports}
}

func paths(writes []adapter.Write) []string {
	out := make([]string, 0, len(writes))
	for _, w := range writes {
		out = append(out, w.Path)
	}
	sort.Strings(out)
	return out
}

func (s *Service) undoWorktree(ctx context.Context, repo, wt string, name branch.Name) error {
	return errors.Join(s.d.Git.RemoveWorktree(ctx, repo, wt), s.d.Git.DeleteBranch(ctx, repo, name.String()))
}

// Retired 是退役的结果。
type Retired struct {
	Branch        string
	ReleasedPorts map[string]int
}

// Retire 手动退役分支：强制删除工作树（未提交的改动一并丢弃）与本地分支，注销登记并释放端口。
// 退役后工作树一定不存在：已被外部删除、或上次删除中途失败只剩半个目录时，照常完成退役。
func (s *Service) Retire(ctx context.Context, id space.ID, raw string) (Retired, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return Retired{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Retired{}, err
	}
	root, repo := sp.Layout.Root(), sp.Layout.SourceRepo()
	wt := sp.Layout.Worktree(name.Cell())
	var retired Retired
	err = s.d.Spaces.Serialize(id, func() error {
		reg, err := s.d.Registries.LoadRegistry(root)
		if err != nil {
			return err
		}
		if !reg.Has(name) {
			return fmt.Errorf("分支 %s 未登记", name)
		}
		if err := s.removeWorktree(ctx, repo, wt); err != nil {
			return err
		}
		if exists, err := s.d.Git.BranchExists(ctx, repo, name.String()); err != nil {
			return err
		} else if exists {
			if err := s.d.Git.DeleteBranch(ctx, repo, name.String()); err != nil {
				return err
			}
		}
		if err := reg.Retire(name); err != nil {
			return err
		}
		if err := s.d.Registries.SaveRegistry(root, reg); err != nil {
			return err
		}
		released, err := s.d.Ports.Release(id.String(), name.String())
		if err != nil {
			return fmt.Errorf("分支 %s 已注销，但释放端口失败：%w", name, err)
		}
		retired = Retired{Branch: name.String(), ReleasedPorts: released}
		return s.d.Dirs.RemoveIfEmpty(filepath.Dir(wt))
	})
	if err != nil {
		return Retired{}, err
	}
	return retired, nil
}

// removeWorktree 确保工作树不存在：仍在 git 登记中的交给 git 删除；清掉失效的登记后，
// 剩下的目录（git 已不认识它，例如上次删除中途失败）由 CF 直接删除。
func (s *Service) removeWorktree(ctx context.Context, repo, wt string) error {
	registered, err := s.d.Git.WorktreeBranches(ctx, repo)
	if err != nil {
		return err
	}
	for path := range registered {
		if space.PathKey(path) == space.PathKey(wt) {
			if err := s.d.Git.RemoveWorktree(ctx, repo, wt); err != nil {
				return err
			}
			break
		}
	}
	if err := s.d.Git.PruneWorktrees(ctx, repo); err != nil {
		return err
	}
	return s.d.Dirs.Remove(wt)
}

// checkConsistency 确认登记表与实际的工作树一致，不一致时拒绝修改登记表。
func (s *Service) checkConsistency(ctx context.Context, sp spaceapp.Space, reg *branch.Registry) error {
	problems, err := s.problems(ctx, sp, reg)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("开发空间与登记表不一致：%s", strings.Join(problems, "；"))
	}
	return nil
}

// problems 确认每个已登记分支的工作树存在且仍在该分支上。
// 源码仓库停在哪里、外部自建的工作树与分支都由外部自由管理，不在此校验。
func (s *Service) problems(ctx context.Context, sp spaceapp.Space, reg *branch.Registry) ([]string, error) {
	registered, err := s.d.Git.WorktreeBranches(ctx, sp.Layout.SourceRepo())
	if err != nil {
		return nil, err
	}
	actual := make(map[string]string, len(registered))
	for path, b := range registered {
		actual[space.PathKey(path)] = b
	}
	var problems []string
	for _, n := range reg.Names() {
		wt := sp.Layout.Worktree(n.Cell())
		b, ok := actual[space.PathKey(wt)]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("登记的工作树 %s（分支 %s）不存在", wt, n))
		case b != n.String():
			problems = append(problems, fmt.Sprintf("工作树 %s 应在分支 %s 上，实际在 %q", wt, n, b))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}
