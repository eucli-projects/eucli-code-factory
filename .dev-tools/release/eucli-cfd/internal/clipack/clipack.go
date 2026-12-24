// Package clipack 把命令行客户端 eucli-cf 编成独立产物，供 eucli-cli 发布通道使用。
//
// 与服务器那份包分开：服务器与客户端走 FastWindow 商店，命令行走 CLIs 通道，
// 两者版本号同源（release.json），但产物各自独立，互不牵连。
package clipack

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
	cliID          = "eucli-cf"
	executableName = "eucli-cf.exe"
	moduleDir      = "eucli-code-factory"
	clientPackage  = "./cmd/eucli-cf"
	sumsName       = "SHA256SUMS.txt"
	defaultOutDir  = ".dev-workspace/release"
)

// Options 是一次 CLI 打包的输入。
type Options struct {
	// RepoRoot 是体系仓库根；为空时从当前目录向上查找 release.json。
	RepoRoot string
	// OutputDir 是产物落点；为空时为 <体系仓库根>/.dev-workspace/release。
	OutputDir string
	// Log 接收构建过程日志。
	Log io.Writer
}

// Artifact 是打包结果。字段名即发布流程按点号路径读取的键。
type Artifact struct {
	Version string   `json:"version"`
	ExePath string   `json:"exePath"`
	ExeSHA  string   `json:"exeSha256"`
	ZipPath string   `json:"zipPath"`
	ZipName string   `json:"zipName"`
	SHA256  string   `json:"sha256"`
	Assets  []string `json:"assets"`
}

// hostTuple 是产物名里用的目标三元组；本工具的产物只面向本机 Windows。
const hostTuple = "x86_64-pc-windows-msvc"

// Package 执行一次完整打包：读版本 → 正式构建 → 核对版本 → 写 exe 与 zip → 写校验和清单。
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

	workDir, err := os.MkdirTemp("", "eucli-cf-cli-pack-")
	if err != nil {
		return Artifact{}, fmt.Errorf("创建临时构建目录失败：%w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	built := filepath.Join(workDir, executableName)
	if err := build(repo, version, built, options.Log); err != nil {
		return Artifact{}, err
	}
	if err := checkBuiltVersion(built, version); err != nil {
		return Artifact{}, err
	}

	exePath := filepath.Join(outDir, executableName)
	exeData, err := os.ReadFile(built)
	if err != nil {
		return Artifact{}, fmt.Errorf("读取 %s 失败：%w", executableName, err)
	}
	if err := os.WriteFile(exePath, exeData, 0o755); err != nil {
		return Artifact{}, fmt.Errorf("写出 %s 失败：%w", exePath, err)
	}
	exeSHA := sha256Hex(exeData)

	zipName := fmt.Sprintf("%s-v%s-windows-%s.zip", cliID, version, hostTuple)
	zipPath := filepath.Join(outDir, zipName)
	if err := writeZip(zipPath, executableName, exeData); err != nil {
		return Artifact{}, err
	}
	zipDigest, err := fileSHA256(zipPath)
	if err != nil {
		return Artifact{}, err
	}

	// 校验和清单：与 eucli-cli 通道里其他工具保持一致，方便下游核对。
	sums := fmt.Sprintf("%s  %s\n%s  %s\n", exeSHA, executableName, zipDigest, zipName)
	sumsPath := filepath.Join(outDir, sumsName)
	if err := os.WriteFile(sumsPath, []byte(sums), 0o644); err != nil {
		return Artifact{}, fmt.Errorf("写出 %s 失败：%w", sumsPath, err)
	}

	_, _ = fmt.Fprintf(options.Log, "CLI 包 %s（%s）\n", zipPath, version)
	return Artifact{
		Version: version,
		ExePath: exePath,
		ExeSHA:  exeSHA,
		ZipPath: zipPath,
		ZipName: zipName,
		SHA256:  zipDigest,
		Assets:  []string{executableName, zipName, sumsName},
	}, nil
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

// build 以正式构建方式编出命令行，并把版本注入版本变量所在的包。
func build(repo, version, output string, log io.Writer) error {
	ldflags := "-s -w -X eucli-code-factory/internal/cli.Version=" + version
	command := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", output, clientPackage)
	command.Dir = filepath.Join(repo, moduleDir)
	command.Stdout = log
	command.Stderr = log
	_, _ = fmt.Fprintf(log, "构建 %s（版本 %s）\n", clientPackage, version)
	if err := command.Run(); err != nil {
		return fmt.Errorf("构建命令行失败：%w", err)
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
		return fmt.Errorf("构建产物版本 %q 与 release.json 的 %q 不一致：版本注入没有生效", reported.Version, want)
	}
	return nil
}

func writeZip(target, name string, data []byte) error {
	file, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("创建压缩包失败：%w", err)
	}
	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	entry, err := writer.CreateHeader(header)
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("写入压缩包失败：%w", err)
	}
	_, writeErr := entry.Write(data)
	closeErr := errors.Join(writer.Close(), file.Close())
	if writeErr != nil {
		return fmt.Errorf("写入压缩包失败：%w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("写入压缩包失败：%w", closeErr)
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

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
