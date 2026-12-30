// Package app 实现已登记目录与 Git 仓库的用例：登记、取消登记、列出、打开、状态查询、目标发现与目录定位。
package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	space "eucli-repodesk/internal/space/domain"
)

// RepoDiscoverer 纯粹从磁盘目录与 .git 元数据自动发现并按共同仓库源去重目录内的全部 Git 仓库。
type RepoDiscoverer interface {
	DiscoverRepos(root string) ([]space.DiscoveredRepo, error)
}

// GitReader 只读读取单个 Git 仓库的工作树与本地分支元数据。
type GitReader interface {
	InspectWorktrees(ctx context.Context, repo string) ([]space.WorktreeInfo, string, error)
	LocalBranches(ctx context.Context, repo string) (map[string]string, error)
}

// Directory 持久化服务器中已登记的本地目录。
type Directory interface {
	LoadSpaces() ([]space.Registration, error)
	SaveSpaces([]space.Registration) error
}

// Deps 汇集目录登记用例依赖的外部能力。
type Deps struct {
	Discoverer RepoDiscoverer
	Git        GitReader
	Directory  Directory
	NewID      func() (space.ID, error)
	Canonical  func(path string) (string, error)
	ModTime    func(path string) (int64, error)
}

// Opened 表示一个已登记并完成仓库探测的目录。
type Opened struct {
	Registration space.Registration
	Kind         space.Kind
	Repos        []space.DiscoveredRepo
}

// Service 实现目录登记与只读查询用例。
type Service struct {
	d  Deps
	mu sync.Mutex
}

// New 创建目录登记服务。
func New(d Deps) *Service { return &Service{d: d} }

// Register 登记任意本地目录或 Git 仓库（自动扫描发现其下 0 个、1 个或多个独立 Git 仓库）。
// 若该规范路径已登记，则幂等返回既有登记记录（不产生重复 ID）。
func (s *Service) Register(root string) (space.Registration, error) {
	if !filepath.IsAbs(root) {
		return space.Registration{}, fmt.Errorf("%s 不是绝对路径", root)
	}
	canonical, err := s.d.Canonical(root)
	if err != nil {
		return space.Registration{}, err
	}
	repos, err := s.d.Discoverer.DiscoverRepos(canonical)
	if err != nil {
		return space.Registration{}, fmt.Errorf("%s 无法登记：%w", canonical, err)
	}
	kind := space.KindFromRepoCount(len(repos))

	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return space.Registration{}, err
	}
	wantKey := space.PathKey(canonical)
	for i, existing := range list {
		if space.PathKey(existing.Root) == wantKey {
			if existing.Root != canonical {
				list[i].Root = canonical
				if err := s.d.Directory.SaveSpaces(list); err != nil {
					return space.Registration{}, err
				}
			}
			return s.enrich(space.Registration{ID: existing.ID, Root: canonical, IconSVG: existing.IconSVG}, kind, len(repos)), nil
		}
	}

	id, err := s.d.NewID()
	if err != nil {
		return space.Registration{}, fmt.Errorf("生成登记 ID 失败：%w", err)
	}
	reg := s.enrich(space.Registration{ID: id, Root: canonical}, kind, len(repos))
	list = append(list, space.Registration{ID: id, Root: canonical})
	if err := s.d.Directory.SaveSpaces(list); err != nil {
		return space.Registration{}, err
	}
	return reg, nil
}

// Unregister 取消登记，不删除磁盘上的任何目录。
func (s *Service) Unregister(id space.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return err
	}
	kept := make([]space.Registration, 0, len(list))
	found := false
	for _, r := range list {
		if r.ID == id {
			found = true
			continue
		}
		kept = append(kept, r)
	}
	if !found {
		return fmt.Errorf("目录 %s 未登记", id)
	}
	return s.d.Directory.SaveSpaces(kept)
}

// List 返回已登记目录列表，按实时扫描结果附带形态、仓库数与修改时间；单个目录缺失时不阻断列表。
func (s *Service) List() ([]space.Registration, error) {
	s.mu.Lock()
	list, err := s.d.Directory.LoadSpaces()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.enrichList(list), nil
}

