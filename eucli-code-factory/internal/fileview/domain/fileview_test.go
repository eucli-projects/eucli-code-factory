package domain

import (
	"strings"
	"testing"
)

func TestValidateScope(t *testing.T) {
	if err := ValidateScope(ScopeSpace, ""); err != nil {
		t.Fatalf("scope=space 无 target 应通过：%v", err)
	}
	if err := ValidateScope(ScopeSpace, "main"); err == nil {
		t.Fatal("scope=space 带 target 应报错")
	}
	if err := ValidateScope(ScopeTarget, "main"); err != nil {
		t.Fatalf("scope=target 带 target 应通过：%v", err)
	}
	if err := ValidateScope(ScopeTarget, ""); err == nil {
		t.Fatal("scope=target 缺少 target 应报错")
	}
	if err := ValidateScope(Scope("other"), ""); err == nil {
		t.Fatal("未知 scope 应报错")
	}
}

func TestCleanRelPath(t *testing.T) {
	if got, err := CleanRelPath("", true); err != nil || got != "" {
		t.Fatalf("allowEmpty=true 应接受空路径：%q %v", got, err)
	}
	if _, err := CleanRelPath("", false); err == nil {
		t.Fatal("allowEmpty=false 应拒绝空路径")
	}
	for _, good := range []string{"README.md", "src/main.go", "docs/中文/文件.md", "a b/c-d_e.f"} {
		for _, allowEmpty := range []bool{false, true} {
			got, err := CleanRelPath(good, allowEmpty)
			if err != nil || got != good {
				t.Fatalf("合法路径 %q (allowEmpty=%v) 应通过：%q %v", good, allowEmpty, got, err)
			}
		}
	}
	badCases := []string{
		"../secret", "a/../b", "a/./b", ".", "..",
		"/etc/passwd", "C:/Windows", "C:file", `a\b`, "a//b", "a/", "/",
		"a\x00b",
	}
	for _, bad := range badCases {
		for _, allowEmpty := range []bool{false, true} {
			if _, err := CleanRelPath(bad, allowEmpty); err == nil {
				t.Errorf("非法路径 %q (allowEmpty=%v) 应被拒绝", bad, allowEmpty)
			}
		}
	}
}

func TestDefaultIgnoredNeverHidesWorktrees(t *testing.T) {
	for _, mustHide := range []string{
		".git", "node_modules", "target", "dist", "build", "out",
		".next", ".nuxt", ".turbo", ".cache", ".parcel-cache", ".vite", ".svelte-kit",
		".venv", "venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
		".tox", ".gradle", "coverage", ".nyc_output", "vendor",
	} {
		if !IsDefaultIgnored(mustHide) {
			t.Errorf("%q 应属于默认忽略目录", mustHide)
		}
		if !IsIgnoredEntry(mustHide, EntryDir) {
			t.Errorf("目录 %q 应被标记为忽略", mustHide)
		}
	}

	// worktrees 与 .worktrees 绝不能被默认折叠。
	for _, neverHide := range []string{"worktrees", ".worktrees", "management", "shared", "runtime", "src", "docs"} {
		if IsDefaultIgnored(neverHide) {
			t.Errorf("%q 绝不能属于默认忽略目录", neverHide)
		}
		if IsIgnoredEntry(neverHide, EntryDir) {
			t.Errorf("目录 %q 绝不能被折叠", neverHide)
		}
	}

	// 关联工作树中的 .git 是文件，也应折叠；而名为 build / target 的普通文件不应误折叠。
	if !IsIgnoredEntry(".git", EntryFile) {
		t.Error("工作树 .git 指针文件应被折叠")
	}
	if IsIgnoredEntry("build", EntryFile) || IsIgnoredEntry("target", EntryFile) {
		t.Error("与构建目录同名的普通文件不应被误折叠")
	}
}

func TestFilterAndSortEntries(t *testing.T) {
	sz := int64(10)
	input := []Entry{
		{Name: "README.md", Path: "README.md", Kind: EntryFile, Size: &sz},
		{Name: "node_modules", Path: "node_modules", Kind: EntryDir},
		{Name: "worktrees", Path: "worktrees", Kind: EntryDir},
		{Name: ".git", Path: ".git", Kind: EntryFile, Size: &sz},
		{Name: "Alpha", Path: "Alpha", Kind: EntryDir},
		{Name: "beta.txt", Path: "beta.txt", Kind: EntryFile, Size: &sz},
		{Name: "alpha.txt", Path: "alpha.txt", Kind: EntryFile, Size: &sz},
	}

	folded, hidden := FilterAndSortEntries(input, false)
	if hidden != 2 {
		t.Fatalf("应折叠 2 项（node_modules 与 .git），实际 %d", hidden)
	}
	wantFolded := []string{"Alpha", "worktrees", "alpha.txt", "beta.txt", "README.md"}
	if len(folded) != len(wantFolded) {
		t.Fatalf("折叠后条数不对：%+v", folded)
	}
	for i, name := range wantFolded {
		if folded[i].Name != name || folded[i].Ignored {
			t.Fatalf("第 %d 项不对：%+v，应为 %s（ignored=false）", i, folded[i], name)
		}
	}

	shown, hiddenAll := FilterAndSortEntries(input, true)
	if hiddenAll != 0 || len(shown) != len(input) {
		t.Fatalf("includeIgnored=true 不应隐藏条目：hidden=%d len=%d", hiddenAll, len(shown))
	}
	wantShown := []string{"Alpha", "node_modules", "worktrees", ".git", "alpha.txt", "beta.txt", "README.md"}
	for i, name := range wantShown {
		if shown[i].Name != name {
			t.Fatalf("全量排序第 %d 项为 %s，应为 %s", i, shown[i].Name, name)
		}
		wantIgnored := name == "node_modules" || name == ".git"
		if shown[i].Ignored != wantIgnored {
			t.Fatalf("%s 的 ignored=%v，应为 %v", name, shown[i].Ignored, wantIgnored)
		}
	}
}

func TestClassifyContent(t *testing.T) {
	txt := ClassifyContent([]byte("hello\nworld\n"))
	if txt.Kind != ContentText || txt.Text != "hello\nworld\n" || txt.Size != 12 {
		t.Fatalf("文本分类不对：%+v", txt)
	}
	lossy := ClassifyContent([]byte{'o', 'k', 0xff, '\n'})
	if lossy.Kind != ContentText || !strings.Contains(lossy.Text, "\uFFFD") {
		t.Fatalf("非法 UTF-8 应安全替换为 U+FFFD：%+v", lossy)
	}
	bin := ClassifyContent([]byte{'a', 0, 'b'})
	if bin.Kind != ContentBinary || bin.Size != 3 || bin.Text != "" {
		t.Fatalf("二进制分类不对：%+v", bin)
	}
	large := make([]byte, MaxPreviewBytes+1)
	tooLarge := ClassifyContent(large)
	if tooLarge.Kind != ContentTooLarge || tooLarge.Size != MaxPreviewBytes+1 {
		t.Fatalf("超大文件分类不对：%+v", tooLarge)
	}
}
