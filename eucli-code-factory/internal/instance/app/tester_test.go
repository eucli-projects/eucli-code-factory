package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	space "eucli-code-factory/internal/space/domain"
)

// scriptedAdapter 按预设脚本返回每条命令的结果，并记录调用顺序与日志路径。
// 没有预设时返回 ok；schema-version 的默认结果为 schema 版本 1。
type scriptedAdapter struct {
	mu       sync.Mutex
	calls    []adapter.Command
	logPaths []string
	results  map[adapter.Command][]adapter.Outcome
	errs     map[adapter.Command]error
	during   func(adapter.Command)
}

func (a *scriptedAdapter) Run(_ context.Context, _ adapter.Manifest, cmd adapter.Command, _ adapter.Context,
	_ time.Duration, logPath string) (adapter.Outcome, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, cmd)
	a.logPaths = append(a.logPaths, logPath)
	if a.during != nil {
		a.during(cmd)
	}
	if err := a.errs[cmd]; err != nil {
		return adapter.Outcome{}, err
	}
	queue := a.results[cmd]
	if len(queue) == 0 {
		if cmd == adapter.CmdSchemaVersion {
			return schemaVersion(1), nil
		}
		return adapter.Outcome{Status: adapter.StatusOK}, nil
	}
	out := queue[0]
	if len(queue) > 1 {
		a.results[cmd] = queue[1:]
	}
	return out, nil
}

func schemaVersion(v int) adapter.Outcome {
	data, _ := json.Marshal(map[string]int{"version": v})
	return adapter.Outcome{Status: adapter.StatusOK, Data: data}
}

type noDirs struct{}

func (noDirs) Ensure(...string) error { return nil }
func (noDirs) Reset(string) error     { return nil }

func freeGate(context.Context) (func(), error) { return func() {}, nil }

// schemaPreparer 像种子准备那样取得 schema 版本，使 schema-version 出现在适配器的调用顺序中；失败时报错。
type schemaPreparer struct{ needSeed bool }

func (p schemaPreparer) Prepare(ctx context.Context, inst Instance) (bool, error) {
	_, _, err := inst.SchemaVersion(ctx)
	return p.needSeed, err
}

func fastTimeouts() Timeouts {
	t := DefaultTimeouts()
	t.Ready, t.HealthInterval = 100*time.Millisecond, 5*time.Millisecond
	return t
}

func testContext() adapter.Context {
	cell, _ := space.TaskCell("012-a", "x")
	return adapter.Context{Worktree: "wt", Runtime: space.NewLayout("root", "repo").Runtime(cell)}
}

func failed(reason string) adapter.Outcome {
	return adapter.Outcome{Status: adapter.StatusFailed, Reason: reason}
}

func run(a *scriptedAdapter) error {
	steps := NewSteps(a, noDirs{}, freeGate, fastTimeouts())
	return NewTester(steps, schemaPreparer{}).Run(context.Background(), adapter.Manifest{}, testContext())
}

func TestPassingCycle(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdHealth: {failed("启动中"), failed("启动中"), {Status: adapter.StatusOK}},
	}}
	if err := run(a); err != nil {
		t.Fatal(err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdSchemaVersion, adapter.CmdStart,
		adapter.CmdHealth, adapter.CmdHealth, adapter.CmdHealth, adapter.CmdTest, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("调用顺序 = %v，应为 %v", a.calls, want)
	}
}

func TestTestFailureStillStops(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdTest: {failed("3 项不通过")},
	}}
	err := run(a)
	var se *StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdTest || se.Reason != "3 项不通过" {
		t.Fatalf("应报告 test 失败，实际：%v", err)
	}
	if a.calls[len(a.calls)-1] != adapter.CmdStop {
		t.Fatalf("测试失败后仍应停止实例：%v", a.calls)
	}
}

func TestNeverReadyFailsAndStops(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdHealth: {failed("端口未监听")},
	}}
	err := run(a)
	if err == nil || !strings.Contains(err.Error(), "未就绪") || !strings.Contains(err.Error(), "端口未监听") {
		t.Fatalf("应报告未就绪及原因，实际：%v", err)
	}
	if a.calls[len(a.calls)-1] != adapter.CmdStop {
		t.Fatalf("未就绪时仍应停止实例：%v", a.calls)
	}
}

func TestStopFailureIsReported(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdStop: {failed("进程拒绝退出")},
	}}
	if err := run(a); err == nil || !strings.Contains(err.Error(), "进程拒绝退出") {
		t.Fatalf("测试通过但停止失败也应报告，实际：%v", err)
	}
}

func TestBuildFailureSkipsStart(t *testing.T) {
	a := &scriptedAdapter{errs: map[adapter.Command]error{adapter.CmdBuild: errors.New("违反契约")}}
	if err := run(a); err == nil {
		t.Fatal("构建失败应当报错")
	}
	if !reflect.DeepEqual(a.calls, []adapter.Command{adapter.CmdDeps, adapter.CmdBuild}) {
		t.Fatalf("构建失败后不应启动实例：%v", a.calls)
	}
}

func TestSeedFailureSkipsStart(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdSchemaVersion: {failed("产物损坏")},
	}}
	err := run(a)
	var se *StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdSchemaVersion || se.Reason != "产物损坏" {
		t.Fatalf("应报告种子准备失败，实际：%v", err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdSchemaVersion}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("种子准备失败后不应启动实例：%v", a.calls)
	}
}

func TestNotApplicableStartSkipsHealthAndStop(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdStart: {{Status: adapter.StatusNotApplicable}},
	}}
	if err := run(a); err != nil {
		t.Fatal(err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdSchemaVersion, adapter.CmdStart, adapter.CmdTest}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("没有实例时不应检查就绪或停止：%v", a.calls)
	}
}

func TestSeedCalibrationRunsBeforeTestAndStopsOnFailure(t *testing.T) {
	a := &scriptedAdapter{}
	steps := NewSteps(a, noDirs{}, freeGate, fastTimeouts())
	if err := NewTester(steps, schemaPreparer{needSeed: true}).Run(context.Background(), adapter.Manifest{}, testContext()); err != nil {
		t.Fatal(err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdSchemaVersion, adapter.CmdStart,
		adapter.CmdHealth, adapter.CmdSeed, adapter.CmdTest, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("需要校准时应在就绪后、测试前调用 seed：%v，应为 %v", a.calls, want)
	}

	a = &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdSeed: {failed("写入基线数据失败")},
	}}
	steps = NewSteps(a, noDirs{}, freeGate, fastTimeouts())
	err := NewTester(steps, schemaPreparer{needSeed: true}).Run(context.Background(), adapter.Manifest{}, testContext())
	var se *StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdSeed || se.Reason != "写入基线数据失败" {
		t.Fatalf("seed 失败应报错，实际：%v", err)
	}
	wantFail := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdSchemaVersion, adapter.CmdStart,
		adapter.CmdHealth, adapter.CmdSeed, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, wantFail) {
		t.Fatalf("seed 失败后不应运行 test，但仍应停止实例：%v", a.calls)
	}
}
