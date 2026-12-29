// Package app 实现已登记仓库与开发空间的用例：登记、取消登记、列出、打开、状态查询、目标发现与目录定位。
package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	space "eucli-repodesk/internal/space/domain"
)

// LayoutInspector 纯粹从磁盘目录与 .git 元数据识别仓库形态与主 Git 仓库目录。
type LayoutInspector interface {
	InspectLayout(root string) (space.Kind, string, error)
}

// GitReader 只读读取主仓库的工作树与本地分支元数据。
type GitReader interface {
	InspectWorktrees(ctx context.Context, repo string) ([]space.WorktreeInfo, string, error)
	LocalBranches(ctx context.Context, repo string) (map[string]string, error)
}

// Directory 持久化服务器中已登记的仓库与开发空间。
type Directory interface {
	LoadSpaces() ([]space.Registration, error)
	SaveSpaces([]space.Registration) error
}

// Deps 汇集空间用例依赖的外部能力。
type Deps struct {
	Inspector LayoutInspector
	Git       GitReader
	Directory Directory
	NewID     func() (space.ID, error)
	Canonical func(path string) (string, error)
	ModTime   func(path string) (int64, error)
}

// Opened 表示一个已登记并通过结构探测的仓库或开发空间。
type Opened struct {
	Registration space.Registration
	Kind         space.Kind
	RepoRoot     string
}

// Service 实现仓库/开发空间登记与只读查询用例。
type Service struct {
	d  Deps
	mu sync.Mutex
}

// New 创建仓库登记服务。
func New(d Deps) *Service { return &Service{d: d} }

// Register 登记已有的 xxx-dev-space 目录、普通本地 Git 仓库或普通非 Git 文件夹。
// 若该规范路径已登记，则幂等返回既有登记记录（不产生重复 ID）。
func (s *Service) Register(root string) (space.Registration, error) {
	if !filepath.IsAbs(root) {
		return space.Registration{}, fmt.Errorf("%s 不是绝对路径", root)
	}
	canonical, err := s.d.Canonical(root)
	if err != nil {
		return space.Registration{}, err
	}
	kind, _, err := s.d.Inspector.InspectLayout(canonical)
	if err != nil {
		return space.Registration{}, fmt.Errorf("%s 无法登记：%w", canonical, err)
	}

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
			return s.enrich(space.Registration{ID: existing.ID, Root: canonical, IconSVG: existing.IconSVG}, kind), nil
		}
	}

	id, err := s.d.NewID()
	if err != nil {
		return space.Registration{}, fmt.Errorf("生成登记 ID 失败：%w", err)
	}
	reg := s.enrich(space.Registration{ID: id, Root: canonical}, kind)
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
		return fmt.Errorf("仓库或开发空间 %s 未登记", id)
	}
	return s.d.Directory.SaveSpaces(kept)
}

// List 返回已登记的仓库与开发空间列表，按磁盘结构附带形态与根目录修改时间；单个目录缺失时不阻断列表。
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
		return space.Registration{}, fmt.Errorf("仓库或开发空间 %s 未登记", id)
	}
	list[idx].IconSVG = iconSVG
	updated := list[idx]
	if err := s.d.Directory.SaveSpaces(list); err != nil {
		s.mu.Unlock()
		return space.Registration{}, err
	}
	s.mu.Unlock()
	var kind space.Kind
	if k, _, inspectErr := s.d.Inspector.InspectLayout(updated.Root); inspectErr == nil {
		kind = k
	}
	return s.enrich(updated, kind), nil
}

func (s *Service) enrichList(list []space.Registration) []space.Registration {
	out := make([]space.Registration, len(list))
	for i, r := range list {
		var kind space.Kind
		if k, _, inspectErr := s.d.Inspector.InspectLayout(r.Root); inspectErr == nil {
			kind = k
		}
		out[i] = s.enrich(r, kind)
	}
	return out
}

func (s *Service) enrich(r space.Registration, kind space.Kind) space.Registration {
	r.Kind = kind
	if s.d.ModTime != nil {
		if ts, err := s.d.ModTime(r.Root); err == nil && ts > 0 {
			r.ModifiedAt = ts
		}
	}
	return r
}

// Open 按 ID 查找已登记条目并实时探测其目录结构。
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
		kind, repoRoot, err := s.d.Inspector.InspectLayout(reg.Root)
		if err != nil {
			return Opened{}, fmt.Errorf("登记的路径 %s 当前不可用：%w；如目录已搬移，请取消旧登记后重新登记新路径", reg.Root, err)
		}
		reg.Kind = kind
		return Opened{Registration: reg, Kind: kind, RepoRoot: repoRoot}, nil
	}
	return Opened{}, fmt.Errorf("仓库或开发空间 %s 未登记", id)
}

