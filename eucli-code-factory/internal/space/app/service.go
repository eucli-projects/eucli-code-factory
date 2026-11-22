// Package app 实现开发空间的用例：创建、登记、取消登记、打开与定位。
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	space "eucli-code-factory/internal/space/domain"
)

// Git 是开发空间用例所需的 git 能力。
type Git interface {
	Clone(ctx context.Context, source, dest string) error
	InitRepo(ctx context.Context, dir, branch string) error
	CurrentBranch(ctx context.Context, dir string) (string, error)
	SetConfig(ctx context.Context, repo, key, value string) error
	BranchExists(ctx context.Context, repo, branch string) (bool, error)
	AddWorktree(ctx context.Context, repo, path, branch, startPoint string) error
}

// Files 读写开发空间配置。
type Files interface {
	LoadConfig(root string) (space.Config, error)
	SaveConfig(root string, c space.Config) error
}

// Dirs 操作目录。
type Dirs interface {
	Ensure(paths ...string) error
	Remove(path string) error
	Exists(path string) (bool, error)
}

// Directory 持久化服务器中已登记的开发空间。
type Directory interface {
	LoadSpaces() ([]space.Registration, error)
	SaveSpaces([]space.Registration) error
}

// Initializer 在创建开发空间时初始化其他模块负责的部分，例如登记表与合并队列状态。
// 调用时源码仓库已克隆、配置已写入。
type Initializer interface {
	InitSpace(ctx context.Context, sp Space) error
}

// Deps 汇集开发空间用例依赖的外部能力。
type Deps struct {
	Git          Git
	Files        Files
	Dirs         Dirs
	Directory    Directory
	Lock         func(path string) (io.Closer, error) // 获取操作系统文件锁
	NewID        func() (space.ID, error)
	Canonical    func(path string) (string, error) // 把路径规范为绝对、真实的形式
	Initializers []Initializer
}

// Space 是一个已登记并通过检查的开发空间。
type Space struct {
	Config space.Config
	Layout space.Layout
}

// Service 实现开发空间用例。
type Service struct {
	d Deps

	mu     sync.Mutex
	held   map[space.ID]heldLock
	serial map[space.ID]*sync.Mutex
}

type heldLock struct {
	root   string
	closer io.Closer
}

// New 创建开发空间服务。
func New(d Deps) *Service {
	return &Service{d: d, held: map[space.ID]heldLock{}, serial: map[space.ID]*sync.Mutex{}}
}

// Init 从仓库地址或本地路径创建开发空间，放在 parent 目录下，并登记到服务器。
// 创建失败时，清理本次创建的开发空间文件夹。
func (s *Service) Init(ctx context.Context, source, parent string) (space.Registration, error) {
	repo, err := space.RepoNameFromSource(source)
	if err != nil {
		return space.Registration{}, err
	}
	if !filepath.IsAbs(parent) {
		return space.Registration{}, fmt.Errorf("目标目录 %s 不是绝对路径", parent)
	}
	parent, err = s.d.Canonical(parent)
	if err != nil {
		return space.Registration{}, err
	}
	root := filepath.Join(parent, space.DirName(repo))
	if exists, err := s.d.Dirs.Exists(root); err != nil {
		return space.Registration{}, err
	} else if exists {
		return space.Registration{}, fmt.Errorf("%s 已存在，不覆盖", root)
	}
	if err := s.d.Dirs.Ensure(root); err != nil {
		return space.Registration{}, err
	}
	reg, err := s.create(ctx, source, root, repo)
	if err != nil {
		if rmErr := s.d.Dirs.Remove(root); rmErr != nil {
			return space.Registration{}, errors.Join(err, fmt.Errorf("清理未完成的开发空间失败：%w", rmErr))
		}
		return space.Registration{}, err
	}
	return reg, nil
}

