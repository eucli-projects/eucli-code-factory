// Package app 实现 Git 视图的用例：列出可查看的目标、提交图、提交详情、工作区状态、文件两侧内容，
// 以及“有变化就通知”的长轮询。全部只读。
package app

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	gitview "eucli-code-factory/internal/gitview/domain"
	space "eucli-code-factory/internal/space/domain"
)

// Targets 列出开发空间中可查看的目标：主分支在前，随后是登记分支。
type Targets interface {
	Targets(ctx context.Context, id space.ID) ([]gitview.Target, error)
}

// Reader 读取仓库。worktree 是仓库内任一工作树的路径；提交类查询与具体工作树无关。
type Reader interface {
	Log(ctx context.Context, worktree string, tips []string, skip, limit int) (gitview.LogPage, error)
	Commit(ctx context.Context, worktree, commit string) (gitview.CommitDetail, error)
	Status(ctx context.Context, worktree string) (gitview.WorktreeStatus, error)
	File(ctx context.Context, worktree string, q gitview.FileQuery) (gitview.FilePair, error)
	Files(ctx context.Context, worktree string, q gitview.FilesQuery) ([]gitview.FileContent, error)
}

// Watch 递归监听目录：有变化时调用 onChange（可能很频繁，须很快返回）；监听因错误中止时调用一次 onFail。
type Watch func(dir string, onChange func(), onFail func(error)) (io.Closer, error)

// Deps 汇集 Git 视图依赖的外部能力与时间参数。
type Deps struct {
	Targets Targets
	Reader  Reader
	Watch   Watch
	// Debounce 是文件变化后等待平静的时间，之后才重算状态。
	Debounce time.Duration
	// PollWait 是长轮询在没有变化时最多等待的时间。
	PollWait time.Duration
	// Idle 是一个目标没人轮询多久之后停止监听。
	Idle time.Duration
	// OnWatchError 接收监听或后台重算中的错误（如写日志）。
	OnWatchError func(error)
}

// Service 实现 Git 视图用例，可并发使用。
type Service struct {
	d       Deps
	commits *commitCache
	watches *watches
}

// New 创建 Git 视图服务。
func New(d Deps) *Service {
	return &Service{d: d, commits: newCommitCache(commitCacheSize), watches: newWatches(d)}
}

// Close 停止全部监听。
func (s *Service) Close() { s.watches.close() }

// Targets 列出可查看的目标。
func (s *Service) Targets(ctx context.Context, id space.ID) ([]gitview.Target, error) {
	return s.d.Targets.Targets(ctx, id)
}

// Log 返回提交图的一页：target 为空时从全部目标的 HEAD 出发，否则只从该目标出发。
func (s *Service) Log(ctx context.Context, id space.ID, target string, skip, limit int) (gitview.LogPage, error) {
	skip, limit, err := gitview.LogWindow(skip, limit)
	if err != nil {
		return gitview.LogPage{}, err
	}
	targets, main, err := s.targets(ctx, id)
	if err != nil {
		return gitview.LogPage{}, err
	}
	tips, err := gitview.Tips(targets, target)
	if err != nil {
		return gitview.LogPage{}, err
	}
	return s.d.Reader.Log(ctx, main.Worktree, tips, skip, limit)
}

// Commit 返回一次提交的详情与文件改动。提交内容不可变，结果按仓库与提交号缓存。
func (s *Service) Commit(ctx context.Context, id space.ID, commit string) (gitview.CommitDetail, error) {
	if err := branch.ValidateCommit(commit); err != nil {
		return gitview.CommitDetail{}, err
	}
	_, main, err := s.targets(ctx, id)
	if err != nil {
		return gitview.CommitDetail{}, err
	}
	key := main.GitDir + "\x00" + commit
	if d, ok := s.commits.get(key); ok {
		return d, nil
	}
	d, err := s.d.Reader.Commit(ctx, main.Worktree, commit)
	if err != nil {
		return gitview.CommitDetail{}, err
	}
	s.commits.put(key, d)
	return d, nil
}

