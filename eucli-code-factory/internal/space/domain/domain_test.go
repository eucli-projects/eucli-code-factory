package domain

import (
	"errors"
	"path/filepath"
	"strings"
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

func TestNewConfigUsesDefaultPorts(t *testing.T) {
	c, err := NewConfig("0123456789abcdef", "my-app", "master")
	if err != nil {
		t.Fatalf("NewConfig 失败：%v", err)
	}
	if c.Ports != DefaultPorts() {
		t.Fatalf("Ports = %+v，应为默认值", c.Ports)
	}
}

func TestValidateReportsEveryInvalidField(t *testing.T) {
	c := Config{
		ID:         "bad",
		Repo:       "runtime",
		MainBranch: "  ",
		Ports:      PortConfig{Base: 80, Step: 0, Slots: 1},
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
	for _, want := range []string{"id", "repo", "main-branch", "ports.base", "ports.step", "ports.slots"} {
		if !got[want] {
			t.Errorf("缺少配置项 %s 的错误，实际：%v", want, err)
		}
	}
}

func TestValidatePortOverflow(t *testing.T) {
	c := Config{ID: "0123456789abcdef", Repo: "my-app", MainBranch: "main",
		Ports: PortConfig{Base: 65000, Step: 10, Slots: 100}}
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "ports：") {
		t.Fatalf("应报告端口超出范围，实际：%v", err)
	}
}

func TestRepoNameRules(t *testing.T) {
	valid := []string{"my-app", "eucli_box", "Foo.Bar", "app2"}
	invalid := []string{"", ".hidden", "-x", "a/b", `a\b`, "trailing.", "Worktrees", "shared", "management", "runtime"}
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
	if got, want := l.Worktree(IntegrationCell()), filepath.Join(root, "worktrees", "integration"); got != want {
		t.Errorf("integration 工作树 = %s，应为 %s", got, want)
	}

	cell, err := TaskCell("012-sync-engine", "storage")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := l.Worktree(cell), filepath.Join(root, "worktrees", "012-sync-engine", "storage"); got != want {
		t.Errorf("分支工作树 = %s，应为 %s", got, want)
	}
	rt := l.Runtime(cell)
	if want := filepath.Join(root, "runtime", "012-sync-engine", "storage", "quick-build"); rt.QuickBuild != want {
		t.Errorf("QuickBuild = %s，应为 %s", rt.QuickBuild, want)
	}
	if want := filepath.Join(root, "shared", "deps"); l.Shared().Deps != want {
		t.Errorf("Shared().Deps = %s，应为 %s", l.Shared().Deps, want)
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
	for _, bad := range []string{"", "https://x.com/owner/runtime.git", `E:\x\.git`} {
		if _, err := RepoNameFromSource(bad); err == nil {
			t.Errorf("RepoNameFromSource(%q) 应当失败", bad)
		}
	}
}
