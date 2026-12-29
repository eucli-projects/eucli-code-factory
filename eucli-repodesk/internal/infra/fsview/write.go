package fsview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// pathLocker 按规范绝对路径对同一文件的并发写入串行化，不同文件互不阻塞。
type pathLocker struct {
	mu    sync.Mutex
	locks map[string]*pathLockEntry
}

type pathLockEntry struct {
	mu   sync.Mutex
	refs int
}

var globalWriteLocks = &pathLocker{locks: map[string]*pathLockEntry{}}

func (l *pathLocker) lock(canonicalPath string) func() {
	key := filepath.Clean(canonicalPath)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	l.mu.Lock()
	entry, ok := l.locks[key]
	if !ok {
		entry = &pathLockEntry{}
		l.locks[key] = entry
	}
	entry.refs++
	l.mu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		l.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(l.locks, key)
		}
		l.mu.Unlock()
	}
}

// WriteFile 在授权根目录边界内原子保存文本文件，并通过 expectedHash 检测外部并发改动。
//
// 安全防线与并发契约：
//  1. 路径经 ValidateWritablePath 校验，拒绝越界与任何 .git 内部路径；
//  2. 父目录与目标文件经 Lstat + EvalSymlinks 校验，拒绝符号链接、目录与非规则文件；
//  3. 按规范路径加锁串行化同文件写入，避免检查与落盘之间竞态；
//  4. 非强制模式下校验磁盘最新哈希：若磁盘已被外部改动、删除或变为二进制/过大，返回结构化 Conflict；
//     若磁盘当前字节恰好与待写入字节一致，幂等返回 Saved；
//  5. 同目录临时文件写入、Sync 后原子替换，保留既有文件权限位。
func (Reader) WriteFile(
	ctx context.Context,
	rootDir, relPath string,
	data []byte,
	expectedHash string,
	force bool,
) (fileview.SaveOutcome, error) {
	if err := ctx.Err(); err != nil {
		return fileview.SaveOutcome{}, err
	}
	cleaned, err := fileview.ValidateWritablePath(relPath)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	if err := fileview.ValidateSavePrecondition(expectedHash, force); err != nil {
		return fileview.SaveOutcome{}, err
	}
	evalRoot, err := resolveRoot(rootDir)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}

	segs := strings.Split(cleaned, "/")
	parentRel := strings.Join(segs[:len(segs)-1], "/")
	parentDir, err := resolveContainedDir(evalRoot, parentRel)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	full := filepath.Join(parentDir, segs[len(segs)-1])

	unlock := globalWriteLocks.lock(full)
	defer unlock()

	return writeLockedFile(ctx, evalRoot, parentDir, full, cleaned, data, expectedHash, force)
}

func writeLockedFile(
	ctx context.Context,
	evalRoot, parentDir, full, cleaned string,
	data []byte,
	expectedHash string,
	force bool,
) (fileview.SaveOutcome, error) {
	newHash := fileview.HashBytes(data)
	perm, earlyOutcome, err := prepareWriteTarget(ctx, evalRoot, full, cleaned, expectedHash, newHash, force)
	if err != nil {
		return fileview.SaveOutcome{}, err
	}
	if earlyOutcome != nil {
		return *earlyOutcome, nil
	}

	if err := atomicReplaceFile(parentDir, full, data, perm); err != nil {
		return fileview.SaveOutcome{}, fmt.Errorf("保存文件 %q 失败：%w", cleaned, err)
	}
	size := int64(len(data))
	preview := &fileview.FilePreview{
		Path:        cleaned,
		EntryKind:   fileview.PreviewFile,
		Size:        &size,
		ContentHash: newHash,
		Content:     fileview.ClassifyContent(data),
	}
	return fileview.SaveOutcome{Status: fileview.SaveStatusSaved, File: preview}, nil
}

func prepareWriteTarget(
	ctx context.Context,
	evalRoot, full, cleaned, expectedHash, newHash string,
	force bool,
) (os.FileMode, *fileview.SaveOutcome, error) {
	info, err := os.Lstat(full)
	if errors.Is(err, os.ErrNotExist) {
		if force {
			return 0o644, nil, nil
		}
		outcome := fileview.SaveOutcome{
			Status:   fileview.SaveStatusConflict,
			Conflict: &fileview.SaveConflict{DiskState: fileview.ConflictDiskDeleted},
		}
		return 0, &outcome, nil
	}
	if err != nil {
		return 0, nil, fmt.Errorf("检查文件 %q 状态失败：%w", cleaned, err)
	}
	if err := ensureWritableRegular(info, full, evalRoot, cleaned); err != nil {
		return 0, nil, err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if force {
		return perm, nil, nil
	}
	conflict, alreadyEqual, err := checkDiskPrecondition(ctx, full, cleaned, info.Size(), expectedHash, newHash)
	if err != nil {
		return 0, nil, err
	}
	if alreadyEqual != nil {
		outcome := fileview.SaveOutcome{Status: fileview.SaveStatusSaved, File: alreadyEqual}
		return 0, &outcome, nil
	}
	if conflict != nil {
		outcome := fileview.SaveOutcome{Status: fileview.SaveStatusConflict, Conflict: conflict}
		return 0, &outcome, nil
	}
	return perm, nil, nil
}

func ensureWritableRegular(info os.FileInfo, full, evalRoot, cleaned string) error {
	if isSymlinkOrReparse(info, full, evalRoot) {
		return fmt.Errorf("路径 %q 是符号链接，拒绝写入", cleaned)
	}
	if info.IsDir() {
		return fmt.Errorf("路径 %q 是目录，不能作为文件保存", cleaned)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("路径 %q 不是常规文件，拒绝写入", cleaned)
	}
	evalFull, err := filepath.EvalSymlinks(full)
	if err != nil || !isWithin(evalRoot, evalFull) {
		return fmt.Errorf("路径 %q 超出允许目录范围，拒绝写入", cleaned)
	}
	return nil
}

func checkDiskPrecondition(
	ctx context.Context,
	full, cleaned string,
	statSize int64,
	expectedHash, newHash string,
) (*fileview.SaveConflict, *fileview.FilePreview, error) {
	current, err := readRegularFile(ctx, full, cleaned, statSize)
	if err != nil {
		return nil, nil, err
	}
	if current.EntryKind == fileview.PreviewMissing {
		return &fileview.SaveConflict{DiskState: fileview.ConflictDiskDeleted}, nil, nil
	}
	switch current.Content.Kind {
	case fileview.ContentTooLarge:
		return &fileview.SaveConflict{
			DiskState: fileview.ConflictDiskTooLarge,
			DiskSize:  current.Size,
		}, nil, nil
	case fileview.ContentBinary:
		return &fileview.SaveConflict{
			DiskState: fileview.ConflictDiskBinary,
			DiskSize:  current.Size,
		}, nil, nil
	case fileview.ContentText:
		if current.ContentHash == expectedHash {
			return nil, nil, nil
		}
		if current.ContentHash == newHash {
			return nil, &current, nil
		}
		return &fileview.SaveConflict{
			DiskState:   fileview.ConflictDiskModified,
			DiskContent: current.Content.Text,
			DiskHash:    current.ContentHash,
			DiskSize:    current.Size,
		}, nil, nil
	default:
		return &fileview.SaveConflict{DiskState: fileview.ConflictDiskDeleted}, nil, nil
	}
}

func atomicReplaceFile(parentDir, full string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(parentDir, ".eucli-rd-save-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpName, perm)
	}
	if err := os.Rename(tmpName, full); err != nil {
		return err
	}
	cleanup = false
	return nil
}
