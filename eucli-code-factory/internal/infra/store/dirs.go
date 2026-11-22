package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Canonical 把已存在的路径规范为绝对、真实的形式：解析符号链接，Windows 上展开短文件名。
func Canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("无法取得 %s 的绝对路径：%w", path, err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("无法解析 %s：%w", abs, err)
	}
	return real, nil
}

// Dirs 操作运行区等目录。
type Dirs struct{}

// Ensure 确保目录存在。
func (Dirs) Ensure(paths ...string) error {
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败：%w", p, err)
		}
	}
	return nil
}

// Reset 删除目录后重建为空目录。
func (d Dirs) Reset(path string) error {
	if err := d.Remove(path); err != nil {
		return err
	}
	return d.Ensure(path)
}

// Remove 删除整棵目录；目录不存在时不报错。
func (Dirs) Remove(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("删除 %s 失败：%w", path, err)
	}
	return nil
}

// RemoveIfEmpty 在目录为空时删除它；目录不存在或不为空时不做任何事。
func (Dirs) RemoveIfEmpty(path string) error {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取目录 %s 失败：%w", path, err)
	}
	if len(entries) > 0 {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("删除空目录 %s 失败：%w", path, err)
	}
	return nil
}

// Exists 判断路径是否存在。
func (Dirs) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("检查 %s 失败：%w", path, err)
	}
	return true, nil
}

// ListDirs 返回 path 下的直接子目录名；目录不存在时返回空列表。
func (Dirs) ListDirs(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取目录 %s 失败：%w", path, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// Move 移动目录或文件到目标路径，必要时先创建目标父目录。
func (d Dirs) Move(src, dst string) error {
	if err := d.Ensure(filepath.Dir(dst)); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("移动 %s 到 %s 失败：%w", src, dst, err)
	}
	return nil
}
