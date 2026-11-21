package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	seed "eucli-code-factory/internal/seed/domain"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readTree 返回 root 下的全部文件（以 / 分隔的相对路径）与空目录（以 / 结尾）。
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if entries, _ := os.ReadDir(path); len(entries) == 0 {
				got[rel+"/"] = ""
			}
			return nil
		}
		data, err := os.ReadFile(path)
		got[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func testSeed(n, schema int) seed.Seed {
	return seed.Seed{Number: n, Label: seed.Label{
		Schema: schema, Mode: seed.ModeMigrate, Commit: strings.Repeat("c", 40),
		Time: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
	}}
}

func TestSeedsSaveListCopy(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	seeds := Seeds{}
	files := map[string]string{"db/main.sqlite": "rows", "db/wal/0001": "log", "config.json": "{}", "empty/": ""}
	writeTree(t, src, map[string]string{"db/main.sqlite": "rows", "db/wal/0001": "log", "config.json": "{}"})
	if err := os.Mkdir(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	if c, err := seeds.LoadSeeds(dir); err != nil || len(c.Seeds()) != 0 || c.NextNumber() != 1 {
		t.Fatalf("空种子目录应列出零份种子：%v", err)
	}
	s1, err := seeds.SaveSeed(dir, testSeed(1, 0), src)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.ValidateDigest(s1.Label.Digest); err != nil {
		t.Fatalf("保存种子应计算合法的数据指纹：%v", err)
	}
	s2In := testSeed(2, 3)
	s2In.Label.SeedVersion = "v2"
	s2In.Label.Mode = seed.ModeRebuild
	s2, err := seeds.SaveSeed(dir, s2In, src)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Label.Digest != s1.Label.Digest {
		t.Fatalf("相同数据应产出相同指纹：%s vs %s", s1.Label.Digest, s2.Label.Digest)
	}
	if _, err := seeds.SaveSeed(dir, testSeed(2, 4), src); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("同一序号的种子已存在时应当报错，实际：%v", err)
	}

	c, err := seeds.LoadSeeds(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := c.Seeds()
	if len(list) != 2 || list[0].Number != 1 || list[0].Label.Schema != 0 || list[0].Label.Mode != seed.ModeMigrate ||
		list[1].Label.Schema != 3 || list[1].Label.SeedVersion != "v2" || list[1].Label.Mode != seed.ModeRebuild ||
		list[1].Label.Digest != s2.Label.Digest ||
		list[1].Label.Commit != s2In.Label.Commit || !list[1].Label.Time.Equal(s2In.Label.Time) {
		t.Fatalf("读回的种子不对：%+v", list)
	}
	if got := readTree(t, filepath.Join(dir, "2", SeedDataDir)); !equalTrees(got, files) {
		t.Fatalf("种子数据不对：%v", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("保存后种子目录中不应留下临时目录：%v", entries)
	}

	dest := t.TempDir()
	if err := seeds.CopySeedData(dir, 2, dest); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, dest); !equalTrees(got, files) {
		t.Fatalf("复制到数据根的内容不对：%v", got)
	}
	if err := seeds.CopySeedData(dir, 1, dest); err == nil || !strings.Contains(err.Error(), "不为空") {
		t.Fatalf("目标目录不为空时应当报错，实际：%v", err)
	}
	if err := seeds.CopySeedData(dir, 9, t.TempDir()); err == nil {
		t.Fatal("种子不存在时应当报错")
	}

	// 外部篡改种子数据文件：CopySeedData 应校验指纹并报错，同时 LoadSeeds 仍可列出（以便执行 rebuild）。
	if err := os.WriteFile(filepath.Join(dir, "2", SeedDataDir, "config.json"), []byte(`{"tampered":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := seeds.CopySeedData(dir, 2, t.TempDir()); err == nil || !strings.Contains(err.Error(), "指纹不匹配") || !strings.Contains(err.Error(), "rebuild") {
		t.Fatalf("种子被外部篡改后复制应报错并提示重铸，实际：%v", err)
	}
	if _, err := seeds.LoadSeeds(dir); err != nil {
		t.Fatalf("已有种子数据被篡改时 LoadSeeds 仍应能读取目录以允许重铸：%v", err)
	}
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestSeedsSkipStagingAndRejectBroken(t *testing.T) {
	seeds := Seeds{}
	newDir := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		if _, err := seeds.SaveSeed(dir, testSeed(1, 2), t.TempDir()); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	dir := newDir(t)
	writeTree(t, dir, map[string]string{seedStagingPrefix + "123/data/x": "半成品"})
	if c, err := seeds.LoadSeeds(dir); err != nil || len(c.Seeds()) != 1 {
		t.Fatalf("列出种子时应跳过保存中的临时目录：%v", err)
	}

	broken := map[string]func(t *testing.T, dir string){
		"无法识别的目录": func(t *testing.T, dir string) { writeTree(t, dir, map[string]string{"latest/x": ""}) },
		"序号有前导零":  func(t *testing.T, dir string) { writeTree(t, dir, map[string]string{"02/x": ""}) },
		"多余的文件":   func(t *testing.T, dir string) { writeTree(t, dir, map[string]string{"3": ""}) },
		"缺少标签": func(t *testing.T, dir string) {
			mustRemove(t, filepath.Join(dir, "1", SeedFile))
		},
		"缺少数据目录": func(t *testing.T, dir string) {
			mustRemove(t, filepath.Join(dir, "1", SeedDataDir))
		},
		"标签有未知字段": func(t *testing.T, dir string) { appendFile(t, filepath.Join(dir, "1", SeedFile), "extra = 1\n") },
		"标签缺少 schema 版本": func(t *testing.T, dir string) {
			rewriteLabel(t, dir, func(s string) string { return dropLine(s, "schema-version") })
		},
		"标签缺少数据指纹": func(t *testing.T, dir string) {
			rewriteLabel(t, dir, func(s string) string { return dropLine(s, "data-digest") })
		},
		"标签缺少生成方式": func(t *testing.T, dir string) {
			rewriteLabel(t, dir, func(s string) string { return dropLine(s, "mode") })
		},
		"提交号不合法": func(t *testing.T, dir string) {
			rewriteLabel(t, dir, func(s string) string { return strings.ReplaceAll(s, strings.Repeat("c", 40), "abc") })
		},
	}
	for name, breakIt := range broken {
		t.Run(name, func(t *testing.T) {
			dir := newDir(t)
			breakIt(t, dir)
			if _, err := seeds.LoadSeeds(dir); err == nil || !strings.Contains(err.Error(), "种子") {
				t.Fatalf("种子损坏时应当报错，实际：%v", err)
			}
		})
	}
}

func TestSeedsClearStaging(t *testing.T) {
	seeds := Seeds{}
	dir := t.TempDir()
	if _, err := seeds.SaveSeed(dir, testSeed(1, 2), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	writeTree(t, dir, map[string]string{
		seedStagingPrefix + "123/data/x":    "半成品",
		seedStagingPrefix + "456/seed.toml": "",
	})
	if err := seeds.ClearStaging(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "1" {
		t.Fatalf("应只删除残留的临时目录，保留种子：%v", entries)
	}
	if err := seeds.ClearStaging(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("种子目录不存在时应当报错")
	}
}

func mustRemove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, path, s string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, s...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rewriteLabel(t *testing.T, dir string, edit func(string) string) {
	t.Helper()
	path := filepath.Join(dir, "1", SeedFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(edit(string(data))), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dropLine(s, prefix string) string {
	var kept []string
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), prefix) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}
