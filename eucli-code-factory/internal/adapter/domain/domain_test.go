package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	space "eucli-code-factory/internal/space/domain"
)

func fullCommands() map[string]string {
	m := map[string]string{}
	for _, c := range Commands() {
		m[string(c)] = "tool " + string(c)
	}
	return m
}

func validInput() ManifestInput {
	return ManifestInput{
		Contract: SupportedContract,
		AppName:  "my-app",
		Ports:    2,
		Commands: fullCommands(),
		Exceptions: []ExceptionInput{
			{Path: "node_modules", Reason: "工具链只能在源码树内生成依赖目录"},
		},
		QuickBuildEnv: map[string]string{"CARGO_TARGET_DIR": "${EUCLI_CF_QUICK_BUILD_DIR}"},
	}
}

func TestNewManifestAcceptsValidInput(t *testing.T) {
	m, err := NewManifest(validInput())
	if err != nil {
		t.Fatal(err)
	}
	if m.Contract != ContractV2 || len(m.Commands) != len(Commands()) || len(m.Exceptions) != 1 || m.Ports != 2 {
		t.Fatalf("清单内容不对：%+v", m)
	}
	if !m.HasCommand(CmdSeedVersion) || !m.HasCommand(CmdSeed) {
		t.Fatalf("契约 2 清单应包含 seed-version 与 seed：%+v", m.Commands)
	}

	// 兼容契约 1：不含 seed-version 与 seed。
	v1 := validInput()
	v1.Contract = ContractV1
	v1.Commands = map[string]string{}
	for _, c := range CommandsFor(ContractV1) {
		v1.Commands[string(c)] = "tool " + string(c)
	}
	m1, err := NewManifest(v1)
	if err != nil {
		t.Fatalf("应兼容契约 1：%v", err)
	}
	if m1.Contract != ContractV1 || m1.HasCommand(CmdSeedVersion) || m1.HasCommand(CmdSeed) {
		t.Fatalf("契约 1 清单内容不对：%+v", m1)
	}
}

func TestNewManifestRejectsUnknownContract(t *testing.T) {
	in := validInput()
	in.Contract = 3
	if _, err := NewManifest(in); err == nil || !strings.Contains(err.Error(), "契约版本 3") {
		t.Fatalf("不认识的契约版本应当直接报错，实际：%v", err)
	}
}

func TestNewManifestReportsAllProblems(t *testing.T) {
	in := validInput()
	in.AppName = "-bad"
	in.Ports = -1
	delete(in.Commands, "test")
	in.Commands["deploy"] = "x"
	in.Exceptions = append(in.Exceptions, ExceptionInput{Path: "../x", Reason: "r"})
	in.QuickBuildEnv = map[string]string{
		"EUCLI_CF_WORKTREE": "x",
		"A":                 "${HOME}",
		"B":                 "$EUCLI_CF_PORT_BASE",
	}
	_, err := NewManifest(in)
	var me *ManifestError
	if !errors.As(err, &me) {
		t.Fatalf("应返回 *ManifestError，实际：%v", err)
	}
	for _, want := range []string{"app.name", "app.ports", "commands.test", "commands.deploy", "../x",
		"EUCLI_CF_WORKTREE", "quick-build.env.A", "quick-build.env.B"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息缺少 %s：%v", want, err)
		}
	}
}

