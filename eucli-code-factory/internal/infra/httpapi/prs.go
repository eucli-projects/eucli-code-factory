package httpapi

import (
	"context"
	"errors"

	"eucli-code-factory/internal/api"
	prapp "eucli-code-factory/internal/pr/app"
	pr "eucli-code-factory/internal/pr/domain"
	space "eucli-code-factory/internal/space/domain"
)

// errPRServiceMissing 表示服务器没有装配 PR 用例服务。
var errPRServiceMissing = errors.New("PR 服务尚未装配")

// prService 返回已装配的 PR 用例服务。
func (s *Server) prService() (*prapp.Service, error) {
	if s.prs == nil {
		return nil, errPRServiceMissing
	}
	return s.prs, nil
}

func (s *Server) ListPRs(ctx context.Context, req api.ListPRsRequestObject) (api.ListPRsResponseObject, error) {
	prs, err := s.prService()
	if err != nil {
		return nil, err
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	f := pr.Filter{}
	if req.Params.Status != nil {
		f.Status = string(*req.Params.Status)
	}
	if req.Params.Branch != nil {
		f.Branch = *req.Params.Branch
	}
	views, err := prs.List(ctx, id, f)
	if err != nil {
		return nil, err
	}
	items := make([]api.PullRequest, 0, len(views))
	for _, v := range views {
		items = append(items, prResponse(v))
	}
	return api.ListPRs200JSONResponse(api.PullRequestList{Items: items}), nil
}

func (s *Server) CreatePR(ctx context.Context, req api.CreatePRRequestObject) (api.CreatePRResponseObject, error) {
	prs, err := s.prService()
	if err != nil {
		return nil, err
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	v, err := prs.Create(ctx, id, prapp.CreateInput{
		Branch:      req.Body.Branch,
		Title:       req.Body.Title,
		Description: req.Body.Description,
	})
	if err != nil {
		return nil, err
	}
	return api.CreatePR201JSONResponse(prResponse(v)), nil
}

func (s *Server) GetPR(ctx context.Context, req api.GetPRRequestObject) (api.GetPRResponseObject, error) {
	prs, err := s.prService()
	if err != nil {
		return nil, err
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	v, err := prs.Get(ctx, id, req.PrId)
	if err != nil {
		return nil, err
	}
	return api.GetPR200JSONResponse(prResponse(v)), nil
}

func (s *Server) UpdatePR(ctx context.Context, req api.UpdatePRRequestObject) (api.UpdatePRResponseObject, error) {
	prs, err := s.prService()
	if err != nil {
		return nil, err
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	in := prapp.UpdateInput{
		Title:       req.Body.Title,
		Description: req.Body.Description,
		Note:        req.Body.Note,
		Sync:        req.Body.Sync != nil && *req.Body.Sync,
	}
	if req.Body.Status != nil {
		status := pr.Status(*req.Body.Status)
		in.Status = &status
	}
	v, err := prs.Update(ctx, id, req.PrId, in)
	if err != nil {
		return nil, err
	}
	return api.UpdatePR200JSONResponse(prResponse(v)), nil
}

// prResponse 把 PR 用例视图映射为接口模型：持久化字段原样带出，
// 分支动态信息按「有值才设」的可选字段规则映射。
func prResponse(v prapp.View) api.PullRequest {
	out := api.PullRequest{
		Id:            v.PR.ID,
		Branch:        v.PR.Branch,
		Commit:        v.PR.Commit,
		Title:         v.PR.Title,
		Description:   v.PR.Description,
		Status:        api.PullRequestStatus(v.PR.Status),
		CreatedAt:     v.PR.CreatedAt,
		UpdatedAt:     v.PR.UpdatedAt,
		BranchExists:  v.BranchExists,
		HeadMatchesPR: v.HeadMatchesPR,
	}
	if v.PR.Note != "" {
		note := v.PR.Note
		out.Note = &note
	}
	if v.PR.ClosedAt != nil {
		closedAt := *v.PR.ClosedAt
		out.ClosedAt = &closedAt
	}
	if v.Worktree != "" {
		worktree := v.Worktree
		out.Worktree = &worktree
	}
	if v.CurrentHead != "" {
		currentHead := v.CurrentHead
		out.CurrentHead = &currentHead
	}
	if v.LastVerify != nil {
		out.LastVerify = verifyInfo(*v.LastVerify)
	}
	return out
}

func verifyInfo(v prapp.VerifySummary) *api.VerifyInfo {
	out := api.VerifyInfo{Commit: v.Commit, Result: api.VerifyInfoResult(v.Result), Time: v.Time}
	if v.Reason != "" {
		reason := v.Reason
		out.Reason = &reason
	}
	return &out
}
