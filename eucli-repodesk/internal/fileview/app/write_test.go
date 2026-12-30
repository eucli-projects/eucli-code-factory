package app

import (
	"context"
	"strings"
	"testing"

	fileview "eucli-repodesk/internal/fileview/domain"
)

type fakeWriter struct {
	lastRoot         string
	lastPath         string
	lastData         []byte
	lastExpectedHash string
	lastForce        bool
	outcome          fileview.SaveOutcome
	err              error
}

func (f *fakeWriter) WriteFile(_ context.Context, rootDir, relPath string, data []byte, expectedHash string, force bool) (fileview.SaveOutcome, error) {
	f.lastRoot, f.lastPath, f.lastData, f.lastExpectedHash, f.lastForce = rootDir, relPath, data, expectedHash, force
	return f.outcome, f.err
}

func TestWriteFileRoutesDiskTargetsAndRejectsGitSnapshots(t *testing.T) {
	sz := int64(5)
	newHash := fileview.HashBytes([]byte("hello"))
	oldHash := fileview.HashBytes([]byte("world"))
	writer := &fakeWriter{
		outcome: fileview.SaveOutcome{
			Status: fileview.SaveStatusSaved,
			File: &fileview.FilePreview{
				EntryKind:   fileview.PreviewFile,
				Size:        &sz,
				ContentHash: newHash,
				Content:     fileview.Content{Kind: fileview.ContentText, Text: "hello", Size: 5},
			},
		},
	}
	resolver := &fakeResolver{loc: sampleLocation()}
	svc := New(Deps{
		Resolver:   resolver,
		Disk:       &fakeDisk{},
		DiskWriter: writer,
		Git:        &fakeGit{},
	})

	// 1. 已检出工作树正常保存并回填作用域与子仓库元信息。
	out, err := svc.WriteFile(context.Background(), "sp1", fileview.SaveRequest{
		Repo:         "app",
		Scope:        fileview.ScopeTarget,
		Target:       "feat/live",
		Path:         "notes/a.md",
		Content:      "hello",
		ExpectedHash: oldHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != fileview.SaveStatusSaved || out.File == nil {
		t.Fatalf("期望保存成功，实际 %+v", out)
	}
	if resolver.lastRepo != "app" || writer.lastRoot != "/dev-space/worktrees/feat-live" || writer.lastPath != "notes/a.md" || string(writer.lastData) != "hello" {
		t.Fatalf("写入路由参数不对：repo=%q root=%q path=%q data=%q", resolver.lastRepo, writer.lastRoot, writer.lastPath, string(writer.lastData))
	}
	if out.File.Scope != fileview.ScopeTarget || out.File.Repo != "app" || out.File.Target != "feat/live" || out.File.Source != fileview.SourceDisk || out.File.Path != "notes/a.md" {
		t.Fatalf("返回预览元信息不对：%+v", out.File)
	}

	// 2. 未检出分支（Git 快照）禁止写入。
	if _, err := svc.WriteFile(context.Background(), "sp1", fileview.SaveRequest{
		Scope:        fileview.ScopeTarget,
		Target:       "release/v1",
		Path:         "go.mod",
		Content:      "edited",
		ExpectedHash: oldHash,
	}); err == nil || !strings.Contains(err.Error(), "Git 快照") {
		t.Fatalf("未检出分支应拒绝写入，实际 %v", err)
	}

	// 3. .git 内部路径禁止写入。
	if _, err := svc.WriteFile(context.Background(), "sp1", fileview.SaveRequest{
		Scope:        fileview.ScopeSpace,
		Path:         ".git/HEAD",
		Content:      "ref: refs/heads/evil",
		ExpectedHash: oldHash,
	}); err == nil || !strings.Contains(err.Error(), ".git") {
		t.Fatalf(".git 内部路径应拒绝写入，实际 %v", err)
	}
}
