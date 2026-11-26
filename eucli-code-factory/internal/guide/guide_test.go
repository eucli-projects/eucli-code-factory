package guide

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListAndGet(t *testing.T) {
	list := List()
	if len(list) != 4 {
		t.Fatalf("期望 4 篇指南，实际 %d", len(list))
	}
	for _, m := range list {
		g, err := Get(strings.ToUpper(m.Name))
		if err != nil {
			t.Fatalf("Get(%q) 失败：%v", m.Name, err)
		}
		if g.Name != m.Name || strings.TrimSpace(g.Content) == "" {
			t.Fatalf("指南 %q 内容为空或名称不匹配", m.Name)
		}
	}
	if _, err := Get("unknown"); err == nil || !strings.Contains(err.Error(), "mindset") {
		t.Fatalf("期望未知指南报错并列出可用名称，实际：%v", err)
	}
}

func TestEmbeddedMatchesRepoGuides(t *testing.T) {
	repoDir := filepath.Join("..", "..", "..", "guides")
	if _, err := os.Stat(repoDir); err != nil {
		t.Skipf("未找到体系仓库 guides 目录，跳过一致性校验：%v", err)
	}
	pairs := []struct {
		name string
		src  string
	}{
		{name: "mindset", src: "体系心智与原理解析.md"},
		{name: "usage", src: "AI使用指南.md"},
		{name: "adapter", src: "仓库接入与适配器维护指南.md"},
		{name: "perf", src: "多分支效率与构建提速指南.md"},
	}
	for _, p := range pairs {
		wantRaw, err := os.ReadFile(filepath.Join(repoDir, p.src))
		if err != nil {
			t.Fatalf("读取源文件 %s 失败：%v", p.src, err)
		}
		want := string(bytes.ReplaceAll(wantRaw, []byte("\r\n"), []byte("\n")))
		got, err := Get(p.name)
		if err != nil {
			t.Fatalf("Get(%q) 失败：%v", p.name, err)
		}
		if got.Content != want {
			t.Fatalf("内嵌指南 %q 与 guides\\%s 不一致，请运行 go generate ./internal/guide", p.name, p.src)
		}
	}
}
