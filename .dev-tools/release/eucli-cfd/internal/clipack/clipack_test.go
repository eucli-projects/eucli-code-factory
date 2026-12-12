package clipack

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// brokenVersionClient 忽略注入、始终报告固定版本，用来验证版本核对能拦下注入失效。
const brokenVersionClient = `package main

import (
	"encoding/json"
	"os"
)

func main() {
	_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"version": "9.9.9"})
}
`

// makeRepo 建立最小的体系仓库：只有 release.json 与一个能回答 version 的命令行。
func makeRepo(t *testing.T, version, source string) string {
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
	write("eucli-code-factory/cmd/eucli-cf/main.go", source)
	write("eucli-code-factory/internal/cli/cli.go", cliSource)
	return root
}

func TestPackageRequiresLog(t *testing.T) {
	if _, err := Package(Options{}); err == nil {
		t.Fatal("缺少日志输出时应报错")
	}
}

func TestPackageRejectsInvalidVersion(t *testing.T) {
	repo := makeRepo(t, "0.1", brokenVersionClient)
	if _, err := Package(Options{RepoRoot: repo, Log: &bytes.Buffer{}}); err == nil {
		t.Fatal("release.json 版本不合法时应报错")
	}
}

func TestPackageRejectsIneffectiveInjection(t *testing.T) {
	repo := makeRepo(t, "0.1.0", brokenVersionClient)
	out := filepath.Join(t.TempDir(), "out")
	_, err := Package(Options{RepoRoot: repo, OutputDir: out, Log: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "版本注入没有生效") {
		t.Fatalf("版本注入失效时应报错，实际：%v", err)
	}
	// 核对失败时不该留下压缩包。
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("核对失败时不应留下产物，实际：%v", entries)
	}
}

// TestPackageProducesThreeAssets 用一份能回答版本的最小命令行验证完整产出。
func TestPackageProducesThreeAssets(t *testing.T) {
	if testing.Short() {
		t.Skip("需要真实编译")
	}
	repo := makeRepo(t, "1.2.3", clientEntry)
	var log bytes.Buffer
	artifact, err := Package(Options{RepoRoot: repo, Log: &log})
	if err != nil {
		t.Fatalf("打包失败：%v\n%s", err, log.String())
	}
	if artifact.Version != "1.2.3" || artifact.ZipName != "eucli-cf-v1.2.3-windows-x86_64-pc-windows-msvc.zip" {
		t.Fatalf("结果不对：%+v", artifact)
	}
	if len(artifact.SHA256) != 64 || len(artifact.ExeSHA) != 64 {
		t.Fatalf("摘要不完整：%+v", artifact)
	}
	if len(artifact.Assets) != 3 {
		t.Fatalf("应有三个资产：%v", artifact.Assets)
	}

	// 压缩包里就是那一份 exe。
	reader, err := zip.OpenReader(artifact.ZipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	if len(reader.File) != 1 || reader.File[0].Name != executableName {
		t.Fatalf("压缩包应只含 %s", executableName)
	}

	// 校验和清单与文件实际内容一致。
	sumsPath := filepath.Join(filepath.Dir(artifact.ZipPath), sumsName)
	sums, err := os.ReadFile(sumsPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(artifact.ZipPath)
	for _, line := range strings.Split(strings.TrimSpace(string(sums)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("校验和行格式不对：%q", line)
		}
		got, err := fileSHA256(filepath.Join(dir, fields[1]))
		if err != nil {
			t.Fatal(err)
		}
		if got != fields[0] {
			t.Errorf("%s 的校验和与清单不符", fields[1])
		}
	}

	// exe 自己报的版本与注入的一致。
	if out := runVersion(t, artifact.ExePath); out != "1.2.3" {
		t.Fatalf("exe 报告的版本 = %q", out)
	}
}

// clientEntry 是最小的命令行入口：版本变量放在 internal/cli，与真实注入路径一致。
const clientEntry = `package main

import "eucli-code-factory/internal/cli"

func main() { cli.Main() }
`

// cliSource 是替身的 cli 包：读注入的版本并回答 version。
const cliSource = `package cli

import (
	"encoding/json"
	"os"
)

var Version = ""

func Main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"version": Version})
		return
	}
	os.Exit(2)
}
`

// runVersion 运行产物并取出它报告的版本。
func runVersion(t *testing.T, exe string) string {
	t.Helper()
	out, err := exec.Command(exe, "version").Output()
	if err != nil {
		t.Fatalf("运行 %s version 失败：%v", exe, err)
	}
	var reported struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(out, &reported); err != nil {
		t.Fatalf("解析 version 输出失败：%v\n%s", err, out)
	}
	return reported.Version
}
