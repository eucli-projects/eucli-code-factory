package app

import (
	"context"
	"fmt"
	"path/filepath"

	branch "eucli-code-factory/internal/branch/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// BranchStatus 是一个分支的状态。
type BranchStatus struct {
	Name     string
	Instance string
	Worktree string
	Ports    map[string]int
}

// Status 是开发空间的状态。
type Status struct {
	ID         string
	Root       string
	MainBranch string
	MainCommit string // 读取失败时为空
	Branches   []BranchStatus
	Problems   []string
}

// Status 返回开发空间的状态，包括一致性检查发现的问题。
func (s *Service) Status(ctx context.Context, id space.ID) (Status, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Status{}, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return Status{}, err
	}
	problems, err := s.problems(ctx, sp, reg)
	if err != nil {
		return Status{}, err
	}
	ports, err := s.d.Ports.OfSpace(id.String())
	if err != nil {
		return Status{}, err
	}
	st := Status{ID: sp.Config.ID.String(), Root: sp.Layout.Root(), MainBranch: sp.Config.MainBranch,
		Branches: []BranchStatus{}, Problems: problems}
	// 主分支 HEAD 仅供展示，读取失败不阻断状态查询。
	if head, err := s.d.Git.Head(ctx, sp.Layout.SourceRepo()); err == nil {
		st.MainCommit = head
	}
	for _, n := range reg.Names() {
		st.Branches = append(st.Branches, BranchStatus{Name: n.String(), Instance: n.Instance().String(),
			Worktree: sp.Layout.Worktree(n.Cell()), Ports: nonNil(ports[n.String()])})
	}
	return st, nil
}

func nonNil(m map[string]int) map[string]int {
	if m == nil {
		return map[string]int{}
	}
	return m
}

// BranchesForTask 返回开发空间登记表中属于指定任务的分支名。
// 调用方可在开发空间串行化内或只读查询中直接调用，不重复进入串行化。
func (s *Service) BranchesForTask(spaceRoot, taskName string) ([]string, error) {
	reg, err := s.d.Registries.LoadRegistry(spaceRoot)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range reg.Names() {
		if n.Task() == taskName {
			out = append(out, n.String())
		}
	}
	return out, nil
}

// BranchSnapshot 是分支在某一时刻的只读快照，供 PR 的实时动态视图使用。
type BranchSnapshot struct {
	Exists      bool
	Worktree    string
	CurrentHead string
}

// Snapshot 读取分支的只读快照：工作树路径与当前 HEAD。分支不在登记表中时 Exists 为 false；
// 读取 HEAD 失败时 CurrentHead 留空而不报错，以免异常工作树阻断 PR 列表。
func (s *Service) Snapshot(ctx context.Context, id space.ID, raw string) (BranchSnapshot, error) {
	name, sp, reg, err := s.load(id, raw)
	if err != nil {
		return BranchSnapshot{}, err
	}
	if !reg.Has(name) {
		return BranchSnapshot{Exists: false}, nil
	}
	wt := sp.Layout.Worktree(name.Cell())
	snap := BranchSnapshot{Exists: true, Worktree: wt}
	if head, err := s.d.Git.Head(ctx, wt); err == nil {
		snap.CurrentHead = head
	}
	return snap, nil
}

// Head 返回已登记分支当前的提交号；工作树不在该分支上时报错。
func (s *Service) Head(ctx context.Context, id space.ID, raw string) (string, error) {
	name, sp, reg, err := s.load(id, raw)
	if err != nil {
		return "", err
	}
	if !reg.Has(name) {
		return "", fmt.Errorf("分支 %s 未登记", name)
	}
	wt := sp.Layout.Worktree(name.Cell())
	if err := s.onBranch(ctx, wt, name); err != nil {
		return "", err
	}
	return s.d.Git.Head(ctx, wt)
}

// View 是一个可查看的工作树：主分支所在的源码仓库，或一个已登记分支的工作树。
type View struct {
	Name     string
	Worktree string
	Main     bool
	GitDir   string // 仓库共享的 .git 目录（所有工作树共用）
	Head     string // 工作树正停在该分支上时的当前提交；否则为空，原因见 Problem
	Problem  string
}

// Views 列出开发空间中可查看的工作树：主分支在前，登记分支按名称排列。
// 工作树缺失、不在应在的分支上或读不到 HEAD 时，Head 为空并在 Problem 中说明，不报错。
func (s *Service) Views(ctx context.Context, id space.ID) ([]View, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return nil, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return nil, err
	}
	repo := sp.Layout.SourceRepo()
	checkedOut, err := s.d.Git.WorktreeBranches(ctx, repo)
	if err != nil {
		return nil, err
	}
	actual := make(map[string]string, len(checkedOut))
	for path, b := range checkedOut {
		actual[space.PathKey(path)] = b
	}
	gitDir := filepath.Join(repo, ".git")
	view := func(name, wt string, main bool) View {
		v := View{Name: name, Worktree: wt, Main: main, GitDir: gitDir}
		b, ok := actual[space.PathKey(wt)]
		switch {
		case !ok:
			v.Problem = fmt.Sprintf("工作树 %s 不存在", wt)
		case b != name:
			v.Problem = fmt.Sprintf("工作树 %s 应在分支 %s 上，实际在 %q", wt, name, b)
		default:
			head, err := s.d.Git.Head(ctx, wt)
			if err != nil {
				v.Problem = fmt.Sprintf("读取 %s 的 HEAD 失败：%v", wt, err)
			} else {
				v.Head = head
			}
		}
		return v
	}
	views := []View{view(sp.Config.MainBranch, repo, true)}
	for _, n := range reg.Names() {
		views = append(views, view(n.String(), sp.Layout.Worktree(n.Cell()), false))
	}
	return views, nil
}

func (s *Service) load(id space.ID, raw string) (branch.Name, spaceapp.Space, *branch.Registry, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return branch.Name{}, spaceapp.Space{}, nil, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return branch.Name{}, spaceapp.Space{}, nil, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return branch.Name{}, spaceapp.Space{}, nil, err
	}
	return name, sp, reg, nil
}

func (s *Service) onBranch(ctx context.Context, wt string, name branch.Name) error {
	current, err := s.d.Git.CurrentBranch(ctx, wt)
	if err != nil {
		return err
	}
	if current != name.String() {
		return fmt.Errorf("工作树 %s 应在分支 %s 上，实际在 %s", wt, name, current)
	}
	return nil
}
