// Package fsview 实现严格只读的磁盘目录列举与文件预览读取器。
//
// 安全防线：
// 1. 相对路径先经领域层 CleanRelPath 校验；
// 2. 逐段 Lstat 拒绝穿过符号链接或挂载点（含 Windows NTFS Junction）；
// 3. 结合 EvalSymlinks 二次校验最终路径严格落在授权根目录之内；
// 4. 目录树中的符号链接仅作为 symlink 条目返回目标路径，绝不跟随读取外部文件；
// 5. 文件读取先 Lstat 校验大小再用 LimitReader 有界读取，防止超大文件耗尽内存。
package fsview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// Reader 实现 fileview/app.DiskReader 接口。
type Reader struct{}

// NewReader 创建只读磁盘读取器。
func NewReader() Reader { return Reader{} }

// ListDir 列举 rootDir 下 relPath 目录的直接子项，不跟随符号链接。
func (Reader) ListDir(ctx context.Context, rootDir, relPath string) ([]fileview.Entry, error) {
	cleaned, err := fileview.CleanRelPath(relPath, true)
	if err != nil {
		return nil, err
	}
	evalRoot, err := resolveRoot(rootDir)
	if err != nil {
		return nil, err
	}
	dirPath, err := resolveContainedDir(evalRoot, cleaned)
	if err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %q 失败：%w", cleaned, err)
	}

	entries := make([]fileview.Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := de.Info()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("读取条目 %q 信息失败：%w", de.Name(), err)
		}
		entry, ok := buildEntry(cleaned, de.Name(), info)
		if !ok {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// ReadFile 只读预览 rootDir 下 relPath 处的文件或符号链接。
func (Reader) ReadFile(ctx context.Context, rootDir, relPath string) (fileview.FilePreview, error) {
	if err := ctx.Err(); err != nil {
		return fileview.FilePreview{}, err
	}
	cleaned, err := fileview.CleanRelPath(relPath, false)
	if err != nil {
		return fileview.FilePreview{}, err
	}
	evalRoot, err := resolveRoot(rootDir)
	if err != nil {
		return fileview.FilePreview{}, err
	}

	segs := strings.Split(cleaned, "/")
	parentRel := strings.Join(segs[:len(segs)-1], "/")
	parentDir, err := resolveContainedDir(evalRoot, parentRel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return absentPreview(cleaned), nil
		}
		return fileview.FilePreview{}, err
	}

	full := filepath.Join(parentDir, segs[len(segs)-1])
	info, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return absentPreview(cleaned), nil
		}
		return fileview.FilePreview{}, fmt.Errorf("读取文件 %q 信息失败：%w", cleaned, err)
	}

	if isSymlinkOrReparse(info, full, evalRoot) {
		target, readErr := os.Readlink(full)
		if readErr != nil {
			return fileview.FilePreview{}, fmt.Errorf("读取符号链接 %q 目标失败：%w", cleaned, readErr)
		}
		return fileview.FilePreview{
			Path:       cleaned,
			EntryKind:  fileview.PreviewSymlink,
			LinkTarget: target,
			Content:    fileview.Content{Kind: fileview.ContentAbsent},
		}, nil
	}
	if info.IsDir() {
		return fileview.FilePreview{}, fmt.Errorf("路径 %q 是目录，不能作为文件读取", cleaned)
	}
	if !info.Mode().IsRegular() {
		return fileview.FilePreview{}, fmt.Errorf("路径 %q 不是常规文件，无法读取", cleaned)
	}

	evalFull, err := filepath.EvalSymlinks(full)
	if err != nil || !isWithin(evalRoot, evalFull) {
		return fileview.FilePreview{}, fmt.Errorf("路径 %q 超出允许目录范围，拒绝访问", cleaned)
	}

	return readRegularFile(ctx, full, cleaned, info.Size())
}