func (s *Service) create(ctx context.Context, source, root, repo string) (space.Registration, error) {
	layout := space.NewLayout(root, repo)
	repoDir := layout.SourceRepo()
	if err := s.d.Git.Clone(ctx, source, repoDir); err != nil {
		return space.Registration{}, err
	}
	mainBranch, err := s.d.Git.CurrentBranch(ctx, repoDir)
	if err != nil {
		return space.Registration{}, fmt.Errorf("无法确定源码仓库的默认分支：%w", err)
	}
	id, err := s.d.NewID()
	if err != nil {
		return space.Registration{}, fmt.Errorf("生成开发空间 ID 失败：%w", err)
	}
	cfg, err := space.NewConfig(id, repo, mainBranch)
	if err != nil {
		return space.Registration{}, err
	}

	shared := layout.Shared()
	dirs := []string{layout.RegistryDir(), filepath.Join(root, space.WorktreesDir),
		shared.Credentials, shared.Deps, layout.Management(), layout.ManagementTasks(), layout.ManagementArchive()}
	for _, c := range []space.Cell{space.MainCell(), space.IntegrationCell()} {
		rt := layout.Runtime(c)
		dirs = append(dirs, rt.Build, rt.Instance, rt.Deps, rt.QuickBuild, rt.Tools)
	}
	if err := s.d.Dirs.Ensure(dirs...); err != nil {
		return space.Registration{}, err
	}
	if err := s.d.Git.InitRepo(ctx, layout.Management(), "main"); err != nil {
		return space.Registration{}, fmt.Errorf("初始化管理区独立 Git 仓库失败：%w", err)
	}
	if err := s.d.Files.SaveConfig(root, cfg); err != nil {
		return space.Registration{}, err
	}
	sp := Space{Config: cfg, Layout: layout}
	for _, in := range s.d.Initializers {
		if err := in.InitSpace(ctx, sp); err != nil {
			return space.Registration{}, err
		}
	}

	if err := s.d.Git.SetConfig(ctx, repoDir, "worktree.useRelativePaths", "true"); err != nil {
		return space.Registration{}, err
	}
	if exists, err := s.d.Git.BranchExists(ctx, repoDir, space.IntegrationBranch); err != nil {
		return space.Registration{}, err
	} else if exists {
		return space.Registration{}, fmt.Errorf("源码仓库已有名为 %s 的分支，与合并测试分支同名", space.IntegrationBranch)
	}
	if err := s.d.Git.AddWorktree(ctx, repoDir, layout.Worktree(space.IntegrationCell()),
		space.IntegrationBranch, mainBranch); err != nil {
		return space.Registration{}, err
	}

	reg := space.Registration{ID: id, Root: root}
	if err := s.register(reg); err != nil {
		return space.Registration{}, err
	}
	return reg, nil
}

// Register 登记已有的开发空间。ID 已登记时视为同一开发空间，只更新路径。
func (s *Service) Register(root string) (space.Registration, error) {
	if !filepath.IsAbs(root) {
		return space.Registration{}, fmt.Errorf("%s 不是绝对路径", root)
	}
	root, err := s.d.Canonical(root)
	if err != nil {
		return space.Registration{}, err
	}
	cfg, err := s.d.Files.LoadConfig(root)
	if err != nil {
		return space.Registration{}, fmt.Errorf("%s 不是有效的开发空间：%w", root, err)
	}
	reg := space.Registration{ID: cfg.ID, Root: root}
	return reg, s.register(reg)
}

func (s *Service) register(reg space.Registration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return err
	}
	updated := false
	for i, r := range list {
		if r.ID != reg.ID && space.PathKey(r.Root) == space.PathKey(reg.Root) {
			return fmt.Errorf("%s 已登记为另一个开发空间 %s", reg.Root, r.ID)
		}
		if r.ID == reg.ID {
			list[i].Root = reg.Root
			updated = true
		}
	}
	if !updated {
		list = append(list, reg)
	}
	if err := s.acquireLocked(reg); err != nil {
		return err
	}
	if err := s.d.Directory.SaveSpaces(list); err != nil {
		s.releaseLocked(reg.ID)
		return err
	}
	return nil
}

// Unregister 取消登记，不删除开发空间。
func (s *Service) Unregister(id space.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return err
	}
	kept := list[:0]
	found := false
	for _, r := range list {
		if r.ID == id {
			found = true
			continue
		}
		kept = append(kept, r)
	}
	if !found {
		return fmt.Errorf("开发空间 %s 未登记", id)
	}
	if err := s.d.Directory.SaveSpaces(kept); err != nil {
		return err
	}
	s.releaseLocked(id)
	return nil
}

// List 返回已登记的开发空间。
func (s *Service) List() ([]space.Registration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Directory.LoadSpaces()
}

// Open 打开已登记的开发空间：检查配置，并确保本服务器持有它的锁。
func (s *Service) Open(id space.ID) (Space, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return Space{}, err
	}
	for _, reg := range list {
		if reg.ID == id {
			return s.openLocked(reg)
		}
	}
	return Space{}, fmt.Errorf("开发空间 %s 未登记", id)
}

