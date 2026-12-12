package pack

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeServer 是最小的服务器替身：与真实 eucli-cfd 一样，version 子命令输出 {"version": ...}。
const fakeServer = `package main

import (
	"encoding/json"
	"os"
)

var version = "0.0.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"version": version})
		return
	}
	os.Exit(2)
}
`

// brokenVersionServer 忽略注入、始终报告固定版本，用来验证版本核对能拦下注入失效。
const brokenVersionServer = `package main

import (
	"encoding/json"
	"os"
)

func main() {
	_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"version": "9.9.9"})
}
`

func makeRepo(t *testing.T, version, serverSource string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("release.json", `{ "version": "`+version+`" }`)
	write("eucli-code-factory/go.mod", "module eucli-code-factory\n\ngo 1.26.0\n")
	write("eucli-code-factory/cmd/eucli-cfd/main.go", serverSource)
	return root
}

// fakeGitView 写出一个内容固定的子进程产物，测试不真的调用 cargo。
func fakeGitView(_ string, output string, _ io.Writer) error {
	return os.WriteFile(output, []byte("fake gitview"), 0o755)
}

// useFakeGitView 把 Git 视图子进程的构建换成替身，测试结束后恢复，保证各测试互不影响。
func useFakeGitView(t *testing.T) {
	t.Helper()
	original := build.gitView
	build.gitView = fakeGitView
	t.Cleanup(func() { build.gitView = original })
}

func TestPackageBuildsVerifiedBaseArchive(t *testing.T) {
	repo := makeRepo(t, "1.4.2", fakeServer)
	var log bytes.Buffer
	useFakeGitView(t)
	artifact, err := Package(Options{RepoRoot: repo, Log: &log})
	if err != nil {
		t.Fatalf("打包失败：%v\n%s", err, log.String())
	}

	wantDir := filepath.Join(repo, ".dev-workspace", "release")
	if artifact.ZipName != "eucli-code-factory-1.4.2-windows.zip" {
		t.Fatalf("包名 = %s", artifact.ZipName)
	}
	if !strings.EqualFold(filepath.Dir(artifact.ZipPath), wantDir) {
		t.Fatalf("默认落点 = %s，期望 %s", filepath.Dir(artifact.ZipPath), wantDir)
	}
	if artifact.Version != "1.4.2" || len(artifact.SHA256) != 64 {
		t.Fatalf("结果不完整：%+v", artifact)
	}

	reader, err := zip.OpenReader(artifact.ZipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	want := map[string]bool{executableName: false, gitViewName: false}
	for _, f := range reader.File {
		if _, ok := want[f.Name]; !ok {
			t.Fatalf("基础包里有未预期的文件 %s", f.Name)
		}
		want[f.Name] = true
	}
	if len(reader.File) != len(want) || !want[executableName] || !want[gitViewName] {
		names := make([]string, 0, len(reader.File))
		for _, f := range reader.File {
			names = append(names, f.Name)
		}
		t.Fatalf("基础包应含 %s 与 %s，实际：%v", executableName, gitViewName, names)
	}
}

func TestPackageHonorsOutputDir(t *testing.T) {
	repo := makeRepo(t, "0.1.0", fakeServer)
	out := filepath.Join(t.TempDir(), "custom")
	useFakeGitView(t)
	artifact, err := Package(Options{RepoRoot: repo, OutputDir: out, Log: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(filepath.Dir(artifact.ZipPath), out) {
		t.Fatalf("落点 = %s，期望 %s", filepath.Dir(artifact.ZipPath), out)
	}
}

func TestPackageRejectsIneffectiveVersionInjection(t *testing.T) {
	repo := makeRepo(t, "0.1.0", brokenVersionServer)
	useFakeGitView(t)
	_, err := Package(Options{RepoRoot: repo, Log: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "版本注入没有生效") {
		t.Fatalf("版本注入失效时应报错，实际：%v", err)
	}
	if _, statErr := os.Stat(filepath.Join(repo, ".dev-workspace", "release", "eucli-code-factory-0.1.0-windows.zip")); statErr == nil {
		t.Fatal("核对失败时不应留下压缩包")
	}
}

func TestPackageRejectsInvalidVersion(t *testing.T) {
	repo := makeRepo(t, "0.1", fakeServer)
	useFakeGitView(t)
	if _, err := Package(Options{RepoRoot: repo, Log: &bytes.Buffer{}}); err == nil {
		t.Fatal("release.json 版本不合法时应报错")
	}
}
