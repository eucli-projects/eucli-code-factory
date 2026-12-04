package domain

import "testing"

func TestFileQueryValidate(t *testing.T) {
	commit := "0123456789abcdef0123456789abcdef01234567"
	ok := []FileQuery{
		{Scope: FileScope{Side: SideCommit, Commit: commit}, Path: "a/b.go"},
		{Scope: FileScope{Side: SideCommit, Commit: commit}, Path: "new.go", OldPath: "old.go"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "a.go"},
		{Scope: FileScope{Side: SideUnstaged, Target: "012-x/y"}, Path: "a.go"},
	}
	for _, q := range ok {
		if err := q.Validate(); err != nil {
			t.Errorf("%+v 应合法：%v", q, err)
		}
	}
	bad := []FileQuery{
		{Scope: FileScope{Side: "other", Target: "main"}, Path: "a.go"},
		{Scope: FileScope{Side: SideCommit}, Path: "a.go"},
		{Scope: FileScope{Side: SideCommit, Commit: "abc"}, Path: "a.go"},
		{Scope: FileScope{Side: SideCommit, Commit: commit, Target: "main"}, Path: "a.go"},
		{Scope: FileScope{Side: SideStaged}, Path: "a.go"},
		{Scope: FileScope{Side: SideUnstaged, Target: "main", Commit: commit}, Path: "a.go"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: ""},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "../x"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "/abs"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: `a\b`},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "C:/x"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "a//b"},
		{Scope: FileScope{Side: SideStaged, Target: "main"}, Path: "a.go", OldPath: "./b"},
	}
	for _, q := range bad {
		if err := q.Validate(); err == nil {
			t.Errorf("%+v 应被拒绝", q)
		}
	}
}

func TestFilesQueryValidate(t *testing.T) {
	scope := FileScope{Side: SideStaged, Target: "main"}
	if err := (FilesQuery{Scope: scope, Items: []FileItem{{Path: "a.go"}, {Path: "b.go"}}}).Validate(); err != nil {
		t.Fatalf("正常批量应合法：%v", err)
	}
	// 空清单没有意义。
	if err := (FilesQuery{Scope: scope}).Validate(); err == nil {
		t.Fatal("空文件清单应被拒绝")
	}
	// 超过上限时拒绝：一次塞太多起不到分摊作用。
	many := make([]FileItem, MaxFilesPerBatch+1)
	for i := range many {
		many[i] = FileItem{Path: "f.go"}
	}
	if err := (FilesQuery{Scope: scope, Items: many}).Validate(); err == nil {
		t.Fatal("超过上限应被拒绝")
	}
	// 清单里任意一个路径不合法都拒绝，不让坏路径混进批里。
	if err := (FilesQuery{Scope: scope, Items: []FileItem{{Path: "../x"}}}).Validate(); err == nil {
		t.Fatal("清单里的越界路径应被拒绝")
	}
	if err := (FilesQuery{Scope: scope, Items: []FileItem{{Path: "a.go", OldPath: "./b"}}}).Validate(); err == nil {
		t.Fatal("清单里的非法旧路径应被拒绝")
	}
	// 范围参数同样要校验。
	if err := (FilesQuery{Scope: FileScope{Side: SideStaged}, Items: []FileItem{{Path: "a.go"}}}).Validate(); err == nil {
		t.Fatal("缺少 target 的范围应被拒绝")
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
