package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRelease(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadAcceptsFormalVersion(t *testing.T) {
	dir := t.TempDir()
	writeRelease(t, dir, `{ "version": " 0.10.2 " }`)
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.10.2" {
		t.Fatalf("版本 = %q，期望 0.10.2", got)
	}
}

func TestReadRejectsInvalidContent(t *testing.T) {
	cases := map[string]string{
		"前导零":    `{ "version": "01.2.3" }`,
		"两段":     `{ "version": "1.2" }`,
		"带前缀":    `{ "version": "v1.2.3" }`,
		"预发布后缀":  `{ "version": "1.2.3-dev" }`,
		"缺字段":    `{}`,
		"多余字段":   `{ "version": "1.2.3", "channel": "beta" }`,
		"不是JSON": `version=1.2.3`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeRelease(t, dir, content)
			if _, err := Read(dir); err == nil {
				t.Fatalf("内容 %s 应被拒绝", content)
			}
		})
	}
}

func TestReadMissingFile(t *testing.T) {
	if _, err := Read(t.TempDir()); err == nil || !strings.Contains(err.Error(), FileName) {
		t.Fatalf("缺少 %s 时应报错并点名文件，实际：%v", FileName, err)
	}
}

func TestNext(t *testing.T) {
	cases := []struct {
		current string
		bump    Bump
		want    string
	}{
		{"0.1.0", BumpPatch, "0.1.1"},
		{"0.1.9", BumpPatch, "0.1.10"},
		{"0.1.9", BumpMinor, "0.2.0"},
		{"1.9.9", BumpMajor, "2.0.0"},
	}
	for _, c := range cases {
		got, err := Next(c.current, c.bump)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("Next(%s, %s) = %s，期望 %s", c.current, c.bump, got, c.want)
		}
	}
	if _, err := Next("1.2", BumpPatch); err == nil {
		t.Fatal("非法当前版本应报错")
	}
}

func TestParseBump(t *testing.T) {
	for _, value := range []string{"patch", "minor", "major"} {
		if _, err := ParseBump(value); err != nil {
			t.Fatalf("%s 应被接受：%v", value, err)
		}
	}
	if _, err := ParseBump("build"); err == nil {
		t.Fatal("不认识的递增级别应报错")
	}
}

func TestWriteThenRead(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.2.0" {
		t.Fatalf("写回后读出 %q，期望 0.2.0", got)
	}
	if err := Write(dir, "0.2"); err == nil {
		t.Fatal("非法版本不应写回")
	}
}

func TestResolveRootWalksUp(t *testing.T) {
	root := t.TempDir()
	writeRelease(t, root, `{ "version": "0.1.0" }`)
	nested := filepath.Join(root, ".fast-window-dev-protocol")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(nested)
	got, err := ResolveRoot("")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(root)
	gotReal, _ := filepath.EvalSymlinks(got)
	if !strings.EqualFold(gotReal, want) {
		t.Fatalf("ResolveRoot = %s，期望 %s", got, root)
	}
}

func TestResolveRootGivenWithoutReleaseFile(t *testing.T) {
	if _, err := ResolveRoot(t.TempDir()); err == nil {
		t.Fatal("给定目录下没有 release.json 时应报错")
	}
}