func readRegularFile(ctx context.Context, full, cleaned string, statSize int64) (fileview.FilePreview, error) {
	if statSize > fileview.MaxPreviewBytes {
		size := statSize
		return fileview.FilePreview{
			Path:      cleaned,
			EntryKind: fileview.PreviewFile,
			Size:      &size,
			Content:   fileview.Content{Kind: fileview.ContentTooLarge, Size: size},
		}, nil
	}
	if err := ctx.Err(); err != nil {
		return fileview.FilePreview{}, err
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return absentPreview(cleaned), nil
		}
		return fileview.FilePreview{}, fmt.Errorf("打开文件 %q 失败：%w", cleaned, err)
	}
	defer func() { _ = f.Close() }()

	// 多读 1 字节用于检测 Lstat 之后文件被并发写大超限的情况。
	data, err := io.ReadAll(io.LimitReader(f, fileview.MaxPreviewBytes+1))
	if err != nil {
		return fileview.FilePreview{}, fmt.Errorf("读取文件 %q 失败：%w", cleaned, err)
	}
	if int64(len(data)) > fileview.MaxPreviewBytes {
		size := int64(len(data))
		if fi, statErr := f.Stat(); statErr == nil && fi.Size() > size {
			size = fi.Size()
		}
		return fileview.FilePreview{
			Path:      cleaned,
			EntryKind: fileview.PreviewFile,
			Size:      &size,
			Content:   fileview.Content{Kind: fileview.ContentTooLarge, Size: size},
		}, nil
	}

	size := int64(len(data))
	classified := fileview.ClassifyContent(data)
	hash := ""
	if classified.Kind == fileview.ContentText {
		hash = fileview.HashBytes(data)
	}
	return fileview.FilePreview{
		Path:        cleaned,
		EntryKind:   fileview.PreviewFile,
		Size:        &size,
		ContentHash: hash,
		Content:     classified,
	}, nil
}

func buildEntry(parentRel, name string, info os.FileInfo) (fileview.Entry, bool) {
	entryPath := name
	if parentRel != "" {
		entryPath = parentRel + "/" + name
	}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 || mode&os.ModeIrregular != 0 {
		return fileview.Entry{Name: name, Path: entryPath, Kind: fileview.EntrySymlink}, true
	}
	if info.IsDir() {
		return fileview.Entry{Name: name, Path: entryPath, Kind: fileview.EntryDir}, true
	}
	if mode.IsRegular() {
		size := info.Size()
		return fileview.Entry{Name: name, Path: entryPath, Kind: fileview.EntryFile, Size: &size}, true
	}
	return fileview.Entry{}, false
}

func absentPreview(cleaned string) fileview.FilePreview {
	return fileview.FilePreview{
		Path:      cleaned,
		EntryKind: fileview.PreviewMissing,
		Content:   fileview.Content{Kind: fileview.ContentAbsent},
	}
}

func resolveRoot(rootDir string) (string, error) {
	if rootDir == "" {
		return "", errors.New("根目录不能为空")
	}
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("解析根目录 %q 失败：%w", rootDir, err)
	}
	eval, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("根目录 %q 不可访问：%w", rootDir, err)
	}
	info, err := os.Stat(eval)
	if err != nil {
		return "", fmt.Errorf("根目录 %q 不可访问：%w", rootDir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("根目录 %q 不是目录", rootDir)
	}
	return eval, nil
}

// resolveContainedDir 逐段验证 relPath 落在 evalRoot 内，拒绝穿过符号链接或非目录段。
func resolveContainedDir(evalRoot, relPath string) (string, error) {
	if relPath == "" {
		return evalRoot, nil
	}
	cur := evalRoot
	for _, seg := range strings.Split(relPath, "/") {
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("目录 %q 不存在：%w", relPath, os.ErrNotExist)
			}
			return "", fmt.Errorf("访问目录 %q 失败：%w", relPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("路径 %q 包含符号链接，拒绝进入", relPath)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("路径 %q 不是目录", relPath)
		}
		evalCur, err := filepath.EvalSymlinks(cur)
		if err != nil || !isWithin(evalRoot, evalCur) {
			return "", fmt.Errorf("路径 %q 超出允许目录范围，拒绝访问", relPath)
		}
	}
	return cur, nil
}

// isSymlinkOrReparse 判断条目是否为符号链接或指向根目录之外的重解析点。
func isSymlinkOrReparse(info os.FileInfo, full, evalRoot string) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if evalFull, err := filepath.EvalSymlinks(full); err == nil && !isWithin(evalRoot, evalFull) {
		return true
	}
	return false
}

func isWithin(root, candidate string) bool {
	r, c := filepath.Clean(root), filepath.Clean(candidate)
	if runtime.GOOS == "windows" {
		r, c = strings.ToLower(r), strings.ToLower(c)
	}
	rel, err := filepath.Rel(r, c)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
