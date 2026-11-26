package domain

import (
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

var now = time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)

func commit(c byte) string { return strings.Repeat(string(c), 40) }

func mustBranch(t *testing.T, s string) branch.Name {
	t.Helper()
	n, err := branch.ParseName(s)
	if err != nil {
		t.Fatalf("ParseName(%q) 失败：%v", s, err)
	}
	return n
}

func mustCreate(t *testing.T, b *Board, name, title string) PR {
	t.Helper()
	item, err := b.Create(mustBranch(t, name), commit('a'), title, "改动说明", now)
	if err != nil {
		t.Fatalf("Create(%s) 失败：%v", name, err)
	}
	return item
}

func pointer[T any](v T) *T { return &v }

func TestParseAndFormatID(t *testing.T) {
	for _, tc := range []struct {
		raw string
		id  string
		seq int
	}{
		{"pr-001", "pr-001", 1},
		{" PR-042 ", "pr-042", 42},
		{"pr-1000", "pr-1000", 1000},
	} {
		id, seq, err := ParseID(tc.raw)
		if err != nil {
			t.Fatalf("ParseID(%q) 失败：%v", tc.raw, err)
		}
		if id != tc.id || seq != tc.seq {
			t.Errorf("ParseID(%q) = (%q, %d)，期望 (%q, %d)", tc.raw, id, seq, tc.id, tc.seq)
		}
	}
	for _, bad := range []string{"", "pr-", "pr-01", "pr-000", "pr-abc", "pr-001x", "001", "pr 001"} {
		if _, _, err := ParseID(bad); err == nil {
			t.Errorf("ParseID(%q) 应当失败", bad)
		}
	}
	if got := FormatID(7); got != "pr-007" {
		t.Errorf("FormatID(7) = %q", got)
	}
	if got := FormatID(1000); got != "pr-1000" {
		t.Errorf("FormatID(1000) = %q", got)
	}
}

func TestValidateFields(t *testing.T) {
	title, err := ValidateTitle("  标题  ")
	if err != nil || title != "标题" {
		t.Fatalf("ValidateTitle 结果异常：(%q, %v)", title, err)
	}
	if _, err := ValidateTitle("   "); err == nil || !strings.Contains(err.Error(), "不能为空") {
		t.Fatalf("空标题应报错：%v", err)
	}
	if _, err := ValidateTitle(strings.Repeat("标", MaxTitleRunes+1)); err == nil ||
		!strings.Contains(err.Error(), "最多 200 个字符") {
		t.Fatalf("超长标题应报错：%v", err)
	}
	if _, err := ValidateTitle(strings.Repeat("标", MaxTitleRunes)); err != nil {
		t.Fatalf("边界标题应通过：%v", err)
	}

	description, err := ValidateDescription("  正文  ")
	if err != nil || description != "正文" {
		t.Fatalf("ValidateDescription 结果异常：(%q, %v)", description, err)
	}
	if _, err := ValidateDescription(" "); err == nil {
		t.Fatal("空描述应报错")
	}
	if _, err := ValidateDescription(strings.Repeat("述", MaxDescriptionRunes+1)); err == nil {
		t.Fatal("超长描述应报错")
	}

	note, err := ValidateNote("   ")
	if err != nil || note != "" {
		t.Fatalf("空备注应通过并规范化：(%q, %v)", note, err)
	}
	if _, err := ValidateNote(strings.Repeat("注", MaxNoteRunes+1)); err == nil ||
		!strings.Contains(err.Error(), "最多 2000 个字符") {
		t.Fatalf("超长备注应报错：%v", err)
	}
}

func TestParseStatusAndFilter(t *testing.T) {
	for _, raw := range []string{"open", "MERGED", " closed "} {
		if _, err := ParseStatus(raw); err != nil {
			t.Fatalf("ParseStatus(%q) 意外失败：%v", raw, err)
		}
	}
	if _, err := ParseStatus("draft"); err == nil {
		t.Fatal("非法状态应报错")
	}

	for _, raw := range []string{"", "open", "merged", "closed", "all"} {
		if _, err := ParseStatusFilter(raw); err != nil {
			t.Fatalf("ParseStatusFilter(%q) 意外失败：%v", raw, err)
		}
	}
	if got, _ := ParseStatusFilter(""); got != "open" {
		t.Fatalf("空筛选应为 open，实际 %q", got)
	}
	if _, err := ParseStatusFilter("draft"); err == nil {
		t.Fatal("非法筛选应报错")
	}
}

