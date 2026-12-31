package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"eucli-repodesk-devtools/common/toolutil"
)

type cacheAuditReport struct {
	Name     string             `json:"name"`
	Passed   bool               `json:"passed"`
	Checked  []string           `json:"checked"`
	Findings []toolutil.Finding `json:"findings,omitempty"`
}

var (
	goVersionRangeRe = regexp.MustCompile(`go-version:\s*['"]?\^1\.\d+`)
	goVersionFileRe  = regexp.MustCompile(`(?m)^\s*go-version-file:`)
	buildOverrideRe  = regexp.MustCompile(`(?ms)\[profile\.release\.build-override\].*?opt-level\s*=\s*[1-3sz"]`)
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	fs := flag.NewFlagSet("verify-build-cache", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "目标仓库根目录")
	asJSON := fs.Bool("json", false, "以结构化 JSON 输出检查结果")
	fs.Usage = func() {}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintf(stdout, "用法: verify-build-cache [--root <DIR>] [--json] [--help]\n\n核查云端 CI 与发版工作流的 Go/Cargo 缓存互通、预装工具链命中与 Tauri 编译期压缩优化。\n")
			fs.SetOutput(stdout)
			fs.PrintDefaults()
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "[verify-build-cache] 不支持额外位置参数: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	absRoot, err := toolutil.ResolveExistingDir(*root)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-build-cache] %v\n", err)
		return 2
	}

	checked, findings := auditBuildCache(absRoot)
	toolutil.SortFindings(findings)
	if *asJSON {
		return writeJSONReport(checked, findings, stdout, stderr)
	}
	return writeHumanReport(checked, findings, stdout, stderr)
}

func writeJSONReport(checked []string, findings []toolutil.Finding, stdout, stderr io.Writer) int {
	rep := cacheAuditReport{
		Name:     "verify-build-cache",
		Passed:   len(findings) == 0,
		Checked:  checked,
		Findings: findings,
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rep); err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-build-cache] 编码 JSON 失败: %v\n", err)
		return 1
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

func writeHumanReport(checked []string, findings []toolutil.Finding, stdout, stderr io.Writer) int {
	if len(findings) > 0 {
		for _, f := range findings {
			_, _ = fmt.Fprintf(stderr, "%s\n", f.String())
		}
		_, _ = fmt.Fprintf(stderr, "[verify-build-cache] FAIL (%d findings)\n", len(findings))
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "[verify-build-cache] PASS (checked=%d)\n", len(checked))
	return 0
}

