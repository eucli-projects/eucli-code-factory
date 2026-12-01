package repoadapter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	adapter "eucli-code-factory/internal/adapter/domain"
)

const validManifest = `contract = 4

[[render]]
template = ".env.example"
target = ".env.local"

[[replace]]
file = "vite.config.ts"
match = 'port: \d+'
value = "port: {{port.web}}"
`

func TestParseManifest(t *testing.T) {
	m, err := Repo{}.ParseManifest([]byte(validManifest), "adapter.toml")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Renders) != 1 || len(m.Replaces) != 1 || m.Replaces[0].File != "vite.config.ts" {
		t.Fatalf("解析结果不对：%+v", m)
	}
}

func TestParseManifestErrors(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		// 旧契约带着一堆新格式没有的键，也应直接按版本报错，而不是报未知键。
		"旧契约":   {"contract = 3\n[app]\nname = \"x\"\nports = 1\n[commands]\ndeps = \"x\"\n", "请按契约 4 重写"},
		"未知键":   {"contract = 4\n[commands]\ndeps = \"x\"\n", "无法识别"},
		"内容不合法": {"contract = 4\n[[render]]\ntemplate = \"/abs\"\ntarget = \"x\"\n", "适配器清单不合法"},
		"格式错误":  {"contract = = 4", "格式错误"},
	}
	for label, c := range cases {
		if _, err := (Repo{}).ParseManifest([]byte(c.body), "adapter.toml"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：应报告 %q，实际：%v", label, c.want, err)
		}
	}
}

type fakeGit struct {
	files map[string]string
}

func (g fakeGit) ShowFile(_ context.Context, repo, commit, path string) ([]byte, bool, error) {
	content, ok := g.files[repo+"@"+commit+":"+path]
	if !ok {
		return nil, false, nil
	}
	return []byte(content), true, nil
}

func TestReadAtCommit(t *testing.T) {
	r := Repo{Git: fakeGit{files: map[string]string{"repo@c1:" + adapter.ManifestPath: "x"}}}
	data, ok, err := r.ReadAtCommit(context.Background(), "repo", "c1", adapter.ManifestPath)
	if err != nil || !ok || string(data) != "x" {
		t.Fatalf("应读到提交中的文件：%q %v %v", data, ok, err)
	}
	if _, ok, err := r.ReadAtCommit(context.Background(), "repo", "c1", "missing"); err != nil || ok {
		t.Fatalf("不存在的文件应返回 false：%v %v", ok, err)
	}
}

func TestReadInWorktreeAndWrite(t *testing.T) {
	wt := t.TempDir()
	r := Repo{}
	if _, ok, err := r.ReadInWorktree(wt, "a/b.txt"); err != nil || ok {
		t.Fatalf("不存在的文件应返回 false：%v %v", ok, err)
	}
	writes := []adapter.Write{{Path: "a/b.txt", Content: []byte("one")}, {Path: ".env.local", Content: []byte("PORT=1")}}
	if err := r.Write(wt, writes); err != nil {
		t.Fatal(err)
	}
	if err := r.Write(wt, []adapter.Write{{Path: "a/b.txt", Content: []byte("two")}}); err != nil {
		t.Fatal(err)
	}
	data, ok, err := r.ReadInWorktree(wt, "a/b.txt")
	if err != nil || !ok || string(data) != "two" {
		t.Fatalf("应覆盖写入并能读回：%q %v %v", data, ok, err)
	}
	if got, _ := os.ReadFile(filepath.Join(wt, ".env.local")); string(got) != "PORT=1" {
		t.Fatalf(".env.local = %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(wt, "a"))
	if len(entries) != 1 {
		t.Fatalf("不应留下临时文件：%v", entries)
	}
}
