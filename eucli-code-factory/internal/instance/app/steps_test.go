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

func TestPrepareDirsAndKeepData(t *testing.T) {
	d := &recordedDirs{}
	if err := instanceOn(&scriptedAdapter{}, d, freeGate).PrepareDirs(); err != nil {
		t.Fatal(err)
	}
	r := testContext().Runtime
	want := []string{"reset " + r.Build, "reset " + r.Instance, "reset " + testLogDir, "ensure " + r.Deps, "ensure " + r.QuickBuild}
	if !reflect.DeepEqual(d.ops, want) {
		t.Fatalf("PrepareDirs 应清空构建产物、数据根与日志目录：%v", d.ops)
	}

	d = &recordedDirs{}
	if err := instanceOn(&scriptedAdapter{}, d, freeGate).PrepareKeepData(); err != nil {
		t.Fatal(err)
	}
	wantKeep := []string{"reset " + r.Build, "reset " + testLogDir, "ensure " + r.Instance, "ensure " + r.Deps, "ensure " + r.QuickBuild}
	if !reflect.DeepEqual(d.ops, wantKeep) {
		t.Fatalf("PrepareKeepData 应保留数据根：%v", d.ops)
	}
}

func TestStepsLogToLogDir(t *testing.T) {
	a := &scriptedAdapter{}
	inst := instanceOn(a, noDirs{}, freeGate)
	ctx := context.Background()
	if err := errors.Join(inst.Deps(ctx), inst.Build(ctx), inst.Test(ctx), inst.Stop(ctx)); err != nil {
		t.Fatal(err)
	}
	if _, err := inst.Seed(ctx); err != nil {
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

func TestStartAndKeepRunning(t *testing.T) {
	ctx := context.Background()
	a := &scriptedAdapter{}
	ok, _, err := instanceOn(a, noDirs{}, freeGate).StartAndKeepRunning(ctx, true)
	if err != nil || !ok {
		t.Fatalf("启动并生成基线数据应成功：%v、%v", ok, err)
	}
	if want := []adapter.Command{adapter.CmdStart, adapter.CmdHealth, adapter.CmdSeed}; !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("应保持实例运行不停止：%v", a.calls)
	}

	// seed 失败时应自动停止实例再报错。
	a = &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{adapter.CmdSeed: {failed("脚本出错")}}}
	if _, _, err := instanceOn(a, noDirs{}, freeGate).StartAndKeepRunning(ctx, true); err == nil || !strings.Contains(err.Error(), "脚本出错") {
		t.Fatalf("seed 失败应当报错，实际：%v", err)
	}
	if want := []adapter.Command{adapter.CmdStart, adapter.CmdHealth, adapter.CmdSeed, adapter.CmdStop}; !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("seed 失败时必须停止实例：%v", a.calls)
	}

	// start 返回 not-applicable 时返回 applicable=false 且不调用 health/seed/stop。
	a = &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{adapter.CmdStart: {{Status: adapter.StatusNotApplicable}}}}
	if ok, _, err := instanceOn(a, noDirs{}, freeGate).StartAndKeepRunning(ctx, true); err != nil || ok {
		t.Fatalf("无常驻进程时应返回不适用：%v、%v", ok, err)
	}
	if !reflect.DeepEqual(a.calls, []adapter.Command{adapter.CmdStart}) {
		t.Fatalf("start 不适用时不应继续：%v", a.calls)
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
