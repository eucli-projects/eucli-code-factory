package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	space "eucli-code-factory/internal/space/domain"
)

var defaultPorts = space.DefaultPorts()

func mustName(t *testing.T, s string) Name {
	t.Helper()
	n, err := ParseName(s)
	if err != nil {
		t.Fatalf("ParseName(%q) 失败：%v", s, err)
	}
	return n
}

func commit(c byte) string { return strings.Repeat(string(c), 40) }

func TestParseName(t *testing.T) {
	n := mustName(t, "012-sync-engine/storage")
	if n.String() != "012-sync-engine/storage" || n.Task() != "012-sync-engine" ||
		n.TaskNumber() != "012" || n.Topic() != "storage" {
		t.Fatalf("解析结果不对：%+v", n)
	}
	if n.InstanceSuffix() != "012-storage" {
		t.Errorf("实例身份后缀 = %s", n.InstanceSuffix())
	}
	if n.Cell().String() != "012-sync-engine/storage" {
		t.Errorf("格子 = %s", n.Cell())
	}

	for _, bad := range []string{
		"", "storage", "012-sync-engine", "012-sync-engine/", "/storage",
		"12-sync/storage", "012/storage", "012-Sync/storage", "012-sync/Storage",
		"012-sync/a/b", "012-sync/a_b", "main", "integration",
	} {
		if _, err := ParseName(bad); err == nil {
			t.Errorf("ParseName(%q) 应当失败", bad)
		}
	}
}

func TestOpenAllocatesLowestFreeSlot(t *testing.T) {
	r := NewRegistry()
	a, err := r.Open(mustName(t, "012-sync-engine/storage"), defaultPorts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Open(mustName(t, "012-sync-engine/export"), defaultPorts)
	if err != nil {
		t.Fatal(err)
	}
	if a.Slot != FirstBranchSlot || b.Slot != FirstBranchSlot+1 {
		t.Fatalf("槽位分配 = %d、%d", a.Slot, b.Slot)
	}
	if err := r.Retire(a.Name); err != nil {
		t.Fatal(err)
	}
	c, err := r.Open(mustName(t, "015-dark-mode/ui"), defaultPorts)
	if err != nil {
		t.Fatal(err)
	}
	if c.Slot != FirstBranchSlot {
		t.Fatalf("释放的槽位应被复用，实际：%d", c.Slot)
	}
}

func TestOpenRejectsDuplicatesAndSuffixConflicts(t *testing.T) {
	r := NewRegistry()
	if _, err := r.Open(mustName(t, "012-a/x"), defaultPorts); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Open(mustName(t, "012-a/x"), defaultPorts); err == nil {
		t.Error("重复登记应当失败")
	}
	if _, err := r.Open(mustName(t, "012-b/x"), defaultPorts); err == nil || !strings.Contains(err.Error(), "012-x") {
		t.Errorf("实例身份后缀冲突应当失败，实际：%v", err)
	}
}

func TestSlotsExhausted(t *testing.T) {
	ports := space.PortConfig{Base: 20000, Step: 10, Slots: space.MinSlots}
	r := NewRegistry()
	if _, err := r.Open(mustName(t, "012-a/x"), ports); err != nil {
		t.Fatal(err)
	}
	_, err := r.Open(mustName(t, "012-a/y"), ports)
	var se *SlotsExhaustedError
	if !errors.As(err, &se) {
		t.Fatalf("应返回 *SlotsExhaustedError，实际：%v", err)
	}
	if !strings.Contains(err.Error(), "012-a/x") {
		t.Errorf("错误信息应列出占用槽位的分支：%v", err)
	}
}

func TestCheckPorts(t *testing.T) {
	r := NewRegistry()
	if err := r.CheckPorts(space.PortConfig{Base: 30000, Step: 5, Slots: 10}); err != nil {
		t.Fatalf("没有分支时任何端口参数都应通过：%v", err)
	}
	n := mustName(t, "012-a/x")
	if _, err := r.Open(n, defaultPorts); err != nil {
		t.Fatal(err)
	}

	changed := defaultPorts
	changed.Base = 30000
	var pe *PortsChangedError
	if err := r.CheckPorts(changed); !errors.As(err, &pe) || !strings.Contains(err.Error(), "012-a/x") {
		t.Errorf("有分支时修改 base 应当失败并列出分支，实际：%v", err)
	}

	more := defaultPorts
	more.Slots = 200
	if err := r.CheckPorts(more); err != nil {
		t.Errorf("增加槽位数应当允许：%v", err)
	}
	fewer := defaultPorts
	fewer.Slots = FirstBranchSlot
	if err := r.CheckPorts(fewer); err == nil {
		t.Error("槽位数小于已占用槽位应当失败")
	}

	if err := r.Retire(n); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckPorts(changed); err != nil {
		t.Errorf("分支全部退役后应允许修改端口参数：%v", err)
	}
}

func TestVerifyRecordsAndQueueGate(t *testing.T) {
	r := NewRegistry()
	n := mustName(t, "012-sync-engine/storage")
	if _, err := r.Open(n, defaultPorts); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 19, 21, 30, 0, 0, time.UTC)

	if err := r.CheckQueueable(n, commit('a')); err == nil {
		t.Error("没有自测记录时不应允许排队")
	}
	if err := r.RecordVerify(n, VerifyRecord{Commit: commit('a'), Result: VerifyPassed, Time: now}); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckQueueable(n, commit('a')); err != nil {
		t.Errorf("当前提交已通过自测，应允许排队：%v", err)
	}
	err := r.CheckQueueable(n, commit('b'))
	if err == nil || !strings.Contains(err.Error(), "aaaaaaa") {
		t.Errorf("新提交没有自测记录时应拒绝，并提示最近一次通过的提交，实际：%v", err)
	}

	bad := []VerifyRecord{
		{Commit: "abc", Result: VerifyPassed, Time: now},
		{Commit: commit('c'), Result: VerifyFailed, Time: now},
		{Commit: commit('c'), Result: VerifyPassed, Reason: "x", Time: now},
		{Commit: commit('c'), Result: "maybe", Time: now},
		{Commit: commit('c'), Result: VerifyPassed},
	}
	for _, rec := range bad {
		if err := r.RecordVerify(n, rec); err == nil {
			t.Errorf("不合法的自测记录应当被拒绝：%+v", rec)
		}
	}
}

