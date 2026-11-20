// Package oslock 提供操作系统文件锁。锁由操作系统持有，进程退出时自动释放。
package oslock

import (
	"errors"
	"fmt"
	"os"
)

// ErrLocked 表示锁已被其他持有者占用。
var ErrLocked = errors.New("锁已被其他进程持有")

// Lock 是一把已获得的文件锁。
type Lock struct {
	f *os.File
}

// TryLock 尝试获得 path 上的排他锁，不等待。文件不存在时创建。
func TryLock(path string) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("打开锁文件 %s 失败：%w", path, err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		if errors.Is(err, ErrLocked) {
			return nil, fmt.Errorf("%s：%w", path, ErrLocked)
		}
		return nil, fmt.Errorf("锁定 %s 失败：%w", path, err)
	}
	return &Lock{f: f}, nil
}

// Unlock 释放锁。
func (l *Lock) Unlock() error {
	uerr := unlockFile(l.f)
	cerr := l.f.Close()
	return errors.Join(uerr, cerr)
}

// Close 释放锁，使 Lock 可以作为 io.Closer 使用。
func (l *Lock) Close() error { return l.Unlock() }
