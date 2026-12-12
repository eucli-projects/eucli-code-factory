package domain

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var (
	propCommitA = strings.Repeat("a", 40)
	propCommitB = strings.Repeat("b", 40)
	propCommitC = strings.Repeat("c", 64)
	propBase    = time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
)

func propBranch(t *testing.T, raw string) branch.Name {
	t.Helper()
	name, err := branch.ParseName(raw)
	if err != nil {
		t.Fatalf("测试语料里的分支名应合法：%v", err)
	}
	return name
}

// assertBoardInvariants 检查 PR 账本在任意成功操作后仍然成立的硬约束。
func assertBoardInvariants(t *testing.T, b *Board) {
	t.Helper()
	state := b.State()
	if state.NextSeq < 1 {
		t.Fatalf("nextSeq 应不小于 1：%d", state.NextSeq)
	}
	ids := map[string]bool{}
	openBranches := map[string]string{}
	lastSeq := 0
	for _, item := range state.Items {
		id, seq, err := ParseID(item.ID)
		if err != nil || id != item.ID {
			t.Fatalf("PR 编号不合法：%q（%v）", item.ID, err)
		}
		if ids[id] {
			t.Fatalf("PR 编号重复：%s", id)
		}
		ids[id] = true
		if seq >= state.NextSeq {
			t.Fatalf("%s 的序号 %d 不小于 nextSeq %d", id, seq, state.NextSeq)
		}
		if seq <= lastSeq {
			t.Fatalf("PR 编号应严格单调递增：%s 出现在 %d 之后", id, lastSeq)
		}
		lastSeq = seq
		if item.Status == StatusOpen {
			if other, ok := openBranches[item.Branch]; ok {
				t.Fatalf("分支 %s 同时有两条 open 的 PR：%s 与 %s", item.Branch, other, id)
			}
			openBranches[item.Branch] = id
		}
		if item.Status == StatusOpen && item.ClosedAt != nil {
			t.Fatalf("open 的 %s 不应带关闭时间", id)
		}
		if item.Status != StatusOpen && item.ClosedAt == nil {
			t.Fatalf("%s 非 open 状态却缺少关闭时间", id)
		}
		if strings.TrimSpace(item.Title) != item.Title || strings.TrimSpace(item.Description) != item.Description {
			t.Fatalf("%s 的标题或描述未规范化：%q / %q", id, item.Title, item.Description)
		}
	}
	if _, err := RestoreBoard(state); err != nil {
		t.Fatalf("账本持久化形态应能恢复：%v", err)
	}
}

