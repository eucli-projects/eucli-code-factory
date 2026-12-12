package domain

import (
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var propOwners = []Owner{
	{Space: "0123456789abcdef", Branch: "001-a/alpha"},
	{Space: "0123456789abcdef", Branch: "001-a/beta"},
	{Space: "fedcba9876543210", Branch: "001-a/alpha"},
	{Space: "fedcba9876543210", Branch: "003-b/gamma"},
}

var propPortNames = []string{"api", "web", "db", "中文", "a/b", "x y", "🙂", "PORT"}

func randomPortNames(r *rand.Rand) []string {
	n := r.Intn(5)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, propPortNames[r.Intn(len(propPortNames))])
	}
	sort.Strings(out)
	return out
}

func allPortsUsable(int) bool { return true }

// assertTableInvariants 检查分配表始终满足全局唯一与所有者内端口名唯一。
func assertTableInvariants(t *testing.T, tb *Table) {
	t.Helper()
	ports := map[int]Allocation{}
	names := map[Owner]map[string]bool{}
	for _, a := range tb.State() {
		if a.Port < 1 || a.Port > maxPort {
			t.Fatalf("分配表出现超出范围的端口：%+v", a)
		}
		if prev, ok := ports[a.Port]; ok {
			t.Fatalf("端口 %d 同时分配给 %s 与 %s", a.Port, prev.Owner, a.Owner)
		}
		ports[a.Port] = a
		if names[a.Owner] == nil {
			names[a.Owner] = map[string]bool{}
		}
		if names[a.Owner][a.Name] {
			t.Fatalf("%s 的端口名 %s 重复", a.Owner, a.Name)
		}
		names[a.Owner][a.Name] = true
	}
	if _, err := RestoreTable(tb.State()); err != nil {
		t.Fatalf("每次成功操作后分配表都应能通过恢复校验：%v", err)
	}
}

func TestPropertyEnsureAllocationInvariants(t *testing.T) {
	r := newPropertyRand()
	tb := NewTable()
	for step := 0; step < 400; step++ {
		owner := propOwners[r.Intn(len(propOwners))]
		names := randomPortNames(r)
		width := r.Intn(8) + 1
		from := 20000 + r.Intn(20)
		rg := Range{From: from, To: from + width}
		usable := func(port int) bool { return port%7 != 0 }

		before := append([]Allocation(nil), tb.State()...)
		beforeOwned := tb.Of(owner)
		others := map[Owner]map[string]int{}
		for _, other := range propOwners {
			if other != owner {
				others[other] = tb.Of(other)
			}
		}
		got, err := tb.Ensure(owner, names, rg, usable)
		if err != nil {
			if !reflect.DeepEqual(tb.State(), before) {
				t.Fatalf("Ensure 失败时分配表不得改写：%v", err)
			}
			continue
		}
		want := map[string]bool{}
		for _, name := range names {
			want[name] = true
		}
		if len(got) != len(want) {
			t.Fatalf("Ensure 返回的端口数 %d 与请求的端口名数 %d 不一致", len(got), len(want))
		}
		for name, port := range got {
			if !want[name] {
				t.Fatalf("Ensure 返回了未请求的端口名 %q", name)
			}
			// 保留的端口可以落在本次范围之外；只有新分配的端口必须来自范围内。
			kept := beforeOwned[name] == port && usable(port)
			if !kept && (port < rg.From || port > rg.To) {
				t.Fatalf("新分配的端口 %s=%d 超出范围 %d-%d", name, port, rg.From, rg.To)
			}
			if !usable(port) {
				t.Fatalf("端口 %s=%d 不满足 usable", name, port)
			}
		}
		if of := tb.Of(owner); !reflect.DeepEqual(of, got) {
			t.Fatalf("Of(%s) = %v，应与 Ensure 结果 %v 一致", owner, of, got)
		}
		for other, ports := range others {
			if after := tb.Of(other); !reflect.DeepEqual(after, ports) {
				t.Fatalf("Ensure 了 %s，却改动了 %s 的端口：%v → %v", owner, other, ports, after)
			}
		}
		assertTableInvariants(t, tb)

		// 同一请求连续执行应当幂等：端口不变、分配表不变。
		snapshot := append([]Allocation(nil), tb.State()...)
		again, err := tb.Ensure(owner, names, rg, usable)
		if err != nil {
			t.Fatalf("同一请求再次 Ensure 不应失败：%v", err)
		}
		if !reflect.DeepEqual(again, got) || !reflect.DeepEqual(tb.State(), snapshot) {
			t.Fatalf("Ensure 应幂等：%v → %v，表 %v → %v", got, again, snapshot, tb.State())
		}
	}
}

