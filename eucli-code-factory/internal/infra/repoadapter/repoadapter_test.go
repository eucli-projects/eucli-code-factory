package repoadapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	space "eucli-code-factory/internal/space/domain"
)

// 各平台下输出 JSON 的命令行。
func commands() (ok, suffix, fail, noisy string) {
	if runtime.GOOS == "windows" {
		return `echo {"status":"ok","data":{"x":1}}`,
			`echo {"status":"ok","data":"%EUCLI_CF_INSTANCE_SUFFIX%"}`,
			`echo {"status":"failed","reason":"broken"} & exit 1`,
			`echo log line 1>&2 & echo {"status":"ok"}`
	}
	return `printf '{"status":"ok","data":{"x":1}}'`,
		`printf '{"status":"ok","data":"%s"}' "$EUCLI_CF_INSTANCE_SUFFIX"`,
		`printf '{"status":"failed","reason":"broken"}'; exit 1`,
		`echo log line 1>&2; printf '{"status":"ok"}'`
}

func writeManifest(t *testing.T, worktree, body string) {
	t.Helper()
	path := filepath.Join(worktree, ManifestPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func manifestBody(build, start, test, stop string) string {
	ok, _, _, _ := commands()
	q := func(s string) string { return "'" + s + "'" }
	return `contract = 1

[app]
name = "mini"
ports = 1

[commands]
deps = ` + q(ok) + `
build = ` + q(build) + `
start = ` + q(start) + `
health = ` + q(ok) + `
stop = ` + q(stop) + `
test = ` + q(test) + `
schema-version = ` + q(ok) + `
migrate = ` + q(ok) + `

[[exceptions]]
path = "node_modules"
reason = "test"
`
}

func context0(worktree string) adapter.Context {
	l := space.NewLayout(filepath.Dir(worktree), "repo")
	cell, _ := space.TaskCell("012-a", "x")
	return adapter.Context{Worktree: worktree, Runtime: l.Runtime(cell), Suffix: "012-x", PortBase: 20020, PortCount: 1}
}

func TestLoadAndRun(t *testing.T) {
	ok, suffix, fail, noisy := commands()
	wt := t.TempDir()
	writeManifest(t, wt, manifestBody(noisy, suffix, fail, ok))

	r := Runner{}
	m, err := r.LoadManifest(wt)
	if err != nil {
		t.Fatal(err)
	}
	if m.AppName != "mini" || m.Ports != 1 || len(m.Exceptions) != 1 {
		t.Fatalf("清单内容不对：%+v", m)
	}

	ctx := context.Background()
	c := context0(wt)
	logDir := t.TempDir()

	out, err := r.Run(ctx, m, adapter.CmdStart, c, time.Minute, filepath.Join(logDir, "start.log"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out.Data) != `"012-x"` {
		t.Fatalf("命令应能读到注入的实例身份后缀，实际：%s", out.Data)
	}

	out, err = r.Run(ctx, m, adapter.CmdTest, c, time.Minute, filepath.Join(logDir, "test.log"))
	if err != nil || out.Status != adapter.StatusFailed || out.Reason != "broken" {
		t.Fatalf("失败结果不对：%+v，%v", out, err)
	}

	logPath := filepath.Join(logDir, "build.log")
	if _, err := r.Run(ctx, m, adapter.CmdBuild, c, time.Minute, logPath); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(logPath); !strings.Contains(string(data), "log line") {
		t.Fatalf("标准错误应写入日志，实际：%q", data)
	}
}

func TestRunReportsContractViolation(t *testing.T) {
	wt := t.TempDir()
	plain := "echo done"
	writeManifest(t, wt, manifestBody(plain, plain, plain, plain))
	r := Runner{}
	m, err := r.LoadManifest(wt)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Run(context.Background(), m, adapter.CmdBuild, context0(wt), time.Minute, filepath.Join(t.TempDir(), "b.log"))
	var cv *adapter.ContractViolation
	if !errors.As(err, &cv) {
		t.Fatalf("非 JSON 输出应判为违反契约，实际：%v", err)
	}
}

func TestLoadManifestErrors(t *testing.T) {
	r := Runner{}
	if _, err := r.LoadManifest(t.TempDir()); err == nil {
		t.Error("缺少清单应当报错")
	}

	wt := t.TempDir()
	ok, _, _, _ := commands()
	writeManifest(t, wt, manifestBody(ok, ok, ok, ok)+"\n[extra]\nx = 1\n")
	if _, err := r.LoadManifest(wt); err == nil || !strings.Contains(err.Error(), "无法识别") {
		t.Errorf("未知配置项应当报错，实际：%v", err)
	}

	wt2 := t.TempDir()
	writeManifest(t, wt2, strings.Replace(manifestBody(ok, ok, ok, ok), "contract = 1", "contract = 9", 1))
	if _, err := r.LoadManifest(wt2); err == nil || !strings.Contains(err.Error(), "契约版本 9") {
		t.Errorf("不认识的契约版本应当报错，实际：%v", err)
	}
}