func TestPropertyBoardOperations(t *testing.T) {
	r := newPropertyRand()
	branchNames := []branch.Name{
		propBranch(t, "001-demo/alpha"),
		propBranch(t, "001-demo/beta"),
		propBranch(t, "002-other/gamma"),
	}
	titles := []string{"标题", "  标题  ", "中文🙂", "a", strings.Repeat("标题", MaxTitleRunes)}
	board := NewBoard()
	now := propBase
	for step := 0; step < 400; step++ {
		now = now.Add(time.Minute)
		name := branchNames[r.Intn(len(branchNames))]
		before := board.State()
		switch r.Intn(5) {
		case 0, 1:
			title := titles[r.Intn(len(titles))]
			created, err := board.Create(name, propCommitA, title, "描述", now)
			if err != nil {
				if !reflect.DeepEqual(board.State(), before) {
					t.Fatalf("Create 失败后账本不得改写：%v", err)
				}
				break
			}
			if created.Status != StatusOpen || !strings.HasPrefix(created.ID, "pr-") {
				t.Fatalf("新建 PR 应为 open 且带编号：%+v", created)
			}
			if want := FormatID(before.NextSeq); created.ID != want {
				t.Fatalf("新编号 = %s，应为 %s", created.ID, want)
			}
			if board.State().NextSeq != before.NextSeq+1 {
				t.Fatalf("nextSeq 应加一：%d → %d", before.NextSeq, board.State().NextSeq)
			}
		case 2:
			selector := selectorOf(board, r)
			status := []Status{StatusClosed, StatusMerged, StatusOpen}[r.Intn(3)]
			updated, err := board.Update(selector, UpdateInput{Status: &status}, now)
			if err != nil {
				if !reflect.DeepEqual(board.State(), before) {
					t.Fatalf("Update 失败后账本不得改写：%v", err)
				}
				break
			}
			if updated.Status != status {
				t.Fatalf("状态更新失败：%s 应为 %s", updated.ID, status)
			}
			if status != StatusOpen && updated.ClosedAt == nil {
				t.Fatalf("%s 关闭/合并后应记录关闭时间", updated.ID)
			}
		case 3:
			selector := selectorOf(board, r)
			title := titles[r.Intn(len(titles))]
			if _, err := board.Update(selector, UpdateInput{Title: &title}, now); err != nil {
				if !reflect.DeepEqual(board.State(), before) {
					t.Fatalf("Update 失败后账本不得改写：%v", err)
				}
			}
		default:
			selector := selectorOf(board, r)
			commit := []string{propCommitA, propCommitB, propCommitC, "short", strings.ToUpper(propCommitA)}[r.Intn(5)]
			if _, err := board.Update(selector, UpdateInput{Commit: &commit}, now); err != nil {
				if !reflect.DeepEqual(board.State(), before) {
					t.Fatalf("Update 失败后账本不得改写：%v", err)
				}
			}
		}
		assertBoardInvariants(t, board)
		merged := mergedPR(board)
		if merged != nil {
			for _, in := range []UpdateInput{
				{Title: stringPtr("新标题")},
				{Description: stringPtr("新描述")},
				{Commit: stringPtr(propCommitB)},
				{Note: stringPtr("备注")},
				{Status: statusPtr(StatusOpen)},
				{Status: statusPtr(StatusClosed)},
			} {
				if updated, err := board.Update(merged.ID, in, now); err == nil {
					t.Fatalf("merged 是终态，%s 不应还能更新：%+v", updated.ID, in)
				}
			}
		}
	}
}

func selectorOf(b *Board, r *rand.Rand) string {
	state := b.State()
	if len(state.Items) == 0 || r.Intn(4) == 0 {
		return "pr-999"
	}
	return state.Items[r.Intn(len(state.Items))].ID
}

func mergedPR(b *Board) *PR {
	for _, item := range b.State().Items {
		if item.Status == StatusMerged {
			copied := item
			return &copied
		}
	}
	return nil
}

func stringPtr(s string) *string { return &s }
func statusPtr(s Status) *Status { return &s }

