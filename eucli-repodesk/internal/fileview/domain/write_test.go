package domain

import (
	"strings"
	"testing"
)

func TestValidateWritablePathBlocksGitInternalsAndTraversal(t *testing.T) {
	for _, okPath := range []string{"README.md", "src/app.ts", ".gitignore", ".github/workflows/ci.yml", "docs/.gitkeep"} {
		got, err := ValidateWritablePath(okPath)
		if err != nil || got != okPath {
			t.Errorf("合法路径 %q 应通过，实际 got=%q err=%v", okPath, got, err)
		}
	}
	for _, bad := range []string{"", "../escape.txt", ".git", ".git/HEAD", ".git/config", "sub/.git/index", `a\b.txt`, "/abs.txt"} {
		if _, err := ValidateWritablePath(bad); err == nil {
			t.Errorf("非法或 .git 内部路径 %q 应被拒绝", bad)
		}
	}
}

func TestValidateSaveContentAndPrecondition(t *testing.T) {
	if data, err := ValidateSaveContent("hello\r\n世界\n"); err != nil || string(data) != "hello\r\n世界\n" {
		t.Fatalf("合法文本应通过：%q %v", string(data), err)
	}
	if _, err := ValidateSaveContent("a\x00b"); err == nil {
		t.Fatal("含 NUL 字节的内容应被拒绝")
	}
	if _, err := ValidateSaveContent(strings.Repeat("x", int(MaxPreviewBytes)+1)); err == nil {
		t.Fatal("超过 2 MiB 上限的内容应被拒绝")
	}

	validHash := HashBytes([]byte("hello"))
	if err := ValidateSavePrecondition(validHash, false); err != nil {
		t.Fatalf("合法 SHA-256 指纹应通过：%v", err)
	}
	if err := ValidateSavePrecondition("", true); err != nil {
		t.Fatalf("force=true 允许不带 expectedHash：%v", err)
	}
	for _, bad := range []string{"", "abc", strings.ToUpper(validHash), strings.Repeat("z", 64)} {
		if err := ValidateSavePrecondition(bad, false); err == nil {
			t.Errorf("非法 expectedHash %q 应被拒绝", bad)
		}
	}
}