func readFileText(absRoot, rel string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(absRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n"), nil
}

func auditBuildCache(absRoot string) ([]string, []toolutil.Finding) {
	var checked []string
	var findings []toolutil.Finding

	wfList := []string{
		".github/workflows/ci.yml",
		".github/workflows/release-desktop.yml",
		".github/workflows/release-cli.yml",
	}
	wfTexts := make(map[string]string, len(wfList))
	for _, rel := range wfList {
		txt, err := readFileText(absRoot, rel)
		if err != nil {
			findings = append(findings, toolutil.Finding{
				RuleID:  "CACHE-01",
				File:    rel,
				Message: "缺少工作流文件: " + rel,
				FixHint: "补齐工作流并配置预装工具链范围与共享构建缓存",
			})
			continue
		}
		checked = append(checked, rel)
		wfTexts[rel] = txt
		findings = append(findings, checkPreinstalledGo(rel, txt)...)
	}

	findings = append(findings, checkRustCacheKeys(wfTexts)...)
	cChecked, cFindings := checkTauriBuildOverride(absRoot)
	checked = append(checked, cChecked...)
	findings = append(findings, cFindings...)

	sChecked, sFindings := checkNoUnconditionalTempCargoBypass(absRoot)
	checked = append(checked, sChecked...)
	findings = append(findings, sFindings...)

	return checked, findings
}

func checkPreinstalledGo(rel, txt string) []toolutil.Finding {
	if !strings.Contains(txt, "actions/setup-go") {
		return nil
	}
	if goVersionFileRe.MatchString(txt) || !goVersionRangeRe.MatchString(txt) {
		return []toolutil.Finding{{
			RuleID:  "CACHE-01",
			File:    rel,
			Message: "actions/setup-go 未使用向上兼容范围（go-version: '^1.x'），会导致云端每次现场下载 Go",
			FixHint: "将 go-version-file 改为 go-version: '^1.26.0' 以直接命中云端预装 Go 工具链",
		}}
	}
	return nil
}

func checkRustCacheKeys(wfTexts map[string]string) []toolutil.Finding {
	var findings []toolutil.Finding
	ciText := wfTexts[".github/workflows/ci.yml"]
	relText := wfTexts[".github/workflows/release-desktop.yml"]

	if ciText != "" && !strings.Contains(ciText, "shared-key: rust-gitview-release") {
		findings = append(findings, toolutil.Finding{
			RuleID:  "CACHE-02",
			File:    ".github/workflows/ci.yml",
			Message: "CI 工作流未对 eucli-rdd-gitview release 编译配置 shared-key: rust-gitview-release",
			FixHint: "为集成与 E2E 作业的 Swatinem/rust-cache@v2 配置 shared-key: rust-gitview-release 以与桌面发版互通",
		})
	}
	if relText != "" {
		if !strings.Contains(relText, "shared-key: rust-gitview-release") {
			findings = append(findings, toolutil.Finding{
				RuleID:  "CACHE-02",
				File:    ".github/workflows/release-desktop.yml",
				Message: "桌面发版工作流未共享 shared-key: rust-gitview-release，无法复用 CI 预热的 gitview release 缓存",
				FixHint: "添加面向 eucli-rdd-gitview 的 Swatinem/rust-cache@v2 并设置 shared-key: rust-gitview-release",
			})
		}
		if !strings.Contains(relText, "shared-key: rust-tauri-release") {
			findings = append(findings, toolutil.Finding{
				RuleID:  "CACHE-02",
				File:    ".github/workflows/release-desktop.yml",
				Message: "桌面发版工作流未对 src-tauri 独立配置 shared-key: rust-tauri-release",
				FixHint: "将桌面壳 release 缓存与日常 clippy debug 缓存解耦，避免缓存键撞车拒绝回写",
			})
		}
	}
	return findings
}

func checkTauriBuildOverride(absRoot string) ([]string, []toolutil.Finding) {
	rel := "eucli-repodesk-desktop/src-tauri/Cargo.toml"
	txt, err := readFileText(absRoot, rel)
	if err != nil {
		return nil, []toolutil.Finding{{
			RuleID:  "CACHE-03",
			File:    rel,
			Message: "缺少桌面壳 Cargo.toml: " + rel,
			FixHint: "确认路径并配置 [profile.release.build-override] opt-level = 2",
		}}
	}
	if !buildOverrideRe.MatchString(txt) {
		return []string{rel}, []toolutil.Finding{{
			RuleID:  "CACHE-03",
			File:    rel,
			Message: "桌面壳 Cargo.toml 缺少 [profile.release.build-override] opt-level 优化，编译期压缩前端资源将退化为 opt-level=0 慢速单核执行",
			FixHint: "添加 [profile.release.build-override] 与 opt-level = 2",
		}}
	}
	return []string{rel}, nil
}

func checkNoUnconditionalTempCargoBypass(absRoot string) ([]string, []toolutil.Finding) {
	type scriptCheck struct {
		rel      string
		mustHave string
		forbid   string
		reason   string
	}
	checks := []scriptCheck{
		{
			rel:      "eucli-repodesk-desktop/scripts/build-backend.mjs",
			mustHave: "resolveGitviewTargetDir",
			reason:   "build-backend.mjs 须通过 resolveGitviewTargetDir 在短路径下优先复用 crate 原生 target",
		},
		{
			rel:      ".dev-tools/general-verification-tools/lib/binaries.mjs",
			mustHave: "resolveCargoTargetDir",
			reason:   "lib/binaries.mjs 须通过 resolveCargoTargetDir 在短路径下优先复用 crate 原生 target",
		},
		{
			rel:      ".dev-tools/general-verification-tools/verify-app-lint/run.mjs",
			mustHave: "resolveCargoTargetDir",
			reason:   "verify-app-lint/run.mjs 须复用 resolveCargoTargetDir，禁止无条件分流到 os.tmpdir() 躲开 rust-cache",
		},
		{
			rel:      "eucli-repodesk/internal/e2e/e2e_test.go",
			mustHave: "resolveGitViewTargetDir",
			forbid:   `filepath.Join(bin, "cargo-target")`,
			reason:   "e2e_test.go 须通过 resolveGitViewTargetDir 复用已缓存的 gitview target，禁止在临时目录从零冷编译",
		},
	}

	var checked []string
	var findings []toolutil.Finding
	for _, c := range checks {
		txt, err := readFileText(absRoot, c.rel)
		if err != nil {
			continue
		}
		checked = append(checked, c.rel)
		if !strings.Contains(txt, c.mustHave) || (c.forbid != "" && strings.Contains(txt, c.forbid)) {
			findings = append(findings, toolutil.Finding{
				RuleID:  "CACHE-04",
				File:    c.rel,
				Message: c.reason,
				FixHint: "短路径（云端 CI 等）直接使用 crate 原生 target/，仅在 Windows 超长深工作树路径下按路径哈希分流短临时目录",
			})
		}
	}
	return checked, findings
}
