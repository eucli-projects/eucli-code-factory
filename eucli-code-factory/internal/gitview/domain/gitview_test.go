package domain

import "testing"

func TestFileQueryValidate(t *testing.T) {
	commit := "0123456789abcdef0123456789abcdef01234567"
	ok := []FileQuery{
		{Side: SideCommit, Commit: commit, Path: "a/b.go"},
		{Side: SideCommit, Commit: commit, Path: "new.go", OldPath: "old.go"},
		{Side: SideStaged, Target: "main", Path: "a.go"},
		{Side: SideUnstaged, Target: "012-x/y", Path: "a.go"},
	}
	for _, q := range ok {
		if err := q.Validate(); err != nil {
			t.Errorf("%+v 应合法：%v", q, err)
		}
	}
	bad := []FileQuery{
		{Side: "other", Target: "main", Path: "a.go"},
		{Side: SideCommit, Path: "a.go"},
		{Side: SideCommit, Commit: "abc", Path: "a.go"},
		{Side: SideCommit, Commit: commit, Target: "main", Path: "a.go"},
		{Side: SideStaged, Path: "a.go"},
		{Side: SideUnstaged, Target: "main", Commit: commit, Path: "a.go"},
		{Side: SideStaged, Target: "main", Path: ""},
		{Side: SideStaged, Target: "main", Path: "../x"},
		{Side: SideStaged, Target: "main", Path: "/abs"},
		{Side: SideStaged, Target: "main", Path: `a\b`},
		{Side: SideStaged, Target: "main", Path: "C:/x"},
		{Side: SideStaged, Target: "main", Path: "a//b"},
		{Side: SideStaged, Target: "main", Path: "a.go", OldPath: "./b"},
	}
	for _, q := range bad {
		if err := q.Validate(); err == nil {
			t.Errorf("%+v 应被拒绝", q)
		}
	}
}

func TestLogWindow(t *testing.T) {
	if s, l, err := LogWindow(0, 0); err != nil || s != 0 || l != DefaultLogLimit {
		t.Fatalf("缺省值不对：%d %d %v", s, l, err)
	}
	if _, _, err := LogWindow(-1, 10); err == nil {
		t.Fatal("负 skip 应被拒绝")
	}
	if _, _, err := LogWindow(0, MaxLogLimit+1); err == nil {
		t.Fatal("超限 limit 应被拒绝")
	}
}

func TestTips(t *testing.T) {
	targets := []Target{
		{Name: "main", Main: true, Head: "h1"},
		{Name: "001-a/b", Head: "h2"},
		{Name: "001-a/c", Head: "h1"},
		{Name: "001-a/d", Problem: "工作树不存在"},
	}
	all, err := Tips(targets, "")
	if err != nil || len(all) != 2 || all[0] != "h1" || all[1] != "h2" {
		t.Fatalf("全部起点应去重并保持顺序：%v %v", all, err)
	}
	one, err := Tips(targets, "001-a/b")
	if err != nil || len(one) != 1 || one[0] != "h2" {
		t.Fatalf("指定目标的起点不对：%v %v", one, err)
	}
	if _, err := Tips(targets, "001-a/d"); err == nil {
		t.Fatal("读不到 HEAD 的目标应报错")
	}
	if _, err := Tips(targets, "missing"); err == nil {
		t.Fatal("不存在的目标应报错")
	}
	if _, err := Tips([]Target{{Name: "main", Main: true}}, ""); err == nil {
		t.Fatal("全部读不到 HEAD 时应报错")
	}
	if m, err := Main(targets); err != nil || m.Name != "main" {
		t.Fatalf("应找到主分支：%v %v", m, err)
	}
}
