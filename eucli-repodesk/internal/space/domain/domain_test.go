package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestIDAndKind(t *testing.T) {
	id := NewID([IDBytes]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef})
	if id != "0123456789abcdef" {
		t.Fatalf("NewID = %q", id)
	}
	if got, err := ParseID(id.String()); err != nil || got != id {
		t.Fatalf("ParseID 失败：%q, %v", got, err)
	}
	for _, bad := range []string{"", "0123", "0123456789ABCDEF", "0123456789abcdeg", "0123456789abcdef0"} {
		if _, err := ParseID(bad); err == nil {
			t.Fatalf("非法 ID %q 应当被拒绝", bad)
		}
	}
	if err := KindRepo.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := KindMultiRepo.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := KindFolder.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := Kind("other").Validate(); err == nil {
		t.Fatal("未知 Kind 应当被拒绝")
	}
	if KindFromRepoCount(0) != KindFolder || KindFromRepoCount(1) != KindRepo || KindFromRepoCount(2) != KindMultiRepo {
		t.Fatal("KindFromRepoCount 映射错误")
	}

	repos := []DiscoveredRepo{
		{ID: "app", Name: "app", Root: "/ws/app"},
		{ID: "docs", Name: "docs", Root: "/ws/docs"},
	}
	if got, err := ResolveRepo(repos, ""); err != nil || got.ID != "app" {
		t.Fatalf("空 repoID 应返回首个仓库：%+v, %v", got, err)
	}
	if got, err := ResolveRepo(repos, "docs"); err != nil || got.Root != "/ws/docs" {
		t.Fatalf("精确匹配 repoID 失败：%+v, %v", got, err)
	}
	if _, err := ResolveRepo(repos, "missing"); err == nil || !strings.Contains(err.Error(), "app") {
		t.Fatalf("不存在的 repoID 应返回可读错误：%v", err)
	}
	if _, err := ResolveRepo(nil, ""); err == nil {
		t.Fatal("空仓库列表应报错")
	}
}

func TestBuildTargetsOrderingAndDetachedAndMissing(t *testing.T) {
	shaMain := strings.Repeat("a", 40)
	shaFeat := strings.Repeat("b", 40)
	shaDet := strings.Repeat("c", 40)
	shaLocal := strings.Repeat("d", 40)

	worktrees := []WorktreeInfo{
		{Path: "/ws/worktrees/feat-b", Branch: "feat/b", Head: shaFeat, Exists: true},
		{Path: "/ws/repo", Main: true, Branch: "main", Head: shaMain, Exists: true},
		{Path: "/ws/worktrees/det-1", Detached: true, Head: shaDet, Exists: true},
		{Path: "/ws/worktrees/det-2", Detached: true, Head: shaDet, Exists: true},
		{Path: "/ws/worktrees/gone", Branch: "fix/gone", Head: shaFeat, Exists: false},
	}
	locals := map[string]string{
		"main":    shaMain,
		"feat/b":  shaFeat,
		"fix/a":   shaLocal,
		"release": shaLocal,
	}

	mainBranch, mainCommit, targets, problems := BuildTargets("/ws/repo/.git", worktrees, locals)
	if mainBranch != "main" || mainCommit != shaMain {
		t.Fatalf("主分支不对：%q %q", mainBranch, mainCommit)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "gone") {
		t.Fatalf("problems 不对：%v", problems)
	}

	gotNames := make([]string, len(targets))
	for i, tgt := range targets {
		gotNames[i] = tgt.Name
	}
	wantNames := []string{
		"main",
		"detached@ccccccc",
		"detached@ccccccc (det-2)",
		"feat/b",
		"fix/gone",
		"fix/a",
		"release",
	}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("目标顺序不对：\ngot  = %v\nwant = %v", gotNames, wantNames)
	}
	if !targets[0].Main || !targets[0].CheckedOut {
		t.Fatalf("首项必须是已检出的主工作树：%+v", targets[0])
	}
	// 缺失工作树不能暴露有效 Head，且应带 Problem。
	if targets[4].Head != "" || targets[4].Problem == "" {
		t.Fatalf("缺失工作树应清空 Head 并说明原因：%+v", targets[4])
	}
	// 未检出的本地分支应 CheckedOut=false、Worktree=""、保留 Head。
	if targets[5].CheckedOut || targets[5].Worktree != "" || targets[5].Head != shaLocal {
		t.Fatalf("未检出本地分支属性不对：%+v", targets[5])
	}
}