// Status 返回已登记开发空间、普通 Git 仓库或普通本地文件夹的只读状态。
func (s *Service) Status(ctx context.Context, id space.ID) (space.Status, error) {
	opened, err := s.Open(id)
	if err != nil {
		return space.Status{}, err
	}
	if opened.Kind == space.KindFolder {
		return space.Status{
			ID:       opened.Registration.ID.String(),
			Root:     opened.Registration.Root,
			Kind:     space.KindFolder,
			IconSVG:  opened.Registration.IconSVG,
			Branches: []space.BranchTarget{},
			Problems: []string{},
		}, nil
	}
	mainBranch, mainCommit, targets, problems, err := s.inspectGit(ctx, opened)
	if err != nil {
		return space.Status{}, err
	}
	return space.Status{
		ID:         opened.Registration.ID.String(),
		Root:       opened.Registration.Root,
		Kind:       opened.Kind,
		IconSVG:    opened.Registration.IconSVG,
		RepoRoot:   opened.RepoRoot,
		MainBranch: mainBranch,
		MainCommit: mainCommit,
		Branches:   targets,
		Problems:   problems,
	}, nil
}

// Targets 返回已登记开发空间或仓库中可查看的全部目标（主工作树、其余工作树与未检出本地分支）。
// 普通非 Git 文件夹不含 Git 仓库，直接返回清晰错误。
func (s *Service) Targets(ctx context.Context, id space.ID) ([]space.BranchTarget, error) {
	opened, err := s.Open(id)
	if err != nil {
		return nil, err
	}
	if opened.Kind == space.KindFolder {
		return nil, fmt.Errorf("目录 %s 为普通文件夹，不含 Git 仓库", opened.Registration.Root)
	}
	_, _, targets, _, err := s.inspectGit(ctx, opened)
	if err != nil {
		return nil, err
	}
	return targets, nil
}

func (s *Service) inspectGit(ctx context.Context, opened Opened) (
	string, string, []space.BranchTarget, []string, error,
) {
	worktrees, gitDir, err := s.d.Git.InspectWorktrees(ctx, opened.RepoRoot)
	if err != nil {
		return "", "", nil, nil, err
	}
	locals, err := s.d.Git.LocalBranches(ctx, opened.RepoRoot)
	if err != nil {
		return "", "", nil, nil, err
	}
	mainBranch, mainCommit, targets, problems := space.BuildTargets(gitDir, worktrees, locals)
	return mainBranch, mainCommit, targets, problems, nil
}

// Area 是目录在已登记仓库或开发空间中的位置。
type Area string

const (
	AreaSourceRepo Area = "source-repo" // 主仓库工作树
	AreaBranch     Area = "branch"      // 关联工作树
	AreaOther      Area = "other"       // 开发空间内的其他位置
)

// Location 是一个目录所在的已登记仓库/开发空间与位置。
type Location struct {
	Registration space.Registration
	Area         Area
	Branch       string // 所在工作树对应的目标名（若有）
}

// Resolve 确定目录所在的已登记仓库/开发空间与位置（支持主工作树、开发空间内及普通仓库外部的关联工作树）。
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
	return Location{}, fmt.Errorf("%s 不在任何已登记的目录、开发空间或 Git 仓库内", canonicalDir)
}

func (s *Service) resolveInSpace(ctx context.Context, reg space.Registration, canonicalDir string) (Location, string, bool) {
	kind, repoRoot, inspectErr := s.d.Inspector.InspectLayout(reg.Root)
	if inspectErr != nil {
		return Location{}, "", false
	}
	reg.Kind = kind

	if kind != space.KindFolder && repoRoot != "" {
		if loc, matched, ok := s.resolveByWorktrees(ctx, reg, repoRoot, canonicalDir); ok {
			return loc, matched, true
		}
	}

	rootPath := s.canonicalOrClean(reg.Root)
	if _, ok := within(rootPath, canonicalDir); !ok {
		return Location{}, "", false
	}
	area := AreaOther
	if kind == space.KindRepo {
		area = AreaSourceRepo
	}
	return Location{Registration: reg, Area: area}, rootPath, true
}

func (s *Service) resolveByWorktrees(ctx context.Context, reg space.Registration, repoRoot, canonicalDir string) (Location, string, bool) {
	worktrees, gitDir, wtErr := s.d.Git.InspectWorktrees(ctx, repoRoot)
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
		return Location{Registration: reg, Area: area, Branch: t.Name}, wtPath, true
	}
	normRepo := s.canonicalOrClean(repoRoot)
	if _, ok := within(normRepo, canonicalDir); ok {
		return Location{Registration: reg, Area: AreaSourceRepo, Branch: mainBranch}, normRepo, true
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
