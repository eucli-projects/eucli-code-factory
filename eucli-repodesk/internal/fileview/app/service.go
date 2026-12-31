// Package app 实现只读目录树列举与文件内容预览用例：
// 覆盖已登记空间根目录、已检出工作树（实时磁盘）与未检出本地分支（Git 提交树快照）。
package app

import (
	"context"
	"fmt"
	"time"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// TargetResolver 解析已登记根目录以及选定子仓库的主仓库路径与全部工作树/本地分支目标。
type TargetResolver interface {
	ResolveSpace(ctx context.Context, spaceID, repoID string) (fileview.SpaceLocation, error)
}

// DiskReader 以严格目录隔离方式读取磁盘目录和文件。
type DiskReader interface {
	ListDir(ctx context.Context, rootDir, relPath string) ([]fileview.Entry, error)
	ReadFile(ctx context.Context, rootDir, relPath string) (fileview.FilePreview, error)
}

// DiskOpener 以严格目录隔离方式按流打开任意大小的常规文件（支持 Range 媒体播放）。
type DiskOpener interface {
	OpenFile(ctx context.Context, rootDir, relPath string) (fileview.RawFile, error)
}

// DiskWriter 以原子替换和乐观并发哈希检测方式安全写入磁盘文本文件。
type DiskWriter interface {
	WriteFile(ctx context.Context, rootDir, relPath string, data []byte, expectedHash string, force bool) (fileview.SaveOutcome, error)
}

// GitTreeReader 从 Git 对象库只读列举指定提交的目录树并读取单文件快照。
type GitTreeReader interface {
	ListTree(ctx context.Context, worktree, commit, relPath string) ([]fileview.Entry, error)
	ReadBlob(ctx context.Context, worktree, commit, relPath string) (fileview.FilePreview, error)
}

// GitRawBlobReader 从 Git 对象库只读读取有界原始文件字节，供未检出分支媒体预览。
type GitRawBlobReader interface {
	ReadRawBlob(ctx context.Context, worktree, commit, relPath string) (fileview.RawFile, error)
}

// Deps 汇集文件视图用例依赖的外部能力与按需监听参数。
type Deps struct {
	Resolver     TargetResolver
	Disk         DiskReader
	DiskWriter   DiskWriter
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
	repoID string,
	scope fileview.Scope,
	targetName string,
	since uint64,
) (uint64, error) {
	if s.watches == nil {
		return 0, fmt.Errorf("文件视图未启用目录监听")
	}
	src, err := s.resolveSource(ctx, spaceID, repoID, scope, targetName)
	if err != nil {
		return 0, err
	}
	if src.kind != fileview.SourceDisk {
		return 0, fmt.Errorf("仅磁盘实时视图支持目录变化监听")
	}
	return s.watches.poll(ctx, fileWatchKey{space: spaceID, repo: src.repoID, scope: scope, target: src.targetName}, src.rootDir, since)
}

// ListTree 列举指定范围下 relPath 目录的直接子项，按 includeIgnored 控制是否折叠常见忽略构建目录。
func (s *Service) ListTree(
	ctx context.Context,
	spaceID string,
	repoID string,
	scope fileview.Scope,
	targetName string,
	relPath string,
	includeIgnored bool,
) (fileview.TreeListing, error) {
	cleanedPath, err := fileview.CleanRelPath(relPath, true)
	if err != nil {
		return fileview.TreeListing{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, repoID, scope, targetName)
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
		Repo:               src.repoID,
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
	repoID string,
	scope fileview.Scope,
	targetName string,
	relPath string,
) (fileview.FilePreview, error) {
	cleanedPath, err := fileview.CleanRelPath(relPath, false)
	if err != nil {
		return fileview.FilePreview{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, repoID, scope, targetName)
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
	preview.Repo = src.repoID
	preview.Target = src.targetName
	preview.Source = src.kind
	preview.Commit = src.commit
	preview.Path = cleanedPath
	return preview, nil
}

// OpenRawFile 以只读可定位流方式打开指定范围内的原始文件，供图片/视频内联预览与 HTTP Range 播放。
func (s *Service) OpenRawFile(
	ctx context.Context,
	spaceID string,
	repoID string,
	scope fileview.Scope,
	targetName string,
	relPath string,
) (fileview.RawFile, error) {
	cleanedPath, err := fileview.CleanRelPath(relPath, false)
	if err != nil {
		return fileview.RawFile{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, repoID, scope, targetName)
	if err != nil {
		return fileview.RawFile{}, err
	}

	switch src.kind {
	case fileview.SourceDisk:
		opener, ok := s.d.Disk.(DiskOpener)
		if !ok {
			return fileview.RawFile{}, fmt.Errorf("磁盘读取器未启用原始文件流式读取能力")
		}
		return opener.OpenFile(ctx, src.rootDir, cleanedPath)
	case fileview.SourceGit:
		rawReader, ok := s.d.Git.(GitRawBlobReader)
		if !ok {
			return fileview.RawFile{}, fmt.Errorf("Git 快照读取器未启用原始媒体流读取能力")
		}
		return rawReader.ReadRawBlob(ctx, src.repoWorktree, src.commit, cleanedPath)
	default:
		return fileview.RawFile{}, fmt.Errorf("未知文件来源：%q", src.kind)
	}
}

// WriteFile 原子保存指定实时磁盘范围内的单个文本文件，并校验外部并发修改冲突。
// 仅支持磁盘实时视图（空间根目录或已检出工作树）；Git 快照与 .git 内部路径一律拒绝。
func (s *Service) WriteFile(
	ctx context.Context,
	spaceID string,
	req fileview.SaveRequest,
) (fileview.SaveOutcome, error) {
	writer := s.diskWriter()
	if writer == nil {
		return fileview.SaveOutcome{}, fmt.Errorf("文件视图未启用写入能力")
	}
	cleanedPath, err := fileview.ValidateWritablePath(req.Path)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	data, err := fileview.ValidateSaveContent(req.Content)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	if err := fileview.ValidateSavePrecondition(req.ExpectedHash, req.Force); err != nil {
		return fileview.SaveOutcome{}, err
	}
	src, err := s.resolveSource(ctx, spaceID, req.Repo, req.Scope, req.Target)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	if src.kind != fileview.SourceDisk {
		return fileview.SaveOutcome{}, fmt.Errorf("只能编辑磁盘实时文件，Git 快照不支持直接修改")
	}
	outcome, err := writer.WriteFile(ctx, src.rootDir, cleanedPath, data, req.ExpectedHash, req.Force)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	if outcome.File != nil {
		outcome.File.Scope = req.Scope
		outcome.File.Repo = src.repoID
		outcome.File.Target = src.targetName
		outcome.File.Source = fileview.SourceDisk
		outcome.File.Path = cleanedPath
	}
	return outcome, nil
}

func (s *Service) diskWriter() DiskWriter {
	if s.d.DiskWriter != nil {
		return s.d.DiskWriter
	}
	if w, ok := s.d.Disk.(DiskWriter); ok {
		return w
	}
	return nil
}

type resolvedSource struct {
	kind         fileview.SourceKind
	repoID       string
	targetName   string
	rootDir      string
	repoWorktree string
	commit       string
}

func (s *Service) resolveSource(
	ctx context.Context,
	spaceID string,
	repoID string,
	scope fileview.Scope,
	targetName string,
) (resolvedSource, error) {
	if err := fileview.ValidateScope(scope, targetName); err != nil {
		return resolvedSource{}, err
	}
	lookupRepo := repoID
	if scope == fileview.ScopeSpace {
		lookupRepo = ""
	}
	loc, err := s.d.Resolver.ResolveSpace(ctx, spaceID, lookupRepo)
	if err != nil {
		return resolvedSource{}, err
	}
	if scope == fileview.ScopeSpace {
		if loc.Root == "" {
			return resolvedSource{}, fmt.Errorf("目录 %s 缺少根目录路径", spaceID)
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
			repoID:     loc.RepoID,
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
		return resolvedSource{}, fmt.Errorf("目录 %s 缺少可用的主仓库目录，无法读取 Git 快照", spaceID)
	}
	return resolvedSource{
		kind:         fileview.SourceGit,
		repoID:       loc.RepoID,
		targetName:   target.Name,
		repoWorktree: repoWorktree,
		commit:       target.Head,
	}, nil
}
