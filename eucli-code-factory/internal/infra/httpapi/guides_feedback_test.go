package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
	feedbackapp "eucli-code-factory/internal/feedback/app"
	feedback "eucli-code-factory/internal/feedback/domain"
)

type memFeedbackStore struct {
	entries []feedback.Entry
}

func (m *memFeedbackStore) LoadFeedback() ([]feedback.Entry, error) {
	out := make([]feedback.Entry, len(m.entries))
	copy(out, m.entries)
	return out, nil
}

func (m *memFeedbackStore) SaveFeedback(list []feedback.Entry) error {
	m.entries = make([]feedback.Entry, len(list))
	copy(m.entries, list)
	return nil
}

func TestGuidesAndFeedbackEndpoints(t *testing.T) {
	now := time.Date(2026, 11, 22, 11, 30, 0, 0, time.UTC)
	fbSvc := feedbackapp.New(&memFeedbackStore{}, "0.2.0", func(cwd string) (string, string, string) {
		if cwd == `E:\work\demo\worktrees\001\a` {
			return "sp-1", `E:\work\demo`, "001/a"
		}
		return "", "", ""
	}, func() time.Time { return now })

	key := "test-key"
	h, err := New(Deps{Feedback: fbSvc}, "0.2.0", "git").Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var r *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			r = bytes.NewReader(raw)
		} else {
			r = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set(api.VersionHeader, api.APIVersion)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. 指南列表与详情
	rec := do(http.MethodGet, "/v1/guides", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/guides 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var list api.GuideList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Guides) != 3 {
		t.Fatalf("解析指南列表失败：%v %+v", err, list)
	}

	rec = do(http.MethodGet, "/v1/guides/mindset", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/guides/mindset 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var g api.Guide
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || !strings.Contains(g.Content, "体系心智与原理解析") {
		t.Fatalf("指南正文异常：%v %q", err, g.Title)
	}

	rec = do(http.MethodGet, "/v1/guides/adapter", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/guides/adapter 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var adapterGuide api.Guide
	if err := json.Unmarshal(rec.Body.Bytes(), &adapterGuide); err != nil || !strings.Contains(adapterGuide.Content, "仓库接入与适配器维护指南") {
		t.Fatalf("adapter 指南正文异常：%v %q", err, adapterGuide.Title)
	}

	rec = do(http.MethodGet, "/v1/guides/missing", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未知指南应返回 400，实际 %d", rec.Code)
	}

	// 2. 提交反馈、查询与更新状态
	rec = do(http.MethodPost, "/v1/feedback", map[string]any{
		"kind":   "idea",
		"title":  "增加指南检索",
		"detail": "希望能按关键字查某段规则",
		"cwd":    `E:\work\demo\worktrees\001\a`,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/feedback 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var created api.FeedbackEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Id != "fb-0001" || created.SpaceId == nil || *created.SpaceId != "sp-1" || created.Branch == nil || *created.Branch != "001/a" {
		t.Fatalf("创建的反馈内容不符：%+v", created)
	}

	rec = do(http.MethodGet, "/v1/feedback?status=open&kind=idea", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/feedback 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var fbList api.FeedbackList
	if err := json.Unmarshal(rec.Body.Bytes(), &fbList); err != nil || len(fbList.Items) != 1 {
		t.Fatalf("查询反馈列表失败：%v %+v", err, fbList)
	}

	rec = do(http.MethodPatch, "/v1/feedback/fb-0001", map[string]any{
		"status": "resolved",
		"note":   "已加入下版计划",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /v1/feedback/fb-0001 状态码 %d：%s", rec.Code, rec.Body.String())
	}
	var updated api.FeedbackEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil || updated.Status != api.FeedbackEntryStatusResolved || updated.Note == nil || *updated.Note != "已加入下版计划" {
		t.Fatalf("更新反馈失败：%v %+v", err, updated)
	}
}