func TestStateRoundTrip(t *testing.T) {
	r := NewRegistry()
	n := mustName(t, "012-sync-engine/storage")
	if _, err := r.Open(n, defaultPorts); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Open(mustName(t, "015-dark-mode/ui"), defaultPorts); err != nil {
		t.Fatal(err)
	}
	rec := VerifyRecord{Commit: commit('a'), Result: VerifyPassed, Time: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)}
	if err := r.RecordVerify(n, rec); err != nil {
		t.Fatal(err)
	}

	restored, err := RestoreRegistry(r.State())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.State(), r.State()) {
		t.Fatalf("恢复后的状态不一致：\n%+v\n%+v", restored.State(), r.State())
	}
}

func TestRestoreRejectsCorruption(t *testing.T) {
	ports := defaultPorts
	cases := map[string]RegistryState{
		"有分支却没有端口参数": {Branches: []BranchState{{Name: "012-a/x", Slot: 2}}},
		"没有分支却有端口参数": {Ports: &ports},
		"槽位重复": {Ports: &ports, Branches: []BranchState{
			{Name: "012-a/x", Slot: 2}, {Name: "012-a/y", Slot: 2}}},
		"占用固定槽位": {Ports: &ports, Branches: []BranchState{{Name: "012-a/x", Slot: MainSlot}}},
		"分支名不合法": {Ports: &ports, Branches: []BranchState{{Name: "bad", Slot: 2}}},
		"实例身份后缀冲突": {Ports: &ports, Branches: []BranchState{
			{Name: "012-a/x", Slot: 2}, {Name: "012-b/x", Slot: 3}}},
	}
	for label, s := range cases {
		if _, err := RestoreRegistry(s); err == nil {
			t.Errorf("%s：应当失败", label)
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