// Reorder 按指定 ID 顺序重排并持久化已登记列表，返回附带实时元数据的最新列表。
func (s *Service) Reorder(ids []space.ID) ([]space.Registration, error) {
	s.mu.Lock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	reordered, err := space.Reorder(list, ids)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if err := s.d.Directory.SaveSpaces(reordered); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Unlock()
	return s.enrichList(reordered), nil
}

// SetIcon 校验并保存指定已登记条目的自定义 SVG 图标。
func (s *Service) SetIcon(id space.ID, rawSVG string) (space.Registration, error) {
	normalized, err := space.NormalizeIconSVG(rawSVG)
	if err != nil {
		return space.Registration{}, err
	}
	return s.updateIcon(id, normalized)
}

// ClearIcon 清除指定已登记条目的自定义 SVG 图标。
func (s *Service) ClearIcon(id space.ID) (space.Registration, error) {
	return s.updateIcon(id, "")
}

func (s *Service) updateIcon(id space.ID, iconSVG string) (space.Registration, error) {
	s.mu.Lock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		s.mu.Unlock()
		return space.Registration{}, err
	}
	idx := -1
	for i, r := range list {
		if r.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		s.mu.Unlock()
		return space.Registration{}, fmt.Errorf("目录 %s 未登记", id)
	}
	list[idx].IconSVG = iconSVG
	updated := list[idx]
	if err := s.d.Directory.SaveSpaces(list); err != nil {
		s.mu.Unlock()
		return space.Registration{}, err
	}
	s.mu.Unlock()
	var kind space.Kind
	repoCount := 0
	if repos, inspectErr := s.d.Discoverer.DiscoverRepos(updated.Root); inspectErr == nil {
		kind = space.KindFromRepoCount(len(repos))
		repoCount = len(repos)
	}
	return s.enrich(updated, kind, repoCount), nil
}

func (s *Service) enrichList(list []space.Registration) []space.Registration {
	out := make([]space.Registration, len(list))
	for i, r := range list {
		var kind space.Kind
		repoCount := 0
		if repos, inspectErr := s.d.Discoverer.DiscoverRepos(r.Root); inspectErr == nil {
			kind = space.KindFromRepoCount(len(repos))
			repoCount = len(repos)
		}
		out[i] = s.enrich(r, kind, repoCount)
	}
	return out
}

func (s *Service) enrich(r space.Registration, kind space.Kind, repoCount int) space.Registration {
	r.Kind = kind
	r.RepoCount = repoCount
	if s.d.ModTime != nil {
		if ts, err := s.d.ModTime(r.Root); err == nil && ts > 0 {
			r.ModifiedAt = ts
		}
	}
	return r
}

// Open 按 ID 查找已登记条目并实时扫描其下全部独立 Git 仓库。
func (s *Service) Open(id space.ID) (Opened, error) {
	s.mu.Lock()
	list, err := s.d.Directory.LoadSpaces()
	s.mu.Unlock()
	if err != nil {
		return Opened{}, err
	}
	for _, reg := range list {
		if reg.ID != id {
			continue
		}
		repos, err := s.d.Discoverer.DiscoverRepos(reg.Root)
		if err != nil {
			return Opened{}, fmt.Errorf("登记的路径 %s 当前不可用：%w；如目录已搬移，请取消旧登记后重新登记新路径", reg.Root, err)
		}
		kind := space.KindFromRepoCount(len(repos))
		reg.Kind = kind
		reg.RepoCount = len(repos)
		return Opened{Registration: reg, Kind: kind, Repos: repos}, nil
	}
	return Opened{}, fmt.Errorf("目录 %s 未登记", id)
}

