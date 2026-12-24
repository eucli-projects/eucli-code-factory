// Package pack 把服务器 eucli-cfd 与它的 Git 视图子进程编成正式构建，核对版本后打成基础压缩包。
//
// 基础包只含程序本体；清单与图标由 fast-window 应用工具在商店化时写入。
package pack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"eucli-cfd-release/internal/release"
)

const (
	appID           = "eucli-code-factory"
	executableName  = "eucli-cfd.exe"
	moduleDir       = "eucli-code-factory"
	serverPackage   = "./cmd/eucli-cfd"
	gitViewCrateDir = "eucli-cfd-gitview"
	gitViewName     = "eucli-cfd-gitview.exe"
	defaultOutDir   = ".dev-workspace/release"
)

// Options 是一次打包的输入。
type Options struct {
	// RepoRoot 是体系仓库根；为空时从当前目录向上查找 release.json。
	RepoRoot string
	// OutputDir 是基础压缩包落点；为空时为 <体系仓库根>/.dev-workspace/release。
	OutputDir string
	// Log 接收构建过程日志。
	Log io.Writer
}

// Artifact 是打包结果，字段名即发布流程按点号路径读取的键。
type Artifact struct {
	ZipPath string `json:"zipPath"`
	ZipName string `json:"zipName"`
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
}

// Package 执行一次完整打包：读版本 → 正式构建 → 核对版本 → 写基础压缩包。
func Package(options Options) (Artifact, error) {
	if options.Log == nil {
		return Artifact{}, errors.New("缺少日志输出")
	}
	repo, err := release.ResolveRoot(options.RepoRoot)
	if err != nil {
		return Artifact{}, err
	}
	version, err := release.Read(repo)
	if err != nil {
		return Artifact{}, err
	}
	outDir, err := resolveOutDir(repo, options.OutputDir)
	if err != nil {
		return Artifact{}, err
	}

	workDir, err := os.MkdirTemp("", "eucli-cfd-pack-")
	if err != nil {
		return Artifact{}, fmt.Errorf("创建临时构建目录失败：%w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	executable := filepath.Join(workDir, executableName)
	if err := build.goServer(repo, version, executable, options.Log); err != nil {
		return Artifact{}, err
	}
	if err := checkBuiltVersion(executable, version); err != nil {
		return Artifact{}, err
	}
	gitView := filepath.Join(workDir, gitViewName)
	if err := build.gitView(repo, gitView, options.Log); err != nil {
		return Artifact{}, err
	}

	zipName := fmt.Sprintf("%s-%s-windows.zip", appID, version)
	zipPath := filepath.Join(outDir, zipName)
	if err := writeZip(zipPath, []zipEntry{
		{source: executable, name: executableName},
		{source: gitView, name: gitViewName},
	}); err != nil {
		return Artifact{}, err
	}
	digest, err := fileSHA256(zipPath)
	if err != nil {
		return Artifact{}, err
	}
	_, _ = fmt.Fprintf(options.Log, "基础包 %s（%s）\n", zipPath, version)
	return Artifact{ZipPath: zipPath, ZipName: zipName, SHA256: digest, Version: version}, nil
}

func resolveOutDir(repo, given string) (string, error) {
	dir := given
	if dir == "" {
		dir = filepath.Join(repo, filepath.FromSlash(defaultOutDir))
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("确定输出目录失败：%w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建输出目录失败：%w", err)
	}
	return dir, nil
}

// builds 汇集两个程序的构建方式；测试里换成替身，避免真的调用 go 与 cargo。
type builds struct {
	goServer func(repo, version, output string, log io.Writer) error
	gitView  func(repo, output string, log io.Writer) error
}

// build 是打包实际使用的构建方式。
var build = builds{goServer: buildServer, gitView: buildGitView}

// buildServer 以正式构建方式编出服务器，并把版本注入 main.version。
func buildServer(repo, version, output string, log io.Writer) error {
	ldflags := "-s -w -X main.version=" + version
	command := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", output, serverPackage)
	command.Dir = filepath.Join(repo, moduleDir)
	command.Stdout = log
	command.Stderr = log
	_, _ = fmt.Fprintf(log, "构建 %s（版本 %s）\n", serverPackage, version)
	if err := command.Run(); err != nil {
		return fmt.Errorf("构建服务器失败：%w", err)
	}
	return nil
}

// checkBuiltVersion 运行刚编出的程序，确认注入的版本确实生效。
func checkBuiltVersion(executable, want string) error {
	var stdout, stderr bytes.Buffer
	command := exec.Command(executable, "version")
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("运行 %s version 失败：%w；%s", executableName, err, strings.TrimSpace(stderr.String()))
	}
	var reported struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &reported); err != nil {
		return fmt.Errorf("解析 %s version 输出失败：%w", executableName, err)
	}
	if reported.Version != want {
		return fmt.Errorf("构建产物版本 %q 与 %s 的 %q 不一致：版本注入没有生效", reported.Version, release.FileName, want)
	}
	return nil
}

// buildGitView 编译只读 Git 视图子进程：它与服务器放在同一目录，服务器启动时按同目录定位。
// 构建目录设在临时目录里，不在源码树留下产物。
func buildGitView(repo, output string, log io.Writer) error {
	target := filepath.Join(filepath.Dir(output), "cargo-target")
	command := exec.Command("cargo", "build", "--release", "--locked", "--target-dir", target)
	command.Dir = filepath.Join(repo, gitViewCrateDir)
	command.Stdout = log
	command.Stderr = log
	_, _ = fmt.Fprintf(log, "构建 %s（release）\n", gitViewCrateDir)
	if err := command.Run(); err != nil {
		return fmt.Errorf("构建 %s 失败：%w", gitViewCrateDir, err)
	}
	data, err := os.ReadFile(filepath.Join(target, "release", gitViewName))
	if err != nil {
		return fmt.Errorf("读取 %s 产物失败：%w", gitViewName, err)
	}
	if err := os.WriteFile(output, data, 0o755); err != nil {
		return fmt.Errorf("写出 %s 失败：%w", gitViewName, err)
	}
	return nil
}

// zipEntry 是压缩包里的一个文件：source 是构建产物，name 是包内文件名。
type zipEntry struct {
	source string
	name   string
}

func writeZip(target string, entries []zipEntry) error {
	file, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("创建压缩包失败：%w", err)
	}
	writer := zip.NewWriter(file)
	var addErr error
	for _, entry := range entries {
		if addErr = addFile(writer, entry.source, entry.name); addErr != nil {
			break
		}
	}
	closeErr := errors.Join(writer.Close(), file.Close())
	if addErr != nil {
		return addErr
	}
	if closeErr != nil {
		return fmt.Errorf("写入压缩包失败：%w", closeErr)
	}
	return nil
}

func addFile(writer *zip.Writer, source, name string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", name, err)
	}
	defer func() { _ = input.Close() }()
	info, err := input.Stat()
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", name, err)
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return fmt.Errorf("写入 %s 失败：%w", name, err)
	}
	header.Name = name
	header.Method = zip.Deflate
	output, err := writer.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("写入 %s 失败：%w", name, err)
	}
	if _, err := io.Copy(output, input); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", name, err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("计算摘要失败：%w", err)
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("计算摘要失败：%w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
