package domain

import (
	"strings"
	"testing"
	"time"
)

func TestParseKindAndStatus(t *testing.T) {
	for _, raw := range []string{"pain", "BUG", " idea ", "doc"} {
		if _, err := ParseKind(raw); err != nil {
			t.Fatalf("ParseKind(%q) 意外失败：%v", raw, err)
		}
	}
	if _, err := ParseKind("other"); err == nil {
		t.Fatal("非法分类应当报错")
	}

	for _, raw := range []string{"open", "RESOLVED", " dismissed "} {
		if _, err := ParseStatus(raw); err != nil {
			t.Fatalf("ParseStatus(%q) 意外失败：%v", raw, err)
		}
	}
	if _, err := ParseStatus("closed"); err == nil {
		t.Fatal("非法状态应当报错")
	}
}

func TestValidateContentAndNextID(t *testing.T) {
	title, detail, err := ValidateContent("  标题 ", "  详情说明  ")
	if err != nil || title != "标题" || detail != "详情说明" {
		t.Fatalf("ValidateContent 结果异常：(%q, %q, %v)", title, detail, err)
	}
	if _, _, err := ValidateContent(" ", "有详情"); err == nil {
		t.Fatal("空标题应当报错")
	}
	if _, _, err := ValidateContent("有标题", ""); err == nil {
		t.Fatal("空详情应当报错")
	}
	if _, _, err := ValidateContent(strings.Repeat("a", maxTitleRunes+1), "ok"); err == nil {
		t.Fatal("超长标题应当报错")
	}

	if got := NextID(nil); got != "fb-0001" {
		t.Fatalf("空列表应分配 fb-0001，实际 %q", got)
	}
	entries := []Entry{{ID: "fb-0002"}, {ID: "fb-0009"}, {ID: "custom"}}
	if got := NextID(entries); got != "fb-0010" {
		t.Fatalf("期望 fb-0010，实际 %q", got)
	}
}

func TestFilterAndUpdateStatus(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	entries := []Entry{
		{ID: "fb-0001", Kind: KindPain, Status: StatusOpen, Title: "A", Detail: "D1"},
		{ID: "fb-0002", Kind: KindIdea, Status: StatusResolved, Title: "B", Detail: "D2"},
	}
	got, err := Filter(entries, "open", "")
	if err != nil || len(got) != 1 || got[0].ID != "fb-0001" {
		t.Fatalf("按 open 筛选失败：%v %+v", err, got)
	}
	got, err = Filter(entries, "all", "idea")
	if err != nil || len(got) != 1 || got[0].ID != "fb-0002" {
		t.Fatalf("按 all+idea 筛选失败：%v %+v", err, got)
	}

	updated, item, err := UpdateStatus(entries, "fb-0001", StatusResolved, "已修复", now)
	if err != nil {
		t.Fatalf("UpdateStatus 失败：%v", err)
	}
	if item.Status != StatusResolved || item.Note != "已修复" || item.ResolvedAt == nil || !item.ResolvedAt.Equal(now) {
		t.Fatalf("更新后条目不符：%+v", item)
	}
	if updated[0].Status != StatusResolved {
		t.Fatalf("切片未更新：%+v", updated[0])
	}
	if _, _, err := UpdateStatus(entries, "fb-9999", StatusDismissed, "", now); err == nil {
		t.Fatal("不存在的编号应当报错")
	}
}