// Status 返回已登记目录的只读状态（含自动扫描发现的 0 个、1 个或多个独立 Git 仓库）。
func (s *Service) Status(ctx context.Context, id space.ID) (space.Status, error) {
	opened, err := s.Open(id)
	if err != nil {
		return space.Status{}, err
	}
	if len(opened.Repos) == 0 {
		return space.Status{
			ID:       opened.Registration.ID.String(),
			Root:     opened.Registration.Root,
			Kind:     space.KindFolder,
			IconSVG:  opened.Registration.IconSVG,
			Repos:    []space.RepoStatus{},
			Branches: []space.BranchTarget{},
			Problems: []string{},
		}, nil
	}

	multi := len(opened.Repos) > 1
	repoStatuses := make([]space.RepoStatus, 0, len(opened.Repos))
	allProblems := []string{}
	for _, repo := range opened.Repos {
		mainBranch, mainCommit, targets, problems, err := s.inspectGit(ctx, repo.Root)
		if err != nil {
			if !multi {
				return space.Status{}, err
			}
			msg := fmt.Sprintf("[%s] 读取仓库状态失败：%v", repo.Name, err)
			repoStatuses = append(repoStatuses, space.RepoStatus{
				ID:       repo.ID,
				Name:     repo.Name,
				Root:     repo.Root,
				Branches: []space.BranchTarget{},
				Problems: []string{err.Error()},
			})
			allProblems = append(allProblems, msg)
			continue
		}
		repoStatuses = append(repoStatuses, space.RepoStatus{
			ID:         repo.ID,
			Name:       repo.Name,
			Root:       repo.Root,
			MainBranch: mainBranch,
			MainCommit: mainCommit,
			Branches:   targets,
			Problems:   problems,
		})
		for _, p := range problems {
			if multi {
				allProblems = append(allProblems, fmt.Sprintf("[%s] %s", repo.Name, p))
			} else {
				allProblems = append(allProblems, p)
			}
		}
	}

	first := repoStatuses[0]
	return space.Status{
		ID:         opened.Registration.ID.String(),
		Root:       opened.Registration.Root,
		Kind:       opened.Kind,
		IconSVG:    opened.Registration.IconSVG,
		Repos:      repoStatuses,
		RepoRoot:   first.Root,
		MainBranch: first.MainBranch,
		MainCommit: first.MainCommit,
		Branches:   first.Branches,
		Problems:   allProblems,
	}, nil
}

// Targets 返回指定目录（及可选子仓库 repoID）可查看的全部目标（主工作树、其余工作树与未检出本地分支）。
func (s *Service) Targets(ctx context.Context, id space.ID, repoID string) ([]space.BranchTarget, error) {
	opened, err := s.Open(id)
	if err != nil {
		return nil, err
	}
	if len(opened.Repos) == 0 {
		return nil, fmt.Errorf("目录 %s 为普通文件夹，不含 Git 仓库", opened.Registration.Root)
	}
	repo, err := space.ResolveRepo(opened.Repos, repoID)
	if err != nil {
		return nil, err
	}
	_, _, targets, _, err := s.inspectGit(ctx, repo.Root)
	if err != nil {
		return nil, err
	}
	return targets, nil
}

// RepoTargetSet 描述文件视图所需的根目录与选定子仓库的目标清单。
type RepoTargetSet struct {
	Root     string
	RepoID   string
	RepoRoot string
	Targets  []space.BranchTarget
}

// FileTargets 为文件视图解析已登记根目录，并在需要时解析指定子仓库（repoID 为空时默认首个仓库）的目标列表。
func (s *Service) FileTargets(ctx context.Context, id space.ID, repoID string) (RepoTargetSet, error) {
	opened, err := s.Open(id)
	if err != nil {
		return RepoTargetSet{}, err
	}
	if len(opened.Repos) == 0 {
		if repoID != "" {
			return RepoTargetSet{}, fmt.Errorf("目录 %s 为普通文件夹，不含 Git 仓库", opened.Registration.Root)
		}
		return RepoTargetSet{Root: opened.Registration.Root}, nil
	}
	repo, err := space.ResolveRepo(opened.Repos, repoID)
	if err != nil {
		return RepoTargetSet{}, err
	}
	_, _, targets, _, err := s.inspectGit(ctx, repo.Root)
	if err != nil {
		return RepoTargetSet{}, err
	}
	return RepoTargetSet{
		Root:     opened.Registration.Root,
		RepoID:   repo.ID,
		RepoRoot: repo.Root,
		Targets:  targets,
	}, nil
}

func (s *Service) inspectGit(ctx context.Context, repoRoot string) (
	string, string, []space.BranchTarget, []string, error,
) {
	worktrees, gitDir, err := s.d.Git.InspectWorktrees(ctx, repoRoot)
	if err != nil {
		return "", "", nil, nil, err
	}
	locals, err := s.d.Git.LocalBranches(ctx, repoRoot)
	if err != nil {
		return "", "", nil, nil, err
	}
	mainBranch, mainCommit, targets, problems := space.BuildTargets(gitDir, worktrees, locals)
	return mainBranch, mainCommit, targets, problems, nil
}

