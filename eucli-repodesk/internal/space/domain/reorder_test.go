package domain

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestReorderExactPermutation(t *testing.T) {
	a, b, c := ID("0000000000000001"), ID("0000000000000002"), ID("0000000000000003")
	current := []Registration{
		{ID: a, Root: "/a"},
		{ID: b, Root: "/b"},
		{ID: c, Root: "/c"},
	}
	got, err := Reorder(current, []ID{c, a, b})
	if err != nil {
		t.Fatalf("合法重排不应报错：%v", err)
	}
	want := []ID{c, a, b}
	if len(got) != len(want) {
		t.Fatalf("长度不对：got=%d want=%d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("第 %d 项不对：got=%s want=%s", i, got[i].ID, want[i])
		}
	}
}

func TestReorderAppendsConcurrentAdditions(t *testing.T) {
	a, b, c, d := ID("0000000000000001"), ID("0000000000000002"), ID("0000000000000003"), ID("0000000000000004")
	current := []Registration{
		{ID: a, Root: "/a"},
		{ID: b, Root: "/b"},
		{ID: c, Root: "/c"},
		{ID: d, Root: "/d"},
	}
	got, err := Reorder(current, []ID{c, a})
	if err != nil {
		t.Fatalf("子集重排应保留并发新增条目：%v", err)
	}
	want := []ID{c, a, b, d}
	if len(got) != len(want) {
		t.Fatalf("长度不对：got=%v", got)
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("第 %d 项不对：got=%s want=%s", i, got[i].ID, want[i])
		}
	}
}

func TestReorderRejectsDuplicatesAndUnknowns(t *testing.T) {
	a, b, unknown := ID("0000000000000001"), ID("0000000000000002"), ID("0000000000000099")
	current := []Registration{{ID: a, Root: "/a"}, {ID: b, Root: "/b"}}

	if _, err := Reorder(current, []ID{a, a}); err == nil {
		t.Fatal("重复 ID 必须被拒绝")
	}
	if _, err := Reorder(current, []ID{a, unknown}); err == nil {
		t.Fatal("未登记的 ID 必须被拒绝")
	}
}

func TestPropertyReorderPreservesExactSet(t *testing.T) {
	rng := rand.New(rand.NewSource(20261229))
	for trial := 0; trial < 200; trial++ {
		n := rng.Intn(12)
		current := make([]Registration, n)
		ids := make([]ID, n)
		for i := 0; i < n; i++ {
			id := ID(fmt.Sprintf("%016x", i+1))
			current[i] = Registration{ID: id, Root: fmt.Sprintf("/repo-%d", i)}
			ids[i] = id
		}
		rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		got, err := Reorder(current, ids)
		if err != nil {
			t.Fatalf("trial %d 意外失败：%v", trial, err)
		}
		if len(got) != n {
			t.Fatalf("trial %d 数量漂移：got=%d want=%d", trial, len(got), n)
		}
		for i := range ids {
			if got[i].ID != ids[i] {
				t.Fatalf("trial %d 位置 %d 顺序不符：got=%s want=%s", trial, i, got[i].ID, ids[i])
			}
		}
	}
}
