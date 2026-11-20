package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
)

func TestQueueRoutesRejectBadSpaceID(t *testing.T) {
	key := NewKey([32]byte{4, 5, 6})
	h, err := (&Server{}).Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ method, path, body string }{
		{http.MethodPost, "/v1/spaces/bad-id/queue", `{"branch":"012-a/x"}`},
		{http.MethodGet, "/v1/spaces/bad-id/queue", ""},
		{http.MethodPost, "/v1/spaces/bad-id/queue/run", ""},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set(api.VersionHeader, api.APIVersion)
		if c.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var e api.Error
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &e) != nil || !strings.Contains(e.Error, "bad-id") {
			t.Errorf("%s %s：不合法的开发空间 ID 应返回 400 并说明原因，实际 %d：%s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

func TestQueueStatusConversion(t *testing.T) {
	t0 := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	got := queueStatus(mergequeueapp.QueueStatus{
		Main:  "m2",
		Items: []mergequeueapp.QueueItem{{Branch: "015-c/z", Commit: "c3", Time: t0}},
		Rounds: []mergequeueapp.RoundSummary{{Number: 1, Start: t0, End: t0.Add(time.Minute), DurationMs: 60000,
			MainBefore: "m1", MainAfter: "m2", Merged: []string{"012-a/x"},
			Rejected:       []mergequeueapp.BranchReason{{Branch: "013-b/y", Reason: "单独测试失败"}},
			RetireFailures: []mergequeueapp.BranchReason{}}},
		Rejections: []mergequeueapp.Rejection{{Branch: "013-b/y", Round: 1, Time: t0, Reason: "单独测试失败"}},
	})
	if got.Main != "m2" || len(got.Items) != 1 || got.Items[0].Commit != "c3" {
		t.Fatalf("main 与排队项不对：%+v", got)
	}
	r := got.Rounds[0]
	if r.Number != 1 || r.DurationMs != 60000 || r.MainAfter != "m2" || r.Merged[0] != "012-a/x" ||
		r.Rejected[0].Branch != "013-b/y" || r.RetireFailures == nil {
		t.Fatalf("轮次不对：%+v", r)
	}
	if got.Rejections[0].Round != 1 || got.Rejections[0].Reason != "单独测试失败" {
		t.Fatalf("退回结果不对：%+v", got.Rejections)
	}

	empty, err := json.Marshal(queueStatus(mergequeueapp.QueueStatus{Main: "m1"}))
	if err != nil {
		t.Fatal(err)
	}
	if string(empty) != `{"items":[],"main":"m1","rejections":[],"rounds":[]}` {
		t.Errorf("空状态的列表应输出为 []：%s", empty)
	}
}
