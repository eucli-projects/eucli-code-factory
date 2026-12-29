// Package app 实现只读目录树列举与文件内容预览用例：
// 覆盖已登记空间根目录、已检出工作树（实时磁盘）与未检出本地分支（Git 提交树快照）。
package app

import (
	"context"
	"fmt"
	"time"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// TargetResolver 解析已登记空间根目录、主仓库路径以及全部工作树与本地分支目标。
type TargetResolver interface {
	ResolveSpace(ctx context.Context, spaceID string) (fileview.SpaceLocation, error)
}

// DiskReader 以严格只读与目录隔离方式读取磁盘目录和文件。
type DiskReader interface {
	ListDir(ctx context.Context, rootDir, relPath string) ([]fileview.Entry, error)
	ReadFile(ctx context.Context, rootDir, relPath string) (fileview.FilePreview, error)
}

// GitTreeReader 从 Git 对象库只读列举指定提交的目录树并读取单文件快照。
type GitTreeReader interface {
	ListTree(ctx context.Context, worktree, commit, relPath string) ([]fileview.Entry, error)
	ReadBlob(ctx context.Context, worktree, commit, relPath string) (fileview.FilePreview, error)
}

// Deps 汇集文件视图用例依赖的外部能力与按需监听参数。
type Deps struct {
	Resolver     TargetResolver
	Disk         DiskReader
	Git          GitTreeReader
	Watch        Watch
	Debounce     time.Duration
	PollWait     time.Duration
	Idle         time.Duration
	OnWatchError func(error)
}

// Service 实现目录树、文件预览与按需目录监听用例，可并发调用。
type Service struct {
	d       Deps
	watches *fileWatches
}

// New 创建只读文件视图服务。
func New(d Deps) *Service {
	return &Service{d: d, watches: newFileWatches(d)}
}

// Close 停止全部按需文件监听并释放句柄。
func (s *Service) Close() {
	if s.watches != nil {
		s.watches.close()
	}
}

// Changes 按需监听当前浏览的实时磁盘目录：版本号与 since 不同时立即返回，
// 否则等到目录变化、超时或请求取消；离开页面停止轮询后空闲自动卸载监听。
func (s *Service) Changes(
	ctx context.Context,
	spaceID string,
	scope fileview.Scope,
	targetName string,
	since uint64,
) (uint64, error) {
	if s.watches == nil {
		return 0, fmt.Errorf("文件视图未启用目录监听")
	}
	src, err := s.resolveSource(ctx, spaceID, scope, targetName)
	if err != nil {
		return 0, err
	}
	if src.kind != fileview.SourceDisk {
		return 0, fmt.Errorf("仅磁盘实时视图支持目录变化监听")
	}
	return s.watches.poll(ctx, fileWatchKey{space: spaceID, scope: scope, target: src.targetName}, src.rootDir, since)
}

// ListTree 列举指定范围下 relPath 目录的直接子项，按 includeIgnored 控制是否折叠常见忽略构建目录。
func (s *Service) ListTree(
	ctx context.Context,
	spaceID string,
	scope fileview.Scope,
	targetName string,
	relPath string,
	includeIgnored bool,
) (fileview.TreeListing, error) {
	cleanedPath, err := fileview.CleanRelPath(relPath, true)
	if err != nil {
		return fileview.TreeListing{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, scope, targetName)
	if err != nil {
		return fileview.TreeListing{}, err
	}

	var rawEntries []fileview.Entry
	switch src.kind {
	case fileview.SourceDisk:
		rawEntries, err = s.d.Disk.ListDir(ctx, src.rootDir, cleanedPath)
	case fileview.SourceGit:
		rawEntries, err = s.d.Git.ListTree(ctx, src.repoWorktree, src.commit, cleanedPath)
	}
	if err != nil {
		return fileview.TreeListing{}, err
	}

	entries, hiddenCount := fileview.FilterAndSortEntries(rawEntries, includeIgnored)
	return fileview.TreeListing{
		Scope:              scope,
		Target:             src.targetName,
		Source:             src.kind,
		Commit:             src.commit,
		Path:               cleanedPath,
		IncludeIgnored:     includeIgnored,
		HiddenIgnoredCount: hiddenCount,
		Entries:            entries,
	}, nil
}

// ReadFile 只读预览指定范围下 relPath 处的文件（或符号链接 / 子模块 / 不存在占位）。
func (s *Service) ReadFile(
	ctx context.Context,
	spaceID string,
	scope fileview.Scope,
	targetName string,
	relPath string,
) (fileview.FilePreview, error) {
	cleanedPath, err := fileview.CleanRelPath(relPath, false)
	if err != nil {
		return fileview.FilePreview{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, scope, targetName)
	if err != nil {
		return fileview.FilePreview{}, err
	}

	var preview fileview.FilePreview
	switch src.kind {
	case fileview.SourceDisk:
		preview, err = s.d.Disk.ReadFile(ctx, src.rootDir, cleanedPath)
	case fileview.SourceGit:
		preview, err = s.d.Git.ReadBlob(ctx, src.repoWorktree, src.commit, cleanedPath)
	}
	if err != nil {
		return fileview.FilePreview{}, err
	}

	preview.Scope = scope
	preview.Target = src.targetName
	preview.Source = src.kind
	preview.Commit = src.commit
	preview.Path = cleanedPath
	return preview, nil
}

type resolvedSource struct {
	kind         fileview.SourceKind
	targetName   string
	rootDir      string
	repoWorktree string
	commit       string
}

func (s *Service) resolveSource(
	ctx context.Context,
	spaceID string,
	scope fileview.Scope,
	targetName string,
) (resolvedSource, error) {
	if err := fileview.ValidateScope(scope, targetName); err != nil {
		return resolvedSource{}, err
	}
	loc, err := s.d.Resolver.ResolveSpace(ctx, spaceID)
	if err != nil {
		return resolvedSource{}, err
	}
	if scope == fileview.ScopeSpace {
		if loc.Root == "" {
			return resolvedSource{}, fmt.Errorf("空间 %s 缺少根目录路径", spaceID)
		}
		return resolvedSource{kind: fileview.SourceDisk, rootDir: loc.Root}, nil
	}

	target, err := fileview.FindTarget(loc.Targets, targetName)
	if err != nil {
		return resolvedSource{}, err
	}
	if target.CheckedOut {
		if target.Problem != "" {
			return resolvedSource{}, fmt.Errorf("目标 %s 当前不可查看：%s", target.Name, target.Problem)
		}
		if target.Worktree == "" {
			return resolvedSource{}, fmt.Errorf("目标 %s 缺少工作树路径", target.Name)
		}
		return resolvedSource{
			kind:       fileview.SourceDisk,
			targetName: target.Name,
			rootDir:    target.Worktree,
		}, nil
	}

	if target.Head == "" {
		if target.Problem != "" {
			return resolvedSource{}, fmt.Errorf("分支 %s 当前不可查看：%s", target.Name, target.Problem)
		}
		return resolvedSource{}, fmt.Errorf("分支 %s 尚无提交，无法读取 Git 快照", target.Name)
	}
	repoWorktree := loc.RepoRoot
	if repoWorktree == "" {
		for _, candidate := range loc.Targets {
			if candidate.Main && candidate.Worktree != "" {
				repoWorktree = candidate.Worktree
				break
			}
		}
	}
	if repoWorktree == "" {
		return resolvedSource{}, fmt.Errorf("空间 %s 缺少可用的主仓库目录，无法读取 Git 快照", spaceID)
	}
	return resolvedSource{
		kind:         fileview.SourceGit,
		targetName:   target.Name,
		repoWorktree: repoWorktree,
		commit:       target.Head,
	}, nil
}
