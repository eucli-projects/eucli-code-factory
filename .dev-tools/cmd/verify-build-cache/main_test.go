package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedValidCacheRepo(t *testing.T, root string) {
	t.Helper()
	writeFixture(t, root, ".github/workflows/ci.yml", `
name: CI
jobs:
  static-and-unit:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: '^1.26.0'
      - uses: Swatinem/rust-cache@v2
        with:
          shared-key: rust-verify-check
          workspaces: |
            eucli-rdd-gitview
            eucli-repodesk-desktop/src-tauri
  integration-and-e2e:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: '^1.26.0'
      - uses: Swatinem/rust-cache@v2
        with:
          shared-key: rust-gitview-release
          workspaces: eucli-rdd-gitview
`)
	writeFixture(t, root, ".github/workflows/release-desktop.yml", `
name: Release Desktop
jobs:
  build:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: '^1.26.0'
      - uses: Swatinem/rust-cache@v2
        with:
          shared-key: rust-gitview-release
          workspaces: eucli-rdd-gitview
      - uses: Swatinem/rust-cache@v2
        with:
          shared-key: rust-tauri-release
          workspaces: eucli-repodesk-desktop/src-tauri
`)
	writeFixture(t, root, ".github/workflows/release-cli.yml", `
name: Release CLI
jobs:
  build:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: '^1.26.0'
`)
	writeFixture(t, root, "eucli-repodesk-desktop/src-tauri/Cargo.toml", `
[package]
name = "eucli-repodesk"
version = "0.16.0"

[profile.release.build-override]
opt-level = 2
`)
	writeFixture(t, root, "eucli-repodesk-desktop/scripts/build-backend.mjs", `
export function resolveGitviewTargetDir(dir) { return path.join(dir, 'target') }
`)
	writeFixture(t, root, ".dev-tools/general-verification-tools/lib/binaries.mjs", `
export function resolveCargoTargetDir(dir) { return path.join(dir, 'target') }
`)
	writeFixture(t, root, ".dev-tools/general-verification-tools/verify-app-lint/run.mjs", `
import { resolveCargoTargetDir } from '../lib/binaries.mjs'
`)
	writeFixture(t, root, "eucli-repodesk/internal/e2e/e2e_test.go", `
package e2e
func resolveGitViewTargetDir(crate string) string { return filepath.Join(crate, "target") }
`)
}

func TestVerifyBuildCachePassAndJSON(t *testing.T) {
	root := t.TempDir()
	seedValidCacheRepo(t, root)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "[verify-build-cache] PASS") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--root", root, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected --json exit 0, got %d (stderr=%s)", code, stderr.String())
	}
	var rep cacheAuditReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if !rep.Passed || len(rep.Findings) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestVerifyBuildCacheNegativeProofs(t *testing.T) {
	root := t.TempDir()
	seedValidCacheRepo(t, root)

	// 1. Exact go-version-file breaks preinstalled Go hit
	writeFixture(t, root, ".github/workflows/release-cli.yml", `
name: Release CLI
jobs:
  build:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version-file: eucli-repodesk/go.mod
`)
	// 2. Missing shared-key breaks CI <-> Release cache reuse
	writeFixture(t, root, ".github/workflows/release-desktop.yml", `
name: Release Desktop
jobs:
  build:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: '^1.26.0'
      - uses: Swatinem/rust-cache@v2
        with:
          workspaces: eucli-rdd-gitview
`)
	// 3. Missing build-override regresses Tauri Brotli compression to opt-level 0
	writeFixture(t, root, "eucli-repodesk-desktop/src-tauri/Cargo.toml", `
[package]
name = "eucli-repodesk"
version = "0.16.0"
`)
	// 4. Unconditional temp dir in e2e_test.go bypasses Cargo cache
	writeFixture(t, root, "eucli-repodesk/internal/e2e/e2e_test.go", `
package e2e
func compileGitView(root, bin string) error {
	target := filepath.Join(bin, "cargo-target")
	_ = target
	return nil
}
`)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", root}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 on broken cache config, got %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	errOut := stderr.String()
	for _, want := range []string{"CACHE-01", "CACHE-02", "CACHE-03", "CACHE-04"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("expected finding %s in stderr:\n%s", want, errOut)
		}
	}
}

func TestVerifyBuildCacheFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected --help exit 0, got %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--bad-flag"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 on unknown flag, got %d", code)
	}
}
