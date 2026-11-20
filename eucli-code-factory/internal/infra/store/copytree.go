package store

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// copyTree 把 src 下的全部内容复制到已存在的目录 dest 中，保留子目录结构与文件权限。
// 只支持普通文件与目录；遇到符号链接等其他类型时报错。
func copyTree(src, dest string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", path, err)
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("无法取得 %s 相对 %s 的路径：%w", path, src, err)
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dest, rel)
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", path, err)
		}
		switch {
		case info.IsDir():
			if err := os.Mkdir(target, info.Mode().Perm()|0o700); err != nil {
				return fmt.Errorf("创建目录 %s 失败：%w", target, err)
			}
			return nil
		case info.Mode().IsRegular():
			return copyFile(path, target, info.Mode().Perm())
		default:
			return fmt.Errorf("无法复制 %s：只支持普通文件与目录，实际类型为 %s", path, info.Mode().Type())
		}
	})
}

// copyFile 把 src 复制为新文件 dest；dest 已存在时报错。
func copyFile(src, dest string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("创建 %s 失败：%w", dest, err)
	}
	_, cerr := io.Copy(out, in)
	if err := errors.Join(cerr, out.Close()); err != nil {
		return fmt.Errorf("复制 %s 到 %s 失败：%w", src, dest, err)
	}
	return nil
}