func TestPropertyEnsureRejectsEmptyNameAndBadRange(t *testing.T) {
	tb := NewTable()
	if _, err := tb.Ensure(propOwners[0], []string{"api"}, Range{From: 80, To: 90}, allPortsUsable); err == nil {
		t.Fatal("低于 1024 的端口范围应当被拒绝")
	}
	if _, err := tb.Ensure(propOwners[0], []string{"api", ""}, DefaultRange(), allPortsUsable); err == nil {
		t.Fatal("空端口名应当被拒绝")
	}
	if len(tb.State()) != 0 {
		t.Fatalf("失败时分配表应保持为空：%v", tb.State())
	}
}

func TestPropertyReleaseOnlyAffectsOwner(t *testing.T) {
	r := newPropertyRand()
	tb := NewTable()
	owners := append([]Owner(nil), propOwners...)
	for _, owner := range owners {
		if _, err := tb.Ensure(owner, []string{"api", "web"}, Range{From: 20000, To: 20020}, allPortsUsable); err != nil {
			t.Fatalf("准备数据失败：%v", err)
		}
	}
	r.Shuffle(len(owners), func(i, j int) { owners[i], owners[j] = owners[j], owners[i] })
	for _, owner := range owners {
		before := tb.Of(owner)
		others := map[Owner]map[string]int{}
		for _, other := range owners {
			if other != owner {
				others[other] = tb.Of(other)
			}
		}
		released := tb.Release(owner)
		if !reflect.DeepEqual(released, before) {
			t.Fatalf("Release(%s) = %v，应为 %v", owner, released, before)
		}
		if len(tb.Of(owner)) != 0 {
			t.Fatalf("Release 后 %s 仍有端口：%v", owner, tb.Of(owner))
		}
		for other, ports := range others {
			if !reflect.DeepEqual(tb.Of(other), ports) {
				t.Fatalf("Release(%s) 影响了 %s", owner, other)
			}
		}
		assertTableInvariants(t, tb)
	}
}

// FuzzPortEnsure 用任意端口名与任意范围驱动分配，确认成功时守住全部不变量、失败时表零改写。
func FuzzPortEnsure(f *testing.F) {
	f.Add([]byte("api\x00web"), 20000, 20010)
	f.Add([]byte("\x00\x00"), 1024, 65535)
	f.Add([]byte("中文\x00🙂"), 65535, 1024)
	f.Fuzz(func(t *testing.T, raw []byte, from, to int) {
		parts := strings.Split(string(raw), "\x00")
		if len(parts) > 8 {
			parts = parts[:8]
		}
		tb := NewTable()
		rg := Range{From: from, To: to}
		usable := func(port int) bool { return port%5 != 0 }
		got, err := tb.Ensure(propOwners[0], parts, rg, usable)
		if err != nil {
			if len(tb.State()) != 0 {
				t.Fatalf("首次 Ensure 失败后分配表应保持为空：%v", tb.State())
			}
			return
		}
		want := map[string]bool{}
		for _, name := range parts {
			want[name] = true
		}
		if len(got) != len(want) {
			t.Fatalf("返回端口数 %d 与唯一端口名数 %d 不一致：%v", len(got), len(want), got)
		}
		for name, port := range got {
			if port < rg.From || port > rg.To || !usable(port) {
				t.Fatalf("端口 %s=%d 不在可用范围 %d-%d 内", name, port, rg.From, rg.To)
			}
		}
		assertTableInvariants(t, tb)
		before := append([]Allocation(nil), tb.State()...)
		again, err := tb.Ensure(propOwners[0], parts, rg, usable)
		if err != nil || !reflect.DeepEqual(again, got) || !reflect.DeepEqual(tb.State(), before) {
			t.Fatalf("同一请求再次 Ensure 应幂等：%v / %v", err, again)
		}
	})
}
