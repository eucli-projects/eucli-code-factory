package fsview

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	fileview "eucli-code-factory/internal/fileview/domain"
)

func writeDiskFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListDirAndReadFileBasicTypes(t *testing.T) {
	root := t.TempDir()
	writeDiskFile(t, filepath.Join(root, "README.md"), []byte("# Title\nline2\n"))
	writeDiskFile(t, filepath.Join(root, "sub", "empty.txt"), []byte{})
	writeDiskFile(t, filepath.Join(root, "sub", "raw.bin"), []byte{0x00, 0x01, 0x02})
	writeDiskFile(t, filepath.Join(root, "sub", "big.txt"), make([]byte, fileview.MaxPreviewBytes+5))

	reader := NewReader()
	ctx := context.Background()

	rootEntries, err := reader.ListDir(ctx, root, "")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]fileview.Entry{}
	for _, e := range rootEntries {
		byName[e.Name] = e
	}
	if e := byName["sub"]; e.Kind != fileview.EntryDir || e.Path != "sub" || e.Size != nil {
		t.Fatalf("目录条目不对：%+v", e)
	}
	if e := byName["README.md"]; e.Kind != fileview.EntryFile || e.Path != "README.md" || e.Size == nil || *e.Size != 14 {
		t.Fatalf("文件条目不对：%+v", e)
	}

	txt, err := reader.ReadFile(ctx, root, "README.md")
	if err != nil || txt.EntryKind != fileview.PreviewFile || txt.Content.Kind != fileview.ContentText || txt.Content.Text != "# Title\nline2\n" {
		t.Fatalf("文本读取不对：%+v %v", txt, err)
	}

	empty, err := reader.ReadFile(ctx, root, "sub/empty.txt")
	if err != nil || empty.EntryKind != fileview.PreviewFile || empty.Content.Kind != fileview.ContentText || empty.Content.Text != "" || *empty.Size != 0 {
		t.Fatalf("空文件读取不对：%+v %v", empty, err)
	}

	bin, err := reader.ReadFile(ctx, root, "sub/raw.bin")
	if err != nil || bin.EntryKind != fileview.PreviewFile || bin.Content.Kind != fileview.ContentBinary || bin.Content.Size != 3 {
		t.Fatalf("二进制读取不对：%+v %v", bin, err)
	}

	big, err := reader.ReadFile(ctx, root, "sub/big.txt")
	if err != nil || big.EntryKind != fileview.PreviewFile || big.Content.Kind != fileview.ContentTooLarge || big.Content.Size != fileview.MaxPreviewBytes+5 {
		t.Fatalf("超大文件读取不对：%+v %v", big, err)
	}

	absent, err := reader.ReadFile(ctx, root, "sub/missing.txt")
	if err != nil || absent.EntryKind != fileview.PreviewMissing || absent.Content.Kind != fileview.ContentAbsent {
		t.Fatalf("缺失文件应返回 Missing：%+v %v", absent, err)
	}

	absentNested, err := reader.ReadFile(ctx, root, "no-such-dir/file.txt")
	if err != nil || absentNested.EntryKind != fileview.PreviewMissing || absentNested.Content.Kind != fileview.ContentAbsent {
		t.Fatalf("父目录不存在时读文件应返回 Missing：%+v %v", absentNested, err)
	}
}

func TestRejectsTraversalAndWrongKinds(t *testing.T) {
	root := t.TempDir()
	writeDiskFile(t, filepath.Join(root, "a.txt"), []byte("ok"))
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	reader := NewReader()
	ctx := context.Background()

	for _, bad := range []string{"../escape", "dir/../../escape", "/abs", "C:/abs", `dir\a`} {
		if _, err := reader.ListDir(ctx, root, bad); err == nil {
			t.Errorf("ListDir 应拒绝非法路径 %q", bad)
		}
		if _, err := reader.ReadFile(ctx, root, bad); err == nil {
			t.Errorf("ReadFile 应拒绝非法路径 %q", bad)
		}
	}
	if _, err := reader.ReadFile(ctx, root, "dir"); err == nil || !strings.Contains(err.Error(), "是目录") {
		t.Fatalf("ReadFile 对目录应明确报错：%v", err)
	}
	if _, err := reader.ListDir(ctx, root, "a.txt"); err == nil || !strings.Contains(err.Error(), "不是目录") {
		t.Fatalf("ListDir 对文件应明确报错：%v", err)
	}
	if _, err := reader.ListDir(ctx, root, "missing-dir"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("ListDir 对不存在目录应明确报错：%v", err)
	}
}

func TestBlocksSymlinkAndJunctionEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "allowed")
	outside := filepath.Join(base, "outside")
	writeDiskFile(t, filepath.Join(root, "inside.txt"), []byte("safe"))
	writeDiskFile(t, filepath.Join(outside, "secret.txt"), []byte("TOP-SECRET"))

	reader := NewReader()
	ctx := context.Background()

	// 1. 尝试创建真实符号链接（Unix 必通；Windows 开启开发者模式时同样通过）。
	fileLink := filepath.Join(root, "file-escape")
	dirLink := filepath.Join(root, "dir-escape")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), fileLink); err == nil {
		preview, readErr := reader.ReadFile(ctx, root, "file-escape")
		if readErr != nil {
			t.Fatalf("读取符号链接本身应返回 symlink 元信息而非逃逸报错：%v", readErr)
		}
		if preview.EntryKind != fileview.PreviewSymlink || preview.Content.Kind != fileview.ContentAbsent || preview.Content.Text != "" {
			t.Fatalf("符号链接绝不能跟随泄露外部正文：%+v", preview)
		}
		if preview.LinkTarget == "" {
			t.Fatalf("符号链接应带 LinkTarget：%+v", preview)
		}
	}
	if err := os.Symlink(outside, dirLink); err == nil {
		if _, err := reader.ListDir(ctx, root, "dir-escape"); err == nil {
			t.Fatal("严禁通过目录符号链接列举根目录之外的内容")
		}
		if _, err := reader.ReadFile(ctx, root, "dir-escape/secret.txt"); err == nil {
			t.Fatal("严禁通过目录符号链接读取根目录之外的文件")
		}
	}

	// 2. Windows 上无特权也能创建 NTFS Junction，必须同样被完全拦截。
	if runtime.GOOS == "windows" {
		junction := filepath.Join(root, "junction-escape")
		cmd := exec.Command("cmd", "/c", "mklink", "/J", junction, outside)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("创建 NTFS Junction 失败：%v\n%s", err, out)
		}
		entries, err := reader.ListDir(ctx, root, "")
		if err != nil {
			t.Fatalf("含 Junction 的目录列举不应崩溃：%v", err)
		}
		found := false
		for _, e := range entries {
			if e.Name == "junction-escape" {
				found = true
				if e.Kind != fileview.EntrySymlink {
					t.Fatalf("NTFS Junction 应被归类为 symlink，实际 %q", e.Kind)
				}
			}
		}
		if !found {
			t.Fatal("目录列举应包含 junction-escape 条目")
		}
		if _, err := reader.ListDir(ctx, root, "junction-escape"); err == nil {
			t.Fatal("严禁通过 NTFS Junction 列举外部目录")
		}
		if _, err := reader.ReadFile(ctx, root, "junction-escape/secret.txt"); err == nil {
			t.Fatal("严禁通过 NTFS Junction 读取外部文件")
		}
	}
}
