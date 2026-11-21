package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	adapter "eucli-code-factory/internal/adapter/domain"
)

const testLogDir = "logs"

func instanceOn(a *scriptedAdapter, dirs Dirs, gate func(context.Context) (func(), error)) Instance {
	return NewSteps(a, dirs, gate, fastTimeouts()).On(adapter.Manifest{}, testContext(), testLogDir)
}

// recordedDirs 记录目录操作。
type recordedDirs struct{ ops []string }

func (d *recordedDirs) Ensure(paths ...string) error {
	for _, p := range paths {
		d.ops = append(d.ops, "ensure "+p)
	}
	return nil
}

func (d *recordedDirs) Reset(path string) error {
	d.ops = append(d.ops, "reset "+path)
	return nil
}

func TestPrepareDirs(t *testing.T) {
	d := &recordedDirs{}
	if err := instanceOn(&scriptedAdapter{}, d, freeGate).PrepareDirs(); err != nil {
		t.Fatal(err)
	}
	r := testContext().Runtime
	want := []string{"reset " + r.Build, "reset " + r.Instance, "reset " + testLogDir, "ensure " + r.Deps, "ensure " + r.QuickBuild}
	if !reflect.DeepEqual(d.ops, want) {
		t.Fatalf("应清空构建产物、数据根与日志目录，并确保依赖与快速构建目录存在：%v", d.ops)
	}
}

func TestStepsLogToLogDir(t *testing.T) {
	a := &scriptedAdapter{}
	inst := instanceOn(a, noDirs{}, freeGate)
	ctx := context.Background()
	if err := errors.Join(inst.Deps(ctx), inst.Build(ctx), inst.Migrate(ctx), inst.Smoke(ctx), inst.Test(ctx)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := inst.SchemaVersion(ctx); err != nil {
		t.Fatal(err)
	}
	for i, cmd := range a.calls {
		if want := filepath.Join(testLogDir, string(cmd)+".log"); a.logPaths[i] != want {
			t.Errorf("%s 的日志应为 %s，实际 %s", cmd, want, a.logPaths[i])
		}
	}
}

func TestBuildHoldsSlot(t *testing.T) {
	for name, buildErr := range map[string]error{"成功": nil, "失败": errors.New("编译错误")} {
		var held, released bool
		gate := func(context.Context) (func(), error) {
			held = true
			return func() { released = true }, nil
		}
		a := &scriptedAdapter{errs: map[adapter.Command]error{adapter.CmdBuild: buildErr}}
		a.during = func(cmd adapter.Command) {
			if cmd == adapter.CmdBuild && (!held || released) {
				t.Errorf("%s：构建应在构建名额内进行", name)
			}
		}
		err := instanceOn(a, noDirs{}, gate).Build(context.Background())
		if (err != nil) != (buildErr != nil) || !released {
			t.Errorf("%s：构建结束后应归还名额，结果 %v", name, err)
		}
	}

	interrupted := func(context.Context) (func(), error) { return nil, context.Canceled }
	a := &scriptedAdapter{}
	if err := instanceOn(a, noDirs{}, interrupted).Build(context.Background()); !errors.Is(err, context.Canceled) || len(a.calls) != 0 {
		t.Fatalf("等待名额时中断应报错且不构建：%v，%v", err, a.calls)
	}
}

func TestSchemaVersionStep(t *testing.T) {
	ctx := context.Background()
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{adapter.CmdSchemaVersion: {schemaVersion(7)}}}
	if v, ok, err := instanceOn(a, noDirs{}, freeGate).SchemaVersion(ctx); err != nil || !ok || v != 7 {
		t.Fatalf("应取得 schema 版本 7：%d、%v、%v", v, ok, err)
	}
	a = &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdSchemaVersion: {{Status: adapter.StatusNotApplicable}},
	}}
	if _, ok, err := instanceOn(a, noDirs{}, freeGate).SchemaVersion(ctx); err != nil || ok {
		t.Fatalf("not-applicable 时应用没有 schema：%v、%v", ok, err)
	}

	cases := map[string]*scriptedAdapter{
		"命令失败": {results: map[adapter.Command][]adapter.Outcome{adapter.CmdSchemaVersion: {failed("产物损坏")}}},
		"违反契约": {results: map[adapter.Command][]adapter.Outcome{
			adapter.CmdSchemaVersion: {{Status: adapter.StatusOK, Data: []byte(`{"version":"3"}`)}},
		}},
		"执行出错": {errs: map[adapter.Command]error{adapter.CmdSchemaVersion: errors.New("超时")}},
	}
	for name, a := range cases {
		_, _, err := instanceOn(a, noDirs{}, freeGate).SchemaVersion(ctx)
		var se *StepError
		if !errors.As(err, &se) || se.Step != adapter.CmdSchemaVersion {
			t.Errorf("%s：应报告 schema-version 失败，实际：%v", name, err)
		}
	}
}

