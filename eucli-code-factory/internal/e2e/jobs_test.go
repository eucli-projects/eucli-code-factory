package e2e

import (
	"context"
	"testing"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// TestListJobs 覆盖 GET /v1/jobs：按创建时间倒序、状态筛选、空间筛选与条数截断。
func TestListJobs(t *testing.T) {
	h := newHarness(t, 0)
	root, _ := h.newSpace("listjobs", nil)
	h.openBranch(root, "001-a/x")

	server, key := h.connection()
	c, err := cfdclient.New(server, key, cfdclient.DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	list := func(params *api.ListJobsParams) api.JobList {
		t.Helper()
		resp, err := c.ListJobsWithResponse(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode() != 200 || resp.JSON200 == nil {
			t.Fatalf("列出作业应返回 200：%d，%s", resp.StatusCode(), resp.Body)
		}
		return *resp.JSON200
	}

	// 全部作业：按创建时间倒序，open 排在 init 之前。
	all := list(&api.ListJobsParams{})
	initIndex, openIndex := -1, -1
	for i, j := range all.Items {
		switch j.Kind {
		case api.JobKindInit:
			initIndex = i
		case api.JobKindOpen:
			openIndex = i
		}
	}
	if initIndex < 0 || openIndex < 0 {
		t.Fatalf("应同时含 init 与 open 作业：%+v", all.Items)
	}
	if openIndex >= initIndex {
		t.Fatalf("open 应排在 init 之前（按创建时间倒序）：%+v", all.Items)
	}

	// 已结束的作业：state 只能是 succeeded 或 failed。
	done := api.ListJobsParamsStateDone
	doneList := list(&api.ListJobsParams{State: &done})
	if len(doneList.Items) == 0 {
		t.Fatal("应能列出已结束的作业")
	}
	for _, j := range doneList.Items {
		if j.State != api.JobStateSucceeded && j.State != api.JobStateFailed {
			t.Fatalf("state=done 时不应出现 %s 的作业：%+v", j.State, j)
		}
	}

	// 按开发空间筛选。
	spacesResp, err := c.ListSpacesWithResponse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if spacesResp.StatusCode() != 200 || spacesResp.JSON200 == nil || len(*spacesResp.JSON200) != 1 {
		t.Fatalf("应只有一个开发空间：%d，%s", spacesResp.StatusCode(), spacesResp.Body)
	}
	spaceID := (*spacesResp.JSON200)[0].Id
	spaceList := list(&api.ListJobsParams{Space: &spaceID})
	if len(spaceList.Items) == 0 {
		t.Fatal("按开发空间筛选应有作业")
	}
	for _, j := range spaceList.Items {
		if j.Space == nil || *j.Space != spaceID {
			t.Fatalf("按空间筛选后不应出现其他空间的作业：%+v", j)
		}
	}

	// 条数截断：只返回最新的一条。
	one := 1
	limited := list(&api.ListJobsParams{Limit: &one})
	if len(limited.Items) != 1 || limited.Items[0].Id != all.Items[0].Id {
		t.Fatalf("limit=1 应只返回最新的作业 %s：%+v", all.Items[0].Id, limited.Items)
	}
}
