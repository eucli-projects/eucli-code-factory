package domain

import (
	"reflect"
	"strings"
	"testing"
)

func mustName(t *testing.T, s string) Name {
	t.Helper()
	n, err := ParseName(s)
	if err != nil {
		t.Fatalf("ParseName(%q) 失败：%v", s, err)
	}
	return n
}

func TestParseName(t *testing.T) {
	n := mustName(t, "012-sync-engine/storage")
	if n.String() != "012-sync-engine/storage" || n.Task() != "012-sync-engine" ||
		n.TaskNumber() != "012" || n.Topic() != "storage" {
		t.Fatalf("解析结果不对：%+v", n)
	}
	if n.Instance() != "012-storage" {
		t.Errorf("实例身份 = %s", n.Instance())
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

func TestParseInstance(t *testing.T) {
	for _, ok := range []string{"main", "012-storage", "a1-b2-c3"} {
		if _, err := ParseInstance(ok); err != nil {
			t.Errorf("ParseInstance(%q) 应成功：%v", ok, err)
		}
	}
	for _, bad := range []string{"", "Main", "a--b", "-a", "a-", "a_b", strings.Repeat("a", maxInstanceLen+1)} {
		if _, err := ParseInstance(bad); err == nil {
			t.Errorf("ParseInstance(%q) 应当失败", bad)
		}
	}
}

func TestValidateCommit(t *testing.T) {
	for _, ok := range []string{strings.Repeat("a", 40), strings.Repeat("0", 64)} {
		if err := ValidateCommit(ok); err != nil {
			t.Errorf("ValidateCommit(%q) 应成功：%v", ok, err)
		}
	}
	for _, bad := range []string{"", "abc", strings.Repeat("A", 40), strings.Repeat("a", 41)} {
		if err := ValidateCommit(bad); err == nil {
			t.Errorf("ValidateCommit(%q) 应当失败", bad)
		}
	}
}

func TestOpenRetireAndNames(t *testing.T) {
	r := NewRegistry()
	b := mustName(t, "015-dark-mode/ui")
	a := mustName(t, "012-sync-engine/storage")
	for _, n := range []Name{b, a} {
		if err := r.Open(n); err != nil {
			t.Fatal(err)
		}
	}
	names := r.Names()
	if len(names) != 2 || names[0].String() != a.String() || names[1].String() != b.String() {
		t.Fatalf("Names 应按名称排列：%v", names)
	}
	if !r.Has(a) {
		t.Fatal("Has 应报告已登记")
	}
	if err := r.Retire(a); err != nil {
		t.Fatal(err)
	}
	if r.Has(a) {
		t.Fatal("退役后不应再登记")
	}
	if err := r.Retire(a); err == nil {
		t.Error("重复退役应当失败")
	}
}

func TestOpenRejectsDuplicatesAndInstanceConflicts(t *testing.T) {
	r := NewRegistry()
	if err := r.Open(mustName(t, "012-a/x")); err != nil {
		t.Fatal(err)
	}
	if err := r.Open(mustName(t, "012-a/x")); err == nil {
		t.Error("重复登记应当失败")
	}
	if err := r.Open(mustName(t, "012-b/x")); err == nil || !strings.Contains(err.Error(), "012-x") {
		t.Errorf("实例身份冲突应当失败，实际：%v", err)
	}
}

func TestStateRoundTrip(t *testing.T) {
	r := NewRegistry()
	for _, s := range []string{"015-dark-mode/ui", "012-sync-engine/storage"} {
		if err := r.Open(mustName(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	restored, err := RestoreRegistry(r.State())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.State(), r.State()) {
		t.Fatalf("恢复后的状态不一致：\n%+v\n%+v", restored.State(), r.State())
	}
	if got := NewRegistry().State().Branches; got == nil || len(got) != 0 {
		t.Fatalf("空登记表的分支列表应为空切片：%v", got)
	}
}

func TestRestoreRejectsCorruption(t *testing.T) {
	cases := map[string]RegistryState{
		"分支名不合法": {Branches: []string{"bad"}},
		"分支重复":   {Branches: []string{"012-a/x", "012-a/x"}},
		"实例身份冲突": {Branches: []string{"012-a/x", "012-b/x"}},
	}
	for label, s := range cases {
		if _, err := RestoreRegistry(s); err == nil {
			t.Errorf("%s：应当失败", label)
		}
	}
}