func TestContextEnvAndExecEnv(t *testing.T) {
	l := space.NewLayout("root", "my-app")
	cell, _ := space.TaskCell("012-a", "x")
	c := Context{Worktree: "wt", Runtime: l.Runtime(cell), Shared: l.Shared(), Suffix: "012-x", PortBase: 20020, PortCount: 2}

	env := c.Env()
	if len(env) != len(contextVars) {
		t.Fatalf("注入变量数 = %d，应为 %d", len(env), len(contextVars))
	}
	for _, want := range []string{"EUCLI_CF_CONTRACT=2", "EUCLI_CF_INSTANCE_SUFFIX=012-x", "EUCLI_CF_PORT_BASE=20020"} {
		if !contains(env, want) {
			t.Errorf("注入变量缺少 %s：%v", want, env)
		}
	}

	m, err := NewManifest(validInput())
	if err != nil {
		t.Fatal(err)
	}
	exec := m.ExecEnv(c)
	if want := "CARGO_TARGET_DIR=" + c.Runtime.QuickBuild; !contains(exec, want) {
		t.Errorf("快速构建变量应展开为 %s：%v", want, exec)
	}

	v1 := validInput()
	v1.Contract = ContractV1
	v1.Commands = map[string]string{}
	for _, cmd := range CommandsFor(ContractV1) {
		v1.Commands[string(cmd)] = "tool " + string(cmd)
	}
	m1, err := NewManifest(v1)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(m1.Env(c), "EUCLI_CF_CONTRACT=1") {
		t.Errorf("契约 1 清单注入的 EUCLI_CF_CONTRACT 应为 1：%v", m1.Env(c))
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestInterpret(t *testing.T) {
	ok, err := Interpret(CmdStart, 0, []byte(`  {"status":"ok","data":{"pid":1234}}`+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if ok.Status != StatusOK || string(ok.Data) != `{"pid":1234}` {
		t.Fatalf("结果不对：%+v", ok)
	}
	failed, err := Interpret(CmdTest, 1, []byte(`{"status":"failed","reason":"3 项不通过"}`))
	if err != nil || failed.Reason != "3 项不通过" {
		t.Fatalf("失败结果解读不对：%+v，%v", failed, err)
	}
	if na, err := Interpret(CmdMigrate, 0, []byte(`{"status":"not-applicable"}`)); err != nil || na.Status != StatusNotApplicable {
		t.Fatalf("不适用结果解读不对：%+v，%v", na, err)
	}

	violations := map[string]struct {
		code int
		out  string
	}{
		"空输出":        {0, " "},
		"不是 JSON":    {0, "done"},
		"数组":         {0, `[1]`},
		"两个对象":       {0, `{"status":"ok"}{"status":"ok"}`},
		"未知字段":       {0, `{"status":"ok","extra":1}`},
		"状态不合法":      {0, `{"status":"good"}`},
		"退出码 0 却失败":  {0, `{"status":"failed","reason":"x"}`},
		"退出码非 0 却成功": {2, `{"status":"ok"}`},
		"失败没有原因":     {1, `{"status":"failed"}`},
		"null":       {0, `null`},
	}
	for label, c := range violations {
		_, err := Interpret(CmdBuild, c.code, []byte(c.out))
		var cv *ContractViolation
		if !errors.As(err, &cv) {
			t.Errorf("%s：应判为违反契约，实际：%v", label, err)
		}
	}
}

func TestExceptions(t *testing.T) {
	var exs []Exception
	for _, p := range []string{"node_modules", "**/__pycache__", "*.log"} {
		e, err := NewException(p, "测试")
		if err != nil {
			t.Fatal(err)
		}
		exs = append(exs, e)
	}
	ignored := []string{
		"node_modules/",         // 根目录下，已登记
		"node_modules/pkg/a.js", // 上级目录已登记
		"web/node_modules",      // 只登记了根目录下的 node_modules
		"__pycache__",           // ** 匹配零层
		"src/app/__pycache__/x.pyc",
		"build.log",     // 根目录下的 *.log
		"logs/run.log",  // * 只匹配一层
		".pytest_cache", // 未登记
	}
	got := Unregistered(ignored, exs)
	want := []string{".pytest_cache", "logs/run.log", "web/node_modules"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Unregistered = %v，应为 %v", got, want)
	}
}

func TestNewExceptionRejectsInvalid(t *testing.T) {
	for _, p := range []string{"", "/abs", `a\b`, "a//b", "../x", "a/./b", "[bad"} {
		if _, err := NewException(p, "原因"); err == nil {
			t.Errorf("NewException(%q) 应当失败", p)
		}
	}
	if _, err := NewException("node_modules", " "); err == nil {
		t.Error("缺少 reason 应当失败")
	}
}