func TestPropertyListFiltersAndOrdering(t *testing.T) {
	r := newPropertyRand()
	branchNames := []branch.Name{
		propBranch(t, "001-demo/alpha"),
		propBranch(t, "001-demo/beta"),
	}
	board := NewBoard()
	now := propBase
	for i := 0; i < 30; i++ {
		name := branchNames[i%len(branchNames)]
		pr, err := board.Create(name, propCommitA, "标题", "描述", now)
		if err != nil {
			// 同一分支已有 open 的 PR 时先关掉再建。
			status := StatusClosed
			if _, err := board.Update(name.String(), UpdateInput{Status: &status}, now); err != nil {
				t.Fatalf("关闭 PR 失败：%v", err)
			}
			pr, err = board.Create(name, propCommitA, "标题", "描述", now)
			if err != nil {
				t.Fatalf("Create 失败：%v", err)
			}
		}
		switch r.Intn(3) {
		case 0:
			status := StatusClosed
			_, _ = board.Update(pr.ID, UpdateInput{Status: &status}, now)
		case 1:
			status := StatusMerged
			_, _ = board.Update(pr.ID, UpdateInput{Status: &status}, now)
		}
		now = now.Add(time.Minute)
	}
	all, err := board.List(Filter{Status: "all"})
	if err != nil {
		t.Fatal(err)
	}
	lastSeq := 0
	first := true
	for _, item := range all {
		_, seq, err := ParseID(item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !first && seq >= lastSeq {
			t.Fatalf("列表应按编号倒序：%s 出现在 %d 之后", item.ID, lastSeq)
		}
		lastSeq = seq
		first = false
	}
	for _, status := range []string{"open", "merged", "closed"} {
		list, err := board.List(Filter{Status: status})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range list {
			if string(item.Status) != status {
				t.Fatalf("筛选 %s 时混入了 %s", status, item.Status)
			}
		}
	}
	if _, err := board.List(Filter{Status: "bogus"}); err == nil {
		t.Fatal("非法状态筛选应当失败")
	}
	if _, err := board.List(Filter{Status: "all", Branch: "999-nope/none"}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyRestoreRejectsBrokenState(t *testing.T) {
	r := newPropertyRand()
	branchNames := []branch.Name{
		propBranch(t, "001-demo/alpha"),
		propBranch(t, "001-demo/beta"),
	}
	board := NewBoard()
	now := propBase
	for i := 0; i < 10; i++ {
		if _, err := board.Create(branchNames[i%len(branchNames)], propCommitA, "标题", "描述", now); err != nil {
			status := StatusClosed
			if _, err := board.Update(branchNames[i%len(branchNames)].String(), UpdateInput{Status: &status}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := board.Create(branchNames[i%len(branchNames)], propCommitA, "标题", "描述", now); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(time.Minute)
	}
	valid := board.State()
	if _, err := RestoreBoard(valid); err != nil {
		t.Fatalf("合法账本应能恢复：%v", err)
	}
	for i := 0; i < 200; i++ {
		broken := BoardState{NextSeq: valid.NextSeq, Items: append([]PR(nil), valid.Items...)}
		if len(broken.Items) == 0 {
			continue
		}
		target := r.Intn(len(broken.Items))
		switch r.Intn(6) {
		case 0:
			broken.NextSeq = 0
		case 1:
			broken.Items[target].ID = "pr-000"
		case 2:
			broken.Items[target].Branch = "../bad"
		case 3:
			broken.Items[target].Commit = "short"
		case 4:
			broken.Items[target].Title = "   "
		default:
			broken.Items[target].CreatedAt = time.Time{}
		}
		if _, err := RestoreBoard(broken); err == nil {
			t.Fatalf("损坏的账本应被拒绝：%+v", broken.Items[target])
		}
	}
}

// FuzzPRStateTransition 用任意字节序列驱动状态机，确认状态流转永不越界。
func FuzzPRStateTransition(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 0, 1, 2})
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{255, 128, 64, 32, 16, 8})
	f.Fuzz(func(t *testing.T, raw []byte) {
		board := NewBoard()
		name, err := branch.ParseName("001-demo/alpha")
		if err != nil {
			t.Fatal(err)
		}
		now := propBase
		limit := len(raw)
		if limit > 256 {
			limit = 256
		}
		for i := 0; i < limit; i++ {
			now = now.Add(time.Second)
			value := int(raw[i])
			selector := FormatID(1 + value%5)
			var updateErr error
			switch value % 6 {
			case 0:
				_, updateErr = board.Create(name, propCommitA, "标题", "描述", now)
			case 1:
				status := StatusClosed
				_, updateErr = board.Update(selector, UpdateInput{Status: &status}, now)
			case 2:
				status := StatusMerged
				_, updateErr = board.Update(selector, UpdateInput{Status: &status}, now)
			case 3:
				status := StatusOpen
				_, updateErr = board.Update(selector, UpdateInput{Status: &status}, now)
			case 4:
				title := "改过的标题🙂"
				_, updateErr = board.Update(selector, UpdateInput{Title: &title}, now)
			default:
				note := "备注"
				_, updateErr = board.Update(selector, UpdateInput{Note: &note}, now)
			}
			_ = updateErr
			assertBoardInvariants(t, board)
		}
	})
}
