//go:build windows

package fswatch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchReportsNestedChangesAndCloses(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	changed := make(chan struct{}, 64)
	failed := make(chan error, 1)
	w, err := Watch(dir, func() { changed <- struct{}{} }, func(err error) { failed <- err })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a", "b", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("深层目录写入文件后没有收到变化通知")
	}
	if err := w.Close(); err != nil {
		t.Fatalf("关闭监听失败：%v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("重复关闭监听失败：%v", err)
	}
	select {
	case err := <-failed:
		t.Fatalf("正常关闭不应报告中止：%v", err)
	default:
	}
}

func TestWatchMissingDirFails(t *testing.T) {
	if _, err := Watch(filepath.Join(t.TempDir(), "missing"), func() {}, func(error) {}); err == nil {
		t.Fatal("监听不存在的目录应当报错")
	}
}
