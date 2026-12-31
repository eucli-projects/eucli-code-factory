package fsview

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// OpenFile 在与 ReadFile 完全一致的五层路径与符号链接防线下，以只读流方式打开任意大小的常规文件，
// 供 HTTP Range 媒体预览（大图、高清视频）零内存膨胀直出。
func (Reader) OpenFile(ctx context.Context, rootDir, relPath string) (fileview.RawFile, error) {
	if err := ctx.Err(); err != nil {
		return fileview.RawFile{}, err
	}
	cleaned, err := fileview.CleanRelPath(relPath, false)
	if err != nil {
		return fileview.RawFile{}, err
	}
	evalRoot, err := resolveRoot(rootDir)
	if err != nil {
		return fileview.RawFile{}, err
	}

	segs := strings.Split(cleaned, "/")
	parentRel := strings.Join(segs[:len(segs)-1], "/")
	parentDir, err := resolveContainedDir(evalRoot, parentRel)
	if err != nil {
		return fileview.RawFile{}, err
	}

	full := filepath.Join(parentDir, segs[len(segs)-1])
	info, err := os.Lstat(full)
	if err != nil {
		return fileview.RawFile{}, err
	}
	if isSymlinkOrReparse(info, full, evalRoot) {
		return fileview.RawFile{}, fmt.Errorf("路径 %q 是符号链接，拒绝跟随读取原始字节", cleaned)
	}
	if info.IsDir() {
		return fileview.RawFile{}, fmt.Errorf("路径 %q 是目录，不能作为文件读取", cleaned)
	}
	if !info.Mode().IsRegular() {
		return fileview.RawFile{}, fmt.Errorf("路径 %q 不是常规文件，无法读取", cleaned)
	}

	evalFull, err := filepath.EvalSymlinks(full)
	if err != nil || !isWithin(evalRoot, evalFull) {
		return fileview.RawFile{}, fmt.Errorf("路径 %q 超出允许目录范围，拒绝访问", cleaned)
	}

	f, err := os.Open(full)
	if err != nil {
		return fileview.RawFile{}, err
	}
	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fileview.RawFile{}, fmt.Errorf("读取打开文件 %q 元信息失败：%w", cleaned, err)
	}
	mime, _ := fileview.MediaMIMEForPath(cleaned)
	return fileview.RawFile{
		Reader:      f,
		Name:        path.Base(cleaned),
		Size:        stat.Size(),
		ModTime:     stat.ModTime(),
		ContentType: mime,
	}, nil
}