func (s *Service) openLocked(reg space.Registration) (Space, error) {
	marker := filepath.Join(reg.Root, space.MarkerDir)
	if exists, err := s.d.Dirs.Exists(marker); err != nil {
		return Space{}, err
	} else if !exists {
		return Space{}, fmt.Errorf("登记的路径 %s 下找不到开发空间 %s；开发空间搬移后，请用 eucli-cf space register <新路径> 重新登记",
			reg.Root, reg.ID)
	}
	cfg, err := s.d.Files.LoadConfig(reg.Root)
	if err != nil {
		return Space{}, err
	}
	if cfg.ID != reg.ID {
		return Space{}, fmt.Errorf("%s 下的开发空间 ID 是 %s，与登记的 %s 不符", reg.Root, cfg.ID, reg.ID)
	}
	if err := s.acquireLocked(reg); err != nil {
		return Space{}, err
	}
	return Space{Config: cfg, Layout: space.NewLayout(reg.Root, cfg.Repo)}, nil
}

// acquireLocked 确保本服务器持有开发空间的锁；路径变化时改为持有新路径上的锁。
func (s *Service) acquireLocked(reg space.Registration) error {
	if h, ok := s.held[reg.ID]; ok {
		if space.PathKey(h.root) == space.PathKey(reg.Root) {
			return nil
		}
		s.releaseLocked(reg.ID)
	}
	closer, err := s.d.Lock(filepath.Join(reg.Root, space.MarkerDir, space.LockFile))
	if err != nil {
		return fmt.Errorf("无法接管开发空间 %s（可能已被另一个服务器接管）：%w", reg.ID, err)
	}
	s.held[reg.ID] = heldLock{root: reg.Root, closer: closer}
	return nil
}

func (s *Service) releaseLocked(id space.ID) {
	if h, ok := s.held[id]; ok {
		_ = h.closer.Close()
		delete(s.held, id)
	}
}

// Area 是目录在开发空间中的位置。
type Area string

const (
	AreaSourceRepo  Area = "source-repo" // 源码仓库，即 main
	AreaIntegration Area = "integration" // integration 工作树
	AreaBranch      Area = "branch"      // 分支工作树
	AreaOther       Area = "other"       // 开发空间内的其他位置
)

// Location 是一个目录所在的开发空间与位置。
type Location struct {
	Registration space.Registration
	Space        Space
	Area         Area
	Task, Topic  string // Area 为 AreaBranch 时有效
}

// Resolve 确定目录所在的开发空间与位置。
func (s *Service) Resolve(dir string) (Location, error) {
	if !filepath.IsAbs(dir) {
		return Location{}, fmt.Errorf("%s 不是绝对路径", dir)
	}
	dir, err := s.d.Canonical(dir)
	if err != nil {
		return Location{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.d.Directory.LoadSpaces()
	if err != nil {
		return Location{}, err
	}
	for _, reg := range list {
		rel, ok := within(reg.Root, dir)
		if !ok {
			continue
		}
		sp, err := s.openLocked(reg)
		if err != nil {
			return Location{}, err
		}
		loc := Location{Registration: reg, Space: sp, Area: AreaOther}
		segs := strings.Split(rel, string(filepath.Separator))
		switch {
		case rel != "." && strings.EqualFold(segs[0], sp.Config.Repo):
			loc.Area = AreaSourceRepo
		case len(segs) >= 2 && strings.EqualFold(segs[0], space.WorktreesDir) && segs[1] == space.IntegrationBranch:
			loc.Area = AreaIntegration
		case len(segs) >= 3 && strings.EqualFold(segs[0], space.WorktreesDir):
			loc.Area, loc.Task, loc.Topic = AreaBranch, segs[1], segs[2]
		}
		return loc, nil
	}
	return Location{}, fmt.Errorf("%s 不在任何已登记的开发空间内", dir)
}

// within 判断 dir 是否位于 root 之内，并返回相对路径。
// filepath.Rel 在 Windows 上不区分大小写，返回的相对路径保留 dir 的原样。
func within(root, dir string) (string, bool) {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// Serialize 依次执行同一开发空间上修改登记表的操作。
func (s *Service) Serialize(id space.ID, fn func() error) error {
	s.mu.Lock()
	m, ok := s.serial[id]
	if !ok {
		m = &sync.Mutex{}
		s.serial[id] = m
	}
	s.mu.Unlock()
	m.Lock()
	defer m.Unlock()
	return fn()
}
