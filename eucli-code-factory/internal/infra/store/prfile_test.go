package store

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	pr "eucli-code-factory/internal/pr/domain"
)

func TestPRFileMissingReturnsEmptyBoard(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}

	board, err := files.LoadPRs(root)
	if err != nil {
		t.Fatalf("文件不存在时应返回空账本：%v", err)
	}
	state := board.State()
	if state.NextSeq != 1 || len(state.Items) != 0 {
		t.Fatalf("空账本应从 pr-001 开始且没有记录：%+v", state)
	}
}

func TestPRFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	commit := func(c byte) string { return strings.Repeat(string(c), 40) }
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

	board := pr.NewBoard()
	a, _ := branch.ParseName("012-sync-engine/storage")
	b, _ := branch.ParseName("012-sync-engine/api")
	if _, err := board.Create(a, commit('a'), "存储层改动", "把存储拆成独立模块", at); err != nil {
		t.Fatal(err)
	}
	if _, err := board.Create(b, commit('b'), "接口改动", "新增 PR 接口", at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	note := "已合入"
	merged := pr.StatusMerged
	if _, err := board.Update("pr-001", pr.UpdateInput{Status: &merged, Note: &note}, at.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := files.SavePRs(root, board); err != nil {
		t.Fatal(err)
	}

	got, err := files.LoadPRs(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.State(), board.State()) {
		t.Fatalf("读回的账本不一致：\n%+v\n%+v", got.State(), board.State())
	}
	if closedAt := got.State().Items[0].ClosedAt; closedAt == nil {
		t.Fatal("合并后的 PR 应保留关闭时间")
	}
}

func TestPRFileRejectsCorruptContent(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

	board := pr.NewBoard()
	a, _ := branch.ParseName("012-sync-engine/storage")
	if _, err := board.Create(a, strings.Repeat("a", 40), "标题", "描述", at); err != nil {
		t.Fatal(err)
	}
	if err := files.SavePRs(root, board); err != nil {
		t.Fatal(err)
	}
	path := prsPath(root)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(`{"nextSeq":`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadPRs(root); err == nil || !strings.Contains(err.Error(), "解析") {
		t.Fatalf("损坏的 JSON 应报错，实际：%v", err)
	}

	unknown := strings.Replace(string(data), `"nextSeq":`, `"extra": 1, "nextSeq":`, 1)
	if err := os.WriteFile(path, []byte(unknown), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadPRs(root); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("未知字段应报错，实际：%v", err)
	}

	broken := strings.Replace(string(data), strings.Repeat("a", 40), "not-a-commit", 1)
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadPRs(root); err == nil || !strings.Contains(err.Error(), "PR 账本损坏") {
		t.Fatalf("约束被破坏时应报告损坏，实际：%v", err)
	}
}
