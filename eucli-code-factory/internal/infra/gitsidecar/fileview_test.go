package gitsidecar

import (
	"context"
	"path/filepath"
	"testing"

	fileview "eucli-code-factory/internal/fileview/domain"
)

func TestTreeReaderAgainstRealRepo(t *testing.T) {
	reader := realReader(t)
	treeReader := TreeReader(reader)
	ctx := context.Background()

	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "README.md"), "# Demo\n")
	write(t, filepath.Join(repo, "src", "app.go"), "package main\n")
	write(t, filepath.Join(repo, "assets", "pic.bin"), "x\x00y")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	commit := git(t, repo, "rev-parse", "HEAD")

	entries, err := treeReader.ListTree(ctx, repo, commit, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].Name != "assets" || entries[1].Name != "src" || entries[2].Name != "README.md" {
		t.Fatalf("根目录条目不对：%+v", entries)
	}

	txt, err := treeReader.ReadBlob(ctx, repo, commit, "src/app.go")
	if err != nil || txt.EntryKind != fileview.PreviewFile || txt.Content.Kind != fileview.ContentText || txt.Content.Text != "package main\n" {
		t.Fatalf("文本快照不对：%+v %v", txt, err)
	}

	bin, err := treeReader.ReadBlob(ctx, repo, commit, "assets/pic.bin")
	if err != nil || bin.EntryKind != fileview.PreviewFile || bin.Content.Kind != fileview.ContentBinary || bin.Content.Size != 3 {
		t.Fatalf("二进制快照不对：%+v %v", bin, err)
	}

	missing, err := treeReader.ReadBlob(ctx, repo, commit, "nope.txt")
	if err != nil || missing.EntryKind != fileview.PreviewMissing || missing.Content.Kind != fileview.ContentAbsent {
		t.Fatalf("缺失路径应返回 Missing：%+v %v", missing, err)
	}
}
