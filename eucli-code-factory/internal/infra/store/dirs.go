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
