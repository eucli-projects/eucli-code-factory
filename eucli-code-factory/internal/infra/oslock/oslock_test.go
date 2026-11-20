package oslock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const helperEnv = "EUCLI_OSLOCK_HELPER"

func TestMain(m *testing.M) {
	if path := os.Getenv(helperEnv); path != "" {
		// 获得锁后直接退出，不释放：验证进程退出时锁由操作系统释放。
		if _, err := TryLock(path); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestSecondLockFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("锁被占用时应返回 ErrLocked，实际：%v", err)
	}
	if err := first.Unlock(); err != nil {
		t.Fatal(err)
	}
	again, err := TryLock(path)
	if err != nil {
		t.Fatalf("释放后应能再次获得锁：%v", err)
	}
	_ = again.Unlock()
}

func TestLockReleasedWhenProcessExits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("辅助进程失败：%v %s", err, out)
	}
	l, err := TryLock(path)
	if err != nil {
		t.Fatalf("持有者退出后应能获得锁：%v", err)
	}
	_ = l.Unlock()
}
