package cilogs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"eucli-repodesk-devtools/common/toolutil"
)

const (
	archiveLockFileName = ".archive.lock"
	lockPollStep        = 25 * time.Millisecond
	lockAcquireBudget   = 15 * time.Second
	lockStaleAge        = 2 * time.Minute
)

// withArchiveLock serializes archive index reload/merge/prune operations across
// concurrent processes (e.g. parallel dev-space worktrees sharing runtime/ci-logs).
func withArchiveLock(ctx context.Context, archiveDir string, nowFn func() time.Time, fn func() error) error {
	lockPath := filepath.Join(archiveDir, archiveLockFileName)
	deadline := nowFn().Add(lockAcquireBudget)
	retriedVanishedPerm := false

	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "pid=%d time=%s\n", os.Getpid(), nowFn().UTC().Format(time.RFC3339))
			_ = f.Close()
			defer func() { _ = os.Remove(lockPath) }()
			return fn()
		}
		retry, vanishedPerm := classifyLockOpenError(err, lockPath, retriedVanishedPerm)
		if !retry {
			return fmt.Errorf("创建归档锁文件失败: %w", err)
		}
		retriedVanishedPerm = vanishedPerm

		tryReclaimStaleLock(lockPath, nowFn())
		if !nowFn().Before(deadline) {
			return fmt.Errorf("等待归档锁超时 (%s): %s", lockAcquireBudget, lockPath)
		}
		if werr := toolutil.WaitContext(ctx, lockPollStep); werr != nil {
			return fmt.Errorf("等待归档锁被取消: %w", werr)
		}
	}
}

// classifyLockOpenError distinguishes lock contention (including transient
// Windows NTFS STATUS_DELETE_PENDING ERROR_ACCESS_DENIED while a prior holder
// unlinks .archive.lock) from genuine directory permission or I/O failures.
func classifyLockOpenError(err error, lockPath string, alreadyRetriedVanished bool) (retry bool, vanishedPerm bool) {
	if errors.Is(err, os.ErrExist) {
		return true, false
	}
	if runtime.GOOS != "windows" || !errors.Is(err, os.ErrPermission) {
		return false, false
	}
	_, statErr := os.Stat(lockPath)
	if statErr == nil || errors.Is(statErr, os.ErrPermission) {
		return true, false
	}
	if errors.Is(statErr, os.ErrNotExist) && !alreadyRetriedVanished {
		return true, true
	}
	return false, false
}

func tryReclaimStaleLock(lockPath string, now time.Time) {
	info, err := os.Stat(lockPath)
	if err != nil {
		return
	}
	if now.Sub(info.ModTime()) > lockStaleAge {
		_ = os.Remove(lockPath)
	}
}
