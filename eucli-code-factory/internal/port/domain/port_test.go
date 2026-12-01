package domain

import (
	"reflect"
	"strings"
	"testing"
)

var (
	ownerA = Owner{Space: "0123456789abcdef", Branch: "012-a/x"}
	ownerB = Owner{Space: "fedcba9876543210", Branch: "012-a/x"}
	small  = Range{From: 20000, To: 20009}
)

func allFree(int) bool { return true }

func TestRangeValidate(t *testing.T) {
	if err := DefaultRange().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Range{{From: 80, To: 100}, {From: 30000, To: 20000}, {From: 60000, To: 70000}} {
		if err := bad.Validate(); err == nil {
			t.Errorf("%+v 应当不合法", bad)
		}
	}
}

func TestEnsureAllocatesLowestFreeAcrossOwners(t *testing.T) {
	tb := NewTable()
	a, err := tb.Ensure(ownerA, []string{"web", "api"}, small, allFree)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"api": 20000, "web": 20001}; !reflect.DeepEqual(a, want) {
		t.Fatalf("分配 = %v，应为 %v", a, want)
	}
	// 另一个开发空间里同名分支、同名端口：全局唯一，不会拿到相同端口。
	b, err := tb.Ensure(ownerB, []string{"web"}, small, func(p int) bool { return p != 20002 })
	if err != nil {
		t.Fatal(err)
	}
	if b["web"] != 20003 {
		t.Fatalf("应跳过已分配与被占用的端口，实际：%v", b)
	}
	if got := tb.OfSpace(ownerA.Space); !reflect.DeepEqual(got, map[string]map[string]int{ownerA.Branch: a}) {
		t.Fatalf("OfSpace = %v", got)
	}
}

func TestEnsureRefreshSemantics(t *testing.T) {
	tb := NewTable()
	if _, err := tb.Ensure(ownerA, []string{"web", "api", "old"}, small, allFree); err != nil {
		t.Fatal(err)
	}
	// api(20000) 被占用；old 不再需要；新增 db。
	got, err := tb.Ensure(ownerA, []string{"web", "api", "db"}, small, func(p int) bool { return p != 20000 })
	if err != nil {
		t.Fatal(err)
	}
	if got["web"] != 20002 {
		t.Errorf("仍空闲的端口应保留：%v", got)
	}
	if got["api"] == 20000 || got["db"] == 0 || len(got) != 3 {
		t.Errorf("被占用的应换新、缺少的应补齐：%v", got)
	}
	if _, ok := tb.Of(ownerA)["old"]; ok {
		t.Errorf("不再需要的端口应释放：%v", tb.Of(ownerA))
	}
}

func TestEnsureFailsAtomicallyWhenExhausted(t *testing.T) {
	tb := NewTable()
	if _, err := tb.Ensure(ownerA, []string{"web"}, Range{From: 20000, To: 20000}, allFree); err != nil {
		t.Fatal(err)
	}
	before := tb.State()
	_, err := tb.Ensure(ownerB, []string{"web"}, Range{From: 20000, To: 20000}, allFree)
	if err == nil || !strings.Contains(err.Error(), "没有可用端口") {
		t.Fatalf("范围用完应当失败，实际：%v", err)
	}
	if !reflect.DeepEqual(tb.State(), before) {
		t.Fatal("失败时分配表应保持不变")
	}
}

func TestRelease(t *testing.T) {
	tb := NewTable()
	a, _ := tb.Ensure(ownerA, []string{"web"}, small, allFree)
	_, _ = tb.Ensure(ownerB, []string{"web"}, small, allFree)
	if got := tb.Release(ownerA); !reflect.DeepEqual(got, a) {
		t.Fatalf("Release 应返回被释放的端口：%v", got)
	}
	if len(tb.Of(ownerA)) != 0 || len(tb.Of(ownerB)) != 1 {
		t.Fatal("只应释放指定归属的端口")
	}
	again, _ := tb.Ensure(Owner{Space: "x", Branch: "y"}, []string{"web"}, small, allFree)
	if again["web"] != a["web"] {
		t.Fatalf("释放的端口应能再分配：%v", again)
	}
}

func TestRestoreTable(t *testing.T) {
	tb := NewTable()
	_, _ = tb.Ensure(ownerA, []string{"web", "api"}, small, allFree)
	restored, err := RestoreTable(tb.State())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.State(), tb.State()) {
		t.Fatal("恢复后的状态不一致")
	}
	cases := map[string][]Allocation{
		"端口重复":  {{Owner: ownerA, Name: "a", Port: 1}, {Owner: ownerB, Name: "b", Port: 1}},
		"端口名重复": {{Owner: ownerA, Name: "a", Port: 1}, {Owner: ownerA, Name: "a", Port: 2}},
		"端口越界":  {{Owner: ownerA, Name: "a", Port: 70000}},
		"缺少字段":  {{Owner: Owner{Space: "s"}, Name: "a", Port: 1}},
	}
	for label, items := range cases {
		if _, err := RestoreTable(items); err == nil {
			t.Errorf("%s：应当失败", label)
		}
	}
}