func TestCreateAssignsIDsAndRejectsDuplicateOpen(t *testing.T) {
	b := NewBoard()
	first := mustCreate(t, b, "012-sync-engine/storage", "存储重构")
	if first.ID != "pr-001" || first.Status != StatusOpen || first.Commit != commit('a') {
		t.Fatalf("首条 PR 不对：%+v", first)
	}
	if !first.CreatedAt.Equal(now) || !first.UpdatedAt.Equal(now) || first.ClosedAt != nil {
		t.Fatalf("首条 PR 的时间不对：%+v", first)
	}
	second := mustCreate(t, b, "012-sync-engine/export", "导出")
	if second.ID != "pr-002" {
		t.Fatalf("第二条 PR 编号 = %s", second.ID)
	}
	_, err := b.Create(mustBranch(t, "012-sync-engine/storage"), commit('b'), "再来一次", "描述", now)
	if err == nil || !strings.Contains(err.Error(), "pr-001") || !strings.Contains(err.Error(), "pr update") {
		t.Fatalf("同分支重复 open 应报错并指出已有编号：%v", err)
	}
}

func TestCreateValidatesArguments(t *testing.T) {
	b := NewBoard()
	name := mustBranch(t, "012-a/x")
	for _, tc := range []struct {
		commit      string
		title       string
		description string
	}{
		{"short", "标题", "描述"},
		{commit('a'), " ", "描述"},
		{commit('a'), "标题", " "},
	} {
		if _, err := b.Create(name, tc.commit, tc.title, tc.description, now); err == nil {
			t.Errorf("非法参数应报错：%+v", tc)
		}
	}
	if got := b.State().NextSeq; got != 1 {
		t.Fatalf("创建失败不应消耗编号，nextSeq = %d", got)
	}
}

