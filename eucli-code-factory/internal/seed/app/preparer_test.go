package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
	space "eucli-code-factory/internal/space/domain"
)

// fakeAdapter 对 schema-version 返回预设的结果，并记录调用。
type fakeAdapter struct {
	out     adapter.Outcome
	err     error
	cmds    []adapter.Command
	logPath string
}

func (a *fakeAdapter) Run(_ context.Context, _ adapter.Manifest, cmd adapter.Command, _ adapter.Context,
	_ time.Duration, logPath string) (adapter.Outcome, error) {
	a.cmds = append(a.cmds, cmd)
	a.logPath = logPath
	return a.out, a.err
}

// copied 是一次种子复制。
type copied struct {
	dir    string
	number int
	dest   string
}

// fakeStore 返回预设的种子，并记录复制。
type fakeStore struct {
	seeds   []seed.Seed
	loadErr error
	loads   int
	copies  []copied
}

func (s *fakeStore) LoadSeeds(string) (seed.Catalog, error) {
	s.loads++
	if s.loadErr != nil {
		return seed.Catalog{}, s.loadErr
	}
	return seed.NewCatalog(s.seeds)
}

func (s *fakeStore) CopySeedData(dir string, number int, dest string) error {
	s.copies = append(s.copies, copied{dir, number, dest})
	return nil
}

func testContext() adapter.Context {
	l := space.NewLayout("root", "repo")
	cell, _ := space.TaskCell("012-a", "x")
	return adapter.Context{Worktree: l.Worktree(cell), Runtime: l.Runtime(cell), Shared: l.Shared()}
}

func version(v int) adapter.Outcome {
	return adapter.Outcome{Status: adapter.StatusOK, Data: json.RawMessage(`{"version":` + strconv.Itoa(v) + `}`)}
}

func seeds(schemas ...int) []seed.Seed {
	var list []seed.Seed
	for i, s := range schemas {
		list = append(list, seed.Seed{Number: i + 1, Label: seed.Label{
			Schema: s, Commit: strings.Repeat("a", 40), Time: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
		}})
	}
	return list
}

func prepare(a *fakeAdapter, s *fakeStore) error {
	return NewPreparer(a, s, time.Second).Prepare(context.Background(), adapter.Manifest{}, testContext())
}

func TestNotApplicableDoesNothing(t *testing.T) {
	a := &fakeAdapter{out: adapter.Outcome{Status: adapter.StatusNotApplicable}}
	s := &fakeStore{seeds: seeds(0, 1)}
	if err := prepare(a, s); err != nil {
		t.Fatal(err)
	}
	if len(a.cmds) != 1 || a.cmds[0] != adapter.CmdSchemaVersion {
		t.Fatalf("应只调用 schema-version：%v", a.cmds)
	}
	if want := filepath.Join(instanceapp.LogDir(testContext()), "schema-version.log"); a.logPath != want {
		t.Fatalf("日志应与实例测试的其他步骤放在一起：%s，应为 %s", a.logPath, want)
	}
	if s.loads != 0 || len(s.copies) != 0 {
		t.Fatalf("不适用时不应读取或复制种子：%d、%v", s.loads, s.copies)
	}
}

func TestCopiesSelectedSeed(t *testing.T) {
	a := &fakeAdapter{out: version(2)}
	s := &fakeStore{seeds: seeds(0, 1, 1, 3)}
	if err := prepare(a, s); err != nil {
		t.Fatal(err)
	}
	c := testContext()
	if len(s.copies) != 1 || s.copies[0] != (copied{c.Shared.Seeds, 3, c.Runtime.Instance}) {
		t.Fatalf("应把种子 3 从共享区复制到数据根：%v", s.copies)
	}
}

func TestNoMatchingSeedLeavesDataRootEmpty(t *testing.T) {
	for name, list := range map[string][]seed.Seed{"全部高于": seeds(3, 4), "没有种子": nil} {
		s := &fakeStore{seeds: list}
		if err := prepare(&fakeAdapter{out: version(2)}, s); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if s.loads != 1 || len(s.copies) != 0 {
			t.Fatalf("%s：没有符合的种子时不应复制：%v", name, s.copies)
		}
	}
}

func TestSchemaVersionProblemsAreStepErrors(t *testing.T) {
	cases := map[string]*fakeAdapter{
		"命令失败": {out: adapter.Outcome{Status: adapter.StatusFailed, Reason: "产物损坏"}},
		"违反契约": {out: adapter.Outcome{Status: adapter.StatusOK, Data: json.RawMessage(`{"version":"3"}`)}},
		"执行出错": {err: errors.New("超时")},
	}
	for name, a := range cases {
		s := &fakeStore{}
		err := prepare(a, s)
		var se *instanceapp.StepError
		if !errors.As(err, &se) || se.Step != adapter.CmdSchemaVersion {
			t.Errorf("%s：应报告 schema-version 失败，实际：%v", name, err)
		}
		if s.loads != 0 {
			t.Errorf("%s：schema-version 失败时不应读取种子", name)
		}
	}
}

func TestLoadErrorIsReported(t *testing.T) {
	s := &fakeStore{loadErr: errors.New("种子损坏")}
	if err := prepare(&fakeAdapter{out: version(1)}, s); err == nil || err.Error() != "种子损坏" {
		t.Fatalf("读取种子失败应当报错，实际：%v", err)
	}
}
