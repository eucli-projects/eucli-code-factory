package fsview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fileview "eucli-repodesk/internal/fileview/domain"
)

func TestWriteFileHappyPathAndConflictDetection(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "notes", "demo.md")
	writeDiskFile(t, target, []byte("line1\r\nline2\r\n"))

	r := NewReader()
	ctx := context.Background()

	initial, err := r.ReadFile(ctx, root, "notes/demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if initial.ContentHash == "" {
		t.Fatal("磁盘文本文件应返回非空 ContentHash")
	}

	// 1. 携带正确基线哈希保存成功，返回新哈希且保留 CRLF 字节。
	saved, err := r.WriteFile(ctx, root, "notes/demo.md", []byte("line1\r\nline2-edited\r\n"), initial.ContentHash, false)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != fileview.SaveStatusSaved || saved.File == nil {
		t.Fatalf("期望保存成功，实际 %+v", saved)
	}
	if saved.File.ContentHash == initial.ContentHash {
		t.Fatal("保存后 ContentHash 应更新")
	}
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "line1\r\nline2-edited\r\n" {
		t.Fatalf("落盘字节不符：%q %v", string(raw), err)
	}

	// 2. 外部进程修改磁盘文件后，用旧哈希保存应返回 Conflict 并携带最新磁盘内容与哈希。
	writeDiskFile(t, target, []byte("external-version\r\n"))
	conflict, err := r.WriteFile(ctx, root, "notes/demo.md", []byte("my-unsaved-version\r\n"), saved.File.ContentHash, false)
	if err != nil {
		t.Fatal(err)
	}
	if conflict.Status != fileview.SaveStatusConflict || conflict.Conflict == nil {
		t.Fatalf("外部修改后期望返回冲突，实际 %+v", conflict)
	}
	if conflict.Conflict.DiskState != fileview.ConflictDiskModified ||
		conflict.Conflict.DiskContent != "external-version\r\n" ||
		conflict.Conflict.DiskHash != fileview.HashBytes([]byte("external-version\r\n")) {
		t.Fatalf("冲突详情不对：%+v", conflict.Conflict)
	}

	// 3. 冲突二选一：用户选择保留我的版本，使用冲突返回的最新 DiskHash 覆盖成功。
	resolved, err := r.WriteFile(ctx, root, "notes/demo.md", []byte("my-unsaved-version\r\n"), conflict.Conflict.DiskHash, false)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Status != fileview.SaveStatusSaved || resolved.File == nil {
		t.Fatalf("按最新 DiskHash 解决冲突应保存成功：%+v", resolved)
	}
	raw, err = os.ReadFile(target)
	if err != nil || string(raw) != "my-unsaved-version\r\n" {
		t.Fatalf("覆盖写入后内容不对：%q %v", string(raw), err)
	}
}

func TestWriteFileHandlesDeletedBinaryTooLargeAndIdempotentSameContent(t *testing.T) {
	root := t.TempDir()
	r := NewReader()
	ctx := context.Background()

	// 1. 磁盘与待保存内容恰好一致时幂等成功，避免无差异冲突弹窗。
	p1 := filepath.Join(root, "same.txt")
	writeDiskFile(t, p1, []byte("v1"))
	first, _ := r.ReadFile(ctx, root, "same.txt")
	writeDiskFile(t, p1, []byte("v2"))
	sameRes, err := r.WriteFile(ctx, root, "same.txt", []byte("v2"), first.ContentHash, false)
	if err != nil || sameRes.Status != fileview.SaveStatusSaved || sameRes.File == nil {
		t.Fatalf("与磁盘最新字节完全相同时应幂等返回 Saved：%+v %v", sameRes, err)
	}

	// 2. 磁盘文件已被外部删除 -> 返回 deleted 冲突；force=true 可按用户选择写回。
	if err := os.Remove(p1); err != nil {
		t.Fatal(err)
	}
	delRes, err := r.WriteFile(ctx, root, "same.txt", []byte("recreate"), first.ContentHash, false)
	if err != nil || delRes.Status != fileview.SaveStatusConflict || delRes.Conflict == nil || delRes.Conflict.DiskState != fileview.ConflictDiskDeleted {
		t.Fatalf("外部删除后应返回 deleted 冲突：%+v %v", delRes, err)
	}
	recreated, err := r.WriteFile(ctx, root, "same.txt", []byte("recreate"), "", true)
	if err != nil || recreated.Status != fileview.SaveStatusSaved {
		t.Fatalf("force=true 应允许重建已删文件：%+v %v", recreated, err)
	}

	// 3. 磁盘文件被外部改成二进制 -> 返回 binary 冲突。
	writeDiskFile(t, p1, []byte{0x00, 0x01, 0x02})
	binRes, err := r.WriteFile(ctx, root, "same.txt", []byte("text"), first.ContentHash, false)
	if err != nil || binRes.Status != fileview.SaveStatusConflict || binRes.Conflict == nil || binRes.Conflict.DiskState != fileview.ConflictDiskBinary {
		t.Fatalf("外部改为二进制后应返回 binary 冲突：%+v %v", binRes, err)
	}

	// 4. 磁盘文件被外部写大超限 -> 返回 tooLarge 冲突。
	writeDiskFile(t, p1, make([]byte, fileview.MaxPreviewBytes+8))
	bigRes, err := r.WriteFile(ctx, root, "same.txt", []byte("text"), first.ContentHash, false)
	if err != nil || bigRes.Status != fileview.SaveStatusConflict || bigRes.Conflict == nil || bigRes.Conflict.DiskState != fileview.ConflictDiskTooLarge {
		t.Fatalf("外部写大超限后应返回 tooLarge 冲突：%+v %v", bigRes, err)
	}
}

func TestWriteFileBlocksSecurityBoundaries(t *testing.T) {
	root := t.TempDir()
	writeDiskFile(t, filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"))
	if err := os.MkdirAll(filepath.Join(root, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := NewReader()
	ctx := context.Background()
	h := fileview.HashBytes([]byte("x"))

	for _, bad := range []string{"../out.txt", ".git/HEAD", "subdir"} {
		if _, err := r.WriteFile(ctx, root, bad, []byte("hack"), h, true); err == nil {
			t.Errorf("WriteFile 应拒绝路径 %q", bad)
		}
	}
	if _, err := r.WriteFile(ctx, root, "missing-dir/new.txt", []byte("x"), h, true); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("父目录不存在时应拒绝写入：%v", err)
	}
}
