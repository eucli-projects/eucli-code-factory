package app

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	space "eucli-code-factory/internal/space/domain"
)

// scriptedAdapter 按预设脚本返回每条命令的结果，并记录调用顺序与日志路径。没有预设时返回 ok。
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
		return adapter.Outcome{Status: adapter.StatusOK}, nil
	}
	out := queue[0]
	if len(queue) > 1 {
		a.results[cmd] = queue[1:]
	}
	return out, nil
}

type noDirs struct{}

func (noDirs) Ensure(...string) error { return nil }
func (noDirs) Reset(string) error     { return nil }

func freeGate(context.Context) (func(), error) { return func() {}, nil }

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
	return NewTester(steps).Run(context.Background(), adapter.Manifest{}, testContext())
}

func TestPassingCycle(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdHealth: {failed("启动中"), failed("启动中"), {Status: adapter.StatusOK}},
	}}
	if err := run(a); err != nil {
		t.Fatal(err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdStart,
		adapter.CmdHealth, adapter.CmdHealth, adapter.CmdHealth, adapter.CmdSeed, adapter.CmdTest, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("调用顺序 = %v，应为 %v", a.calls, want)
	}
}

func TestSeedFailureSkipsTestAndStillStops(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdSeed: {failed("基线脚本报错")},
	}}
	err := run(a)
	var se *StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdSeed || se.Reason != "基线脚本报错" {
		t.Fatalf("应报告 seed 失败，实际：%v", err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdStart, adapter.CmdHealth, adapter.CmdSeed, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("seed 失败后不应执行 test，但仍应停止实例：%v", a.calls)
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

func TestNotApplicableStartSkipsHealthAndStop(t *testing.T) {
	a := &scriptedAdapter{results: map[adapter.Command][]adapter.Outcome{
		adapter.CmdStart: {{Status: adapter.StatusNotApplicable}},
	}}
	if err := run(a); err != nil {
		t.Fatal(err)
	}
	want := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdStart, adapter.CmdSeed, adapter.CmdTest}
	if !reflect.DeepEqual(a.calls, want) {
		t.Fatalf("没有实例时不应检查就绪或停止：%v", a.calls)
	}
}

func TestRunDataSeedAndDebugStartStop(t *testing.T) {
	ctx := context.Background()
	a := &scriptedAdapter{}
	tester := NewTester(NewSteps(a, noDirs{}, freeGate, fastTimeouts()))
	applicable, err := tester.RunDataSeed(ctx, adapter.Manifest{}, testContext())
	if err != nil || !applicable {
		t.Fatalf("RunDataSeed 应成功：%v、%v", applicable, err)
	}
	wantSeed := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdStart, adapter.CmdHealth, adapter.CmdSeed, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, wantSeed) {
		t.Fatalf("RunDataSeed 调用顺序不对：%v", a.calls)
	}

	a = &scriptedAdapter{}
	tester = NewTester(NewSteps(a, noDirs{}, freeGate, fastTimeouts()))
	if ok, _, err := tester.StartDebug(ctx, adapter.Manifest{}, testContext(), false); err != nil || !ok {
		t.Fatalf("StartDebug 应成功：%v、%v", ok, err)
	}
	if err := tester.StopDebug(ctx, adapter.Manifest{}, testContext()); err != nil {
		t.Fatal(err)
	}
	wantDebug := []adapter.Command{adapter.CmdDeps, adapter.CmdBuild, adapter.CmdStart, adapter.CmdHealth, adapter.CmdStop}
	if !reflect.DeepEqual(a.calls, wantDebug) {
		t.Fatalf("StartDebug + StopDebug 调用顺序不对：%v", a.calls)
	}
}