// Area 是目录在已登记条目中的位置。
type Area string

const (
	AreaSourceRepo Area = "source-repo" // 某仓库主工作树
	AreaBranch     Area = "branch"      // 某仓库关联工作树
	AreaOther      Area = "other"       // 已登记目录内的其他位置
)

// Location 是一个本地路径所在的已登记目录、子仓库与工作树位置。
type Location struct {
	Registration space.Registration
	Area         Area
	Repo         string // 所在子仓库标识（若有）
	Branch       string // 所在工作树对应的目标名（若有）
}

// Resolve 确定本地路径所属的已登记目录、子仓库与工作树位置（支持任意子仓库与外部关联工作树）。
func (s *Service) Resolve(ctx context.Context, dir string) (Location, error) {
	if !filepath.IsAbs(dir) {
		return Location{}, fmt.Errorf("%s 不是绝对路径", dir)
	}
	canonicalDir, err := s.d.Canonical(dir)
	if err != nil {
		return Location{}, err
	}
	s.mu.Lock()
	list, err := s.d.Directory.LoadSpaces()
	s.mu.Unlock()
	if err != nil {
		return Location{}, err
	}

	var best *Location
	bestScore := -1
	consider := func(loc Location, matchedRoot string) {
		score := len(space.PathKey(matchedRoot))
		if best == nil || score > bestScore {
			copyLoc := loc
			best = &copyLoc
			bestScore = score
		}
	}

	for _, reg := range list {
		if loc, matchedRoot, ok := s.resolveInSpace(ctx, reg, canonicalDir); ok {
			consider(loc, matchedRoot)
		}
	}

	if best != nil {
		return *best, nil
	}
	return Location{}, fmt.Errorf("%s 不在任何已登记的目录或 Git 仓库内", canonicalDir)
}

func (s *Service) resolveInSpace(ctx context.Context, reg space.Registration, canonicalDir string) (Location, string, bool) {
	repos, inspectErr := s.d.Discoverer.DiscoverRepos(reg.Root)
	if inspectErr != nil {
		return Location{}, "", false
	}
	reg.Kind = space.KindFromRepoCount(len(repos))
	reg.RepoCount = len(repos)

	var bestLoc Location
	var bestMatched string
	bestScore := -1
	for _, repo := range repos {
		loc, matched, ok := s.resolveByWorktrees(ctx, reg, repo, canonicalDir)
		if !ok {
			continue
		}
		score := len(space.PathKey(matched))
		if score > bestScore {
			bestLoc, bestMatched, bestScore = loc, matched, score
		}
	}
	if bestScore >= 0 {
		return bestLoc, bestMatched, true
	}

	rootPath := s.canonicalOrClean(reg.Root)
	if _, ok := within(rootPath, canonicalDir); !ok {
		return Location{}, "", false
	}
	return Location{Registration: reg, Area: AreaOther}, rootPath, true
}

func (s *Service) resolveByWorktrees(ctx context.Context, reg space.Registration, repo space.DiscoveredRepo, canonicalDir string) (Location, string, bool) {
	worktrees, gitDir, wtErr := s.d.Git.InspectWorktrees(ctx, repo.Root)
	if wtErr != nil {
		return Location{}, "", false
	}
	mainBranch, _, targets, _ := space.BuildTargets(gitDir, worktrees, nil)
	for _, t := range targets {
		if !t.CheckedOut || t.Worktree == "" {
			continue
		}
		wtPath := s.canonicalOrClean(t.Worktree)
		if _, ok := within(wtPath, canonicalDir); !ok {
			continue
		}
		area := AreaBranch
		if t.Main {
			area = AreaSourceRepo
		}
		return Location{Registration: reg, Area: area, Repo: repo.ID, Branch: t.Name}, wtPath, true
	}
	normRepo := s.canonicalOrClean(repo.Root)
	if _, ok := within(normRepo, canonicalDir); ok {
		return Location{Registration: reg, Area: AreaSourceRepo, Repo: repo.ID, Branch: mainBranch}, normRepo, true
	}
	return Location{}, "", false
}

func (s *Service) canonicalOrClean(p string) string {
	if c, err := s.d.Canonical(p); err == nil {
		return c
	}
	return filepath.Clean(p)
}

func within(root, dir string) (string, bool) {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}
