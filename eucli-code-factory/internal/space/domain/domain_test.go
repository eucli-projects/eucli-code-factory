package domain

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestNewIDAndParseID(t *testing.T) {
	id := NewID([IDBytes]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef})
	if id != "0123456789abcdef" {
		t.Fatalf("NewID = %q", id)
	}
	if _, err := ParseID(id.String()); err != nil {
		t.Fatalf("ParseID(%q) 失败：%v", id, err)
	}
	for _, bad := range []string{"", "0123456789ABCDEF", "0123456789abcde", "0123456789abcdefg", "zzzzzzzzzzzzzzzz"} {
		if _, err := ParseID(bad); err == nil {
			t.Errorf("ParseID(%q) 应当失败", bad)
		}
	}
}

func TestValidateReportsEveryInvalidField(t *testing.T) {
	c := Config{
		ID:         "bad",
		Repo:       "worktrees",
		MainBranch: "  ",
	}
	err := c.Validate()
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("应返回 *ConfigError，实际：%v", err)
	}
	got := map[string]bool{}
	for _, f := range ce.Fields {
		got[f.Field] = true
	}
	for _, want := range []string{"id", "repo", "main-branch"} {
		if !got[want] {
			t.Errorf("缺少配置项 %s 的错误，实际：%v", want, err)
		}
	}
}

func TestRepoNameRules(t *testing.T) {
	valid := []string{"my-app", "eucli_box", "Foo.Bar", "app2", "runtime", "shared"}
	invalid := []string{"", ".hidden", "-x", "a/b", `a\b`, "trailing.", "Worktrees", "management"}
	for _, n := range valid {
		if r := checkRepoName(n); r != "" {
			t.Errorf("%q 应合法，实际：%s", n, r)
		}
	}
	for _, n := range invalid {
		if r := checkRepoName(n); r == "" {
			t.Errorf("%q 应不合法", n)
		}
	}
}

func TestLayout(t *testing.T) {
	root := filepath.Join("E:", "dev-spaces", "my-app-dev-space")
	l := NewLayout(root, "my-app")

	if got, want := l.ConfigPath(), filepath.Join(root, ".eucli-dev-space", "eucli-dev-space.toml"); got != want {
		t.Errorf("ConfigPath = %s，应为 %s", got, want)
	}
	if got := l.Worktree(MainCell()); got != l.SourceRepo() {
		t.Errorf("main 的工作树应为源码仓库，实际：%s", got)
	}

	cell, err := TaskCell("012-sync-engine", "storage")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := l.Worktree(cell), filepath.Join(root, "worktrees", "012-sync-engine", "storage"); got != want {
		t.Errorf("分支工作树 = %s，应为 %s", got, want)
	}
}

func TestTaskCellRejectsUnsafeSegments(t *testing.T) {
	for _, pair := range [][2]string{{"..", "x"}, {"a", ""}, {"a/b", "c"}, {"a", `c\d`}, {"a", "c:"}} {
		if _, err := TaskCell(pair[0], pair[1]); err == nil {
			t.Errorf("TaskCell(%q, %q) 应当失败", pair[0], pair[1])
		}
	}
}

func TestZeroCellPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("零值 Cell 应当 panic")
		}
	}()
	NewLayout("root", "my-app").Worktree(Cell{})
}

func TestRepoNameFromSource(t *testing.T) {
	cases := map[string]string{
		`E:\projects\my-app`:                     "my-app",
		`E:\projects\my-app\`:                    "my-app",
		"/home/u/my-app":                         "my-app",
		"https://github.com/owner/my-app.git":    "my-app",
		"git@github.com:owner/my-app.git":        "my-app",
		"https://example.com/owner/Tool.Kit.git": "Tool.Kit",
	}
	for src, want := range cases {
		got, err := RepoNameFromSource(src)
		if err != nil || got != want {
			t.Errorf("RepoNameFromSource(%q) = %q，%v；应为 %q", src, got, err, want)
		}
	}
	for _, bad := range []string{"", "https://x.com/owner/worktrees.git", `E:\x\.git`} {
		if _, err := RepoNameFromSource(bad); err == nil {
			t.Errorf("RepoNameFromSource(%q) 应当失败", bad)
		}
	}
}
