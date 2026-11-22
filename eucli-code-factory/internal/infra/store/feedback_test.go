package store

import (
	"testing"
	"time"

	feedback "eucli-code-factory/internal/feedback/domain"
)

func TestFeedbackRoundTrip(t *testing.T) {
	data := NewServerData(t.TempDir())
	list, err := data.LoadFeedback()
	if err != nil || len(list) != 0 {
		t.Fatalf("初始加载应为空，实际：(%+v, %v)", list, err)
	}
	now := time.Date(2026, 11, 22, 11, 10, 0, 0, time.UTC)
	resolvedAt := now.Add(time.Hour)
	want := []feedback.Entry{
		{
			ID:            "fb-0001",
			CreatedAt:     now,
			Kind:          feedback.KindPain,
			Title:         "日志不够直观",
			Detail:        "希望在报错中附带最后几行 stderr",
			Status:        feedback.StatusResolved,
			Note:          "已补充",
			ResolvedAt:    &resolvedAt,
			SpaceID:       "sp-1",
			SpaceRoot:     `E:\demo`,
			Branch:        "001/test",
			ServerVersion: "0.1.5",
		},
	}
	if err := data.SaveFeedback(want); err != nil {
		t.Fatalf("SaveFeedback 失败：%v", err)
	}
	got, err := data.LoadFeedback()
	if err != nil {
		t.Fatalf("LoadFeedback 失败：%v", err)
	}
	if len(got) != 1 || got[0].ID != "fb-0001" || got[0].Status != feedback.StatusResolved || got[0].Note != "已补充" || got[0].ResolvedAt == nil || !got[0].ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("读写往返不一致：got=%+v want=%+v", got, want)
	}
}
