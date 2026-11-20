package app

import (
	"context"
	"errors"
	"testing"

	adapter "eucli-code-factory/internal/adapter/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
	space "eucli-code-factory/internal/space/domain"
)

func testContext() adapter.Context {
	l := space.NewLayout("root", "repo")
	cell, _ := space.TaskCell("012-a", "x")
	return adapter.Context{Worktree: l.Worktree(cell), Runtime: l.Runtime(cell), Shared: l.Shared()}
}

func prepare(a *fakeAdapter, s *fakeStore) error {
	c := testContext()
	inst := newSteps(a).On(adapter.Manifest{}, c, instanceapp.LogDir(c))
	return NewPreparer(s).Prepare(context.Background(), inst)
}

func schemaAdapter(out adapter.Outcome) *fakeAdapter {
	a := newFakeAdapter(&events{})
	a.results[adapter.CmdSchemaVersion] = out
	return a
}

func TestNotApplicableDoesNothing(t *testing.T) {
	a := schemaAdapter(notApplicable())
	s := &fakeStore{ev: &events{}, seeds: seeds(0, 1)}
	if err := prepare(a, s); err != nil {
		t.Fatal(err)
	}
	if a.ev.String() != string(adapter.CmdSchemaVersion) {
		t.Fatalf("应只调用 schema-version：%s", a.ev)
	}
	if s.loads != 0 || len(s.copies) != 0 {
		t.Fatalf("不适用时不应读取或复制种子：%d、%v", s.loads, s.copies)
	}
}

func TestCopiesSelectedSeed(t *testing.T) {
	s := &fakeStore{ev: &events{}, seeds: seeds(0, 1, 1, 3)}
	if err := prepare(schemaAdapter(version(2)), s); err != nil {
		t.Fatal(err)
	}
	c := testContext()
	if len(s.copies) != 1 || s.copies[0] != (copied{c.Shared.Seeds, 3, c.Runtime.Instance}) {
		t.Fatalf("应把种子 3 从共享区复制到数据根：%v", s.copies)
	}
}

func TestNoMatchingSeedLeavesDataRootEmpty(t *testing.T) {
	for name, list := range map[string][]seed.Seed{"全部高于": seeds(3, 4), "没有种子": nil} {
		s := &fakeStore{ev: &events{}, seeds: list}
		if err := prepare(schemaAdapter(version(2)), s); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if s.loads != 1 || len(s.copies) != 0 {
			t.Fatalf("%s：没有符合的种子时不应复制：%v", name, s.copies)
		}
	}
}

func TestSchemaVersionFailureStopsPreparing(t *testing.T) {
	s := &fakeStore{ev: &events{}}
	err := prepare(schemaAdapter(failed("产物损坏")), s)
	var se *instanceapp.StepError
	if !errors.As(err, &se) || se.Step != adapter.CmdSchemaVersion || se.Reason != "产物损坏" {
		t.Fatalf("应报告 schema-version 失败，实际：%v", err)
	}
	if s.loads != 0 {
		t.Fatal("schema-version 失败时不应读取种子")
	}
}

func TestLoadErrorIsReported(t *testing.T) {
	s := &fakeStore{ev: &events{}, loadErr: errors.New("种子损坏")}
	if err := prepare(schemaAdapter(version(1)), s); err == nil || err.Error() != "种子损坏" {
		t.Fatalf("读取种子失败应当报错，实际：%v", err)
	}
}
