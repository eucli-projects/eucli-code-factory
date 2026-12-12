package app

import (
	"testing"
	"time"

	feedback "eucli-code-factory/internal/feedback/domain"
)

type fakeStore struct {
	entries []feedback.Entry
}

func (f *fakeStore) LoadFeedback() ([]feedback.Entry, error) {
	out := make([]feedback.Entry, len(f.entries))
	copy(out, f.entries)
	return out, nil
}

func (f *fakeStore) SaveFeedback(list []feedback.Entry) error {
	f.entries = make([]feedback.Entry, len(list))
	copy(f.entries, list)
	return nil
}

func TestServiceAddListAndUpdate(t *testing.T) {
	now := time.Date(2026, 11, 22, 11, 0, 0, 0, time.UTC)
	st := &fakeStore{}
	locator := func(cwd string) (string, string, string) {
		if cwd == `E:\spaces\demo\worktrees\001\feat` {
			return "sp-demo", `E:\spaces\demo`, "001/feat"
		}
		return "", "", ""
	}
	svc := New(st, "0.2.0", locator, func() time.Time { return now })

	e1, err := svc.Add(AddInput{
		Kind:   "pain",
		Title:  "报错提示可更清晰",
		Detail: "verify 失败时希望直接给出关键日志行",
		Cwd:    `E:\spaces\demo\worktrees\001\feat`,
	})
	if err != nil {
		t.Fatalf("Add 失败：%v", err)
	}
	if e1.ID != "fb-0001" || e1.SpaceID != "sp-demo" || e1.Branch != "001/feat" || e1.ServerVersion != "0.2.0" {
		t.Fatalf("自动补充的上下文异常：%+v", e1)
	}

	e2, err := svc.Add(AddInput{
		Kind:   "idea",
		Title:  "支持按关键词搜索指南",
		Detail: "文档变多后方便快速定位",
		Cwd:    `E:\somewhere`,
	})
	if err != nil {
		t.Fatalf("Add 2 失败：%v", err)
	}
	if e2.ID != "fb-0002" || e2.SpaceID != "" || e2.Branch != "" {
		t.Fatalf("外部目录提交上下文异常：%+v", e2)
	}

	openList, err := svc.List("open", "")
	if err != nil || len(openList) != 2 {
		t.Fatalf("列出 open 失败：%v %+v", err, openList)
	}

	resolved, err := svc.UpdateStatus("fb-0001", "resolved", "已改进错误提示")
	if err != nil || resolved.Status != feedback.StatusResolved || resolved.Note != "已改进错误提示" {
		t.Fatalf("UpdateStatus 失败：%v %+v", err, resolved)
	}

	openList, err = svc.List("open", "")
	if err != nil || len(openList) != 1 || openList[0].ID != "fb-0002" {
		t.Fatalf("更新后 open 列表异常：%v %+v", err, openList)
	}
}