func TestFindByIDAndBranch(t *testing.T) {
	b := NewBoard()
	first := mustCreate(t, b, "012-a/x", "第一版")
	if _, err := b.Update(first.ID, UpdateInput{Status: pointer(StatusClosed)}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	second := mustCreate(t, b, "012-a/x", "第二版")

	found, err := b.Find("PR-001")
	if err != nil || found.ID != "pr-001" {
		t.Fatalf("按编号查找失败：%+v %v", found, err)
	}
	found, err = b.Find("012-a/x")
	if err != nil || found.ID != second.ID {
		t.Fatalf("有 open 时应按分支返回 open 的 PR：%+v %v", found, err)
	}
	if _, err := b.Update(second.ID, UpdateInput{Status: pointer(StatusMerged)}, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	found, err = b.Find("012-a/x")
	if err != nil || found.ID != second.ID {
		t.Fatalf("无 open 时应返回最近一条 PR：%+v %v", found, err)
	}
	if _, err := b.Find("012-b/y"); err == nil {
		t.Fatal("不存在的分支应报错")
	}
	if _, err := b.Find("nonsense"); err == nil {
		t.Fatal("既非编号也非分支的选择器应报错")
	}
	if _, err := b.Find("pr-999"); err == nil {
		t.Fatal("不存在的编号应报错")
	}
}

func TestListFiltersAndOrdersDescending(t *testing.T) {
	b := NewBoard()
	a := mustCreate(t, b, "012-a/x", "一")
	bb := mustCreate(t, b, "012-a/y", "二")
	if _, err := b.Update(a.ID, UpdateInput{Status: pointer(StatusMerged)}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Update(bb.ID, UpdateInput{Status: pointer(StatusClosed)}, now); err != nil {
		t.Fatal(err)
	}
	c := mustCreate(t, b, "012-a/x", "三")

	open, err := b.List(Filter{})
	if err != nil || len(open) != 1 || open[0].ID != c.ID {
		t.Fatalf("默认筛选 open 失败：%v %+v", err, open)
	}
	all, err := b.List(Filter{Status: "all"})
	if err != nil || len(all) != 3 || all[0].ID != c.ID || all[1].ID != bb.ID || all[2].ID != a.ID {
		t.Fatalf("全部筛选应按编号倒序：%v %+v", err, all)
	}
	byBranch, err := b.List(Filter{Status: "all", Branch: "012-a/x"})
	if err != nil || len(byBranch) != 2 || byBranch[0].ID != c.ID || byBranch[1].ID != a.ID {
		t.Fatalf("按分支筛选失败：%v %+v", err, byBranch)
	}
	if _, err := b.List(Filter{Status: "draft"}); err == nil {
		t.Fatal("非法筛选应报错")
	}
}

func TestUpdateRequiresField(t *testing.T) {
	b := NewBoard()
	item := mustCreate(t, b, "012-a/x", "标题")
	if _, err := b.Update(item.ID, UpdateInput{}, now); err == nil ||
		!strings.Contains(err.Error(), "未指定任何要更新的字段") {
		t.Fatalf("空更新应报错：%v", err)
	}
}

func TestUpdateMergedIsTerminal(t *testing.T) {
	b := NewBoard()
	item := mustCreate(t, b, "012-a/x", "标题")
	merged, err := b.Update(item.ID, UpdateInput{Status: pointer(StatusMerged)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Status != StatusMerged || merged.ClosedAt == nil || !merged.ClosedAt.Equal(now) {
		t.Fatalf("合并结果不对：%+v", merged)
	}
	for _, in := range []UpdateInput{
		{Title: pointer("新标题")},
		{Note: pointer("备注")},
		{Commit: pointer(commit('c'))},
		{Status: pointer(StatusClosed)},
		{Status: pointer(StatusOpen)},
	} {
		if _, err := b.Update(item.ID, in, now); err == nil ||
			!strings.Contains(err.Error(), "已合并，不可再修改") {
			t.Fatalf("merged 后任何修改都应被拒绝：%v", err)
		}
	}
}

func TestUpdateStatusMatrix(t *testing.T) {
	b := NewBoard()
	item := mustCreate(t, b, "012-a/x", "标题")

	if _, err := b.Update(item.ID, UpdateInput{Status: pointer(StatusOpen)}, now); err == nil {
		t.Fatal("open 重复置为 open 应报错")
	}
	closed, err := b.Update(item.ID, UpdateInput{Status: pointer(StatusClosed), Note: pointer(" 暂缓 ")}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != StatusClosed || closed.Note != "暂缓" || closed.ClosedAt == nil {
		t.Fatalf("关闭结果不对：%+v", closed)
	}
	if _, err := b.Update(item.ID, UpdateInput{Status: pointer(StatusMerged)}, now); err == nil {
		t.Fatal("closed 直接合并应报错")
	}
	if _, err := b.Update(item.ID, UpdateInput{Title: pointer("新标题")}, now); err == nil {
		t.Fatal("closed 时改标题应报错")
	}

	reopened, err := b.Update(item.ID, UpdateInput{Status: pointer(StatusOpen)}, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != StatusOpen || reopened.ClosedAt != nil || reopened.Note != "暂缓" {
		t.Fatalf("重新打开应保留备注并清空关闭时间：%+v", reopened)
	}
}

func TestReopenRejectsWhenAnotherOpenExists(t *testing.T) {
	b := NewBoard()
	older := mustCreate(t, b, "012-a/x", "旧")
	if _, err := b.Update(older.ID, UpdateInput{Status: pointer(StatusClosed)}, now); err != nil {
		t.Fatal(err)
	}
	newer := mustCreate(t, b, "012-a/x", "新")
	if _, err := b.Update(older.ID, UpdateInput{Status: pointer(StatusOpen)}, now); err == nil ||
		!strings.Contains(err.Error(), newer.ID) {
		t.Fatalf("同分支已有 open 时应拒绝重新打开并指出冲突编号：%v", err)
	}
}

func TestUpdateFieldsAndTimestamp(t *testing.T) {
	b := NewBoard()
	item := mustCreate(t, b, "012-a/x", "标题")
	later := now.Add(3 * time.Hour)
	updated, err := b.Update(item.ID, UpdateInput{
		Title:       pointer(" 新标题 "),
		Description: pointer(" 新描述 "),
		Commit:      pointer(commit('d')),
	}, later)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "新标题" || updated.Description != "新描述" || updated.Commit != commit('d') ||
		!updated.UpdatedAt.Equal(later) || !updated.CreatedAt.Equal(now) {
		t.Fatalf("更新结果不对：%+v", updated)
	}
	if _, err := b.Update(item.ID, UpdateInput{Commit: pointer("bad")}, later); err == nil {
		t.Fatal("非法提交号应报错")
	}
}

func TestStateIsDeepCopy(t *testing.T) {
	b := NewBoard()
	mustCreate(t, b, "012-a/x", "标题")
	state := b.State()
	closedAt := now
	state.Items[0].Title = "被外部改动"
	state.Items[0].ClosedAt = &closedAt
	state.NextSeq = 99

	again := b.State()
	if again.Items[0].Title != "标题" || again.Items[0].ClosedAt != nil || again.NextSeq != 2 {
		t.Fatalf("State 应返回深拷贝：%+v", again)
	}
	again.Items[0].Title = "又改"
	if b.State().Items[0].Title != "标题" {
		t.Fatal("State 的返回值不应影响账本")
	}
}

func TestRestoreBoardRoundTrip(t *testing.T) {
	b := NewBoard()
	first := mustCreate(t, b, "012-a/x", "标题")
	if _, err := b.Update(first.ID, UpdateInput{Status: pointer(StatusClosed), Note: pointer("备注")}, now); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, b, "012-a/y", "另一条")

	restored, err := RestoreBoard(b.State())
	if err != nil {
		t.Fatal(err)
	}
	if got := restored.State(); len(got.Items) != 2 || got.NextSeq != 3 ||
		got.Items[0].Status != StatusClosed || got.Items[0].Note != "备注" {
		t.Fatalf("恢复结果不一致：%+v", got)
	}
	created := mustCreate(t, restored, "012-a/z", "恢复后新建")
	if created.ID != "pr-003" {
		t.Fatalf("恢复后应继续分配 pr-003，实际 %s", created.ID)
	}
}

func TestRestoreBoardRejectsCorruption(t *testing.T) {
	valid := func() BoardState {
		b := NewBoard()
		mustCreate(t, b, "012-a/x", "标题")
		return b.State()
	}
	for _, tc := range []struct {
		name   string
		mutate func(*BoardState)
	}{
		{"nextSeq 为零", func(s *BoardState) { s.NextSeq = 0 }},
		{"编号非法", func(s *BoardState) { s.Items[0].ID = "pr-1" }},
		{"编号重复", func(s *BoardState) {
			s.Items = append(s.Items, s.Items[0])
			s.NextSeq = 3
		}},
		{"序号不小于 nextSeq", func(s *BoardState) { s.NextSeq = 1 }},
		{"分支非法", func(s *BoardState) { s.Items[0].Branch = "main" }},
		{"提交号非法", func(s *BoardState) { s.Items[0].Commit = "abc" }},
		{"标题为空", func(s *BoardState) { s.Items[0].Title = " " }},
		{"描述为空", func(s *BoardState) { s.Items[0].Description = "" }},
		{"状态非法", func(s *BoardState) { s.Items[0].Status = "draft" }},
		{"备注超长", func(s *BoardState) { s.Items[0].Note = strings.Repeat("注", MaxNoteRunes+1) }},
		{"缺少创建时间", func(s *BoardState) { s.Items[0].CreatedAt = time.Time{} }},
		{"缺少更新时间", func(s *BoardState) { s.Items[0].UpdatedAt = time.Time{} }},
		{"同分支两条 open", func(s *BoardState) {
			copied := s.Items[0]
			copied.ID = "pr-002"
			s.Items = append(s.Items, copied)
			s.NextSeq = 3
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			tc.mutate(&s)
			if _, err := RestoreBoard(s); err == nil {
				t.Fatal("损坏的数据应被拦截")
			}
		})
	}
}