func TestMigrateFailure(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{adapter.CmdMigrate: {failed("迁移 12 出错")}}}
	err := instanceOn(a, noDirs{}, freeGate).Migrate(context.Background())
	var se *StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdMigrate || se.Reason != "迁移 12 出错" {
		t.Fatalf("应报告 migrate 失败，实际：%v", err)
	}
}

func TestSmoke(t *testing.T) {
	a := &scriptedAdapter{}
	if err := instanceOn(a, noDirs{}, freeGate).Smoke(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []adapter.Command{adapter.CmdStart, adapter.CmdHealth, adapter.CmdStop}; !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("冒烟应启动、等待就绪、停止：%v", a.calls)
	}

	a = &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{adapter.CmdHealth: {failed("端口未监听")}}}
	err := instanceOn(a, noDirs{}, freeGate).Smoke(context.Background())
	if err == nil || !strings.Contains(err.Error(), "未就绪") || a.calls[len(a.calls)-1] != adapter.CmdStop {
		t.Fatalf("未就绪时冒烟失败且仍停止实例：%v，%v", err, a.calls)
	}
}

func TestWhileRunningStopsWhenDuringFails(t *testing.T) {
	a := &scriptedAdapter{}
	boom := errors.New("检查失败")
	err := instanceOn(a, noDirs{}, freeGate).WhileRunning(context.Background(), func(context.Context) error { return boom })
	if !errors.Is(err, boom) || a.calls[len(a.calls)-1] != adapter.CmdStop {
		t.Fatalf("during 失败时应报告它并停止实例：%v，%v", err, a.calls)
	}
}

func TestSeedVersionAndSeedSteps(t *testing.T) {
	ctx := context.Background()
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdSeedVersion: {{Status: adapter.StatusOK, Data: []byte(`{"version":"v2"}`)}},
	}}
	if v, ok, err := instanceOn(a, noDirs{}, freeGate).SeedVersion(ctx); err != nil || !ok || v != "v2" {
		t.Fatalf("应取得基线脚本版本 v2：%q、%v、%v", v, ok, err)
	}
	if err := instanceOn(a, noDirs{}, freeGate).Seed(ctx); err != nil {
		t.Fatal(err)
	}

	// 契约 1 清单跳过 seed-version 与 seed，不调用适配器。
	a1 := &scriptedAdapter{}
	inst1 := NewSteps(a1, noDirs{}, freeGate, fastTimeouts()).On(adapter.Manifest{Contract: adapter.ContractV1}, testContext(), testLogDir)
	if v, ok, err := inst1.SeedVersion(ctx); err != nil || ok || v != "" {
		t.Fatalf("契约 1 应视为未启用基线脚本：%q、%v、%v", v, ok, err)
	}
	if err := inst1.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if len(a1.calls) != 0 {
		t.Fatalf("契约 1 不应调用适配器：%v", a1.calls)
	}
}