// Status 返回目标工作树的未提交改动。
func (s *Service) Status(ctx context.Context, id space.ID, target string) (gitview.WorktreeStatus, error) {
	t, err := s.viewable(ctx, id, target)
	if err != nil {
		return gitview.WorktreeStatus{}, err
	}
	return s.d.Reader.Status(ctx, t.Worktree)
}

// File 返回文件改动前后的两份内容。
func (s *Service) File(ctx context.Context, id space.ID, q gitview.FileQuery) (gitview.FilePair, error) {
	if err := q.Validate(); err != nil {
		return gitview.FilePair{}, err
	}
	worktree, err := s.fileWorktree(ctx, id, q.Scope)
	if err != nil {
		return gitview.FilePair{}, err
	}
	return s.d.Reader.File(ctx, worktree, q)
}

// Files 一次取多个文件的内容。范围参数只校验一次，逐个文件由读取器处理。
func (s *Service) Files(ctx context.Context, id space.ID, q gitview.FilesQuery) ([]gitview.FileContent, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	worktree, err := s.fileWorktree(ctx, id, q.Scope)
	if err != nil {
		return nil, err
	}
	return s.d.Reader.Files(ctx, worktree, q)
}

// fileWorktree 定位范围参数该用哪个工作树：
// 提交中的文件内容与具体工作树无关，统一走主分支；暂存与未暂存走目标自己的工作树。
func (s *Service) fileWorktree(ctx context.Context, id space.ID, scope gitview.FileScope) (string, error) {
	if scope.Side == gitview.SideCommit {
		_, main, err := s.targets(ctx, id)
		if err != nil {
			return "", err
		}
		return main.Worktree, nil
	}
	t, err := s.viewable(ctx, id, scope.Target)
	if err != nil {
		return "", err
	}
	return t.Worktree, nil
}

// Changes 是长轮询：目标的版本号与 since 不同时立即返回当前版本号，否则等到有变化或超时。
// 第一次调用（since 为 0）开始监听该目标；没人轮询一段时间后自动停止。
// 版本号在服务器运行期间全局递增，重新开始监听也不会与旧值重复。
func (s *Service) Changes(ctx context.Context, id space.ID, target string, since uint64) (uint64, error) {
	t, err := s.viewable(ctx, id, target)
	if err != nil {
		return 0, err
	}
	return s.watches.poll(ctx, watchKey{space: id.String(), target: t.Name}, t, since)
}

// targets 列出目标并取出主分支：提交类查询都经主分支的工作树读取。
func (s *Service) targets(ctx context.Context, id space.ID) ([]gitview.Target, gitview.Target, error) {
	targets, err := s.d.Targets.Targets(ctx, id)
	if err != nil {
		return nil, gitview.Target{}, err
	}
	main, err := gitview.Main(targets)
	if err != nil {
		return nil, gitview.Target{}, err
	}
	return targets, main, nil
}

// viewable 返回指定目标，并要求它的工作树当前可以查看。
func (s *Service) viewable(ctx context.Context, id space.ID, name string) (gitview.Target, error) {
	if name == "" {
		return gitview.Target{}, fmt.Errorf("缺少参数 target")
	}
	targets, err := s.d.Targets.Targets(ctx, id)
	if err != nil {
		return gitview.Target{}, err
	}
	t, err := gitview.Find(targets, name)
	if err != nil {
		return gitview.Target{}, err
	}
	if t.Head == "" {
		return gitview.Target{}, fmt.Errorf("目标 %s 当前不可查看：%s", t.Name, t.Problem)
	}
	return t, nil
}

// commitCacheSize 是缓存的提交详情条数上限。
const commitCacheSize = 256

// commitCache 是按插入顺序淘汰的定长缓存。
type commitCache struct {
	mu    sync.Mutex
	cap   int
	order []string
	items map[string]gitview.CommitDetail
}

func newCommitCache(capacity int) *commitCache {
	return &commitCache{cap: capacity, items: map[string]gitview.CommitDetail{}}
}

func (c *commitCache) get(key string) (gitview.CommitDetail, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.items[key]
	return d, ok
}

func (c *commitCache) put(key string, d gitview.CommitDetail) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; ok {
		return
	}
	if len(c.order) == c.cap {
		delete(c.items, c.order[0])
		c.order = c.order[1:]
	}
	c.order = append(c.order, key)
	c.items[key] = d
}
