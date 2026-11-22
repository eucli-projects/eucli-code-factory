package httpapi

import (
	"context"
	"fmt"

	"eucli-code-factory/internal/api"
	feedbackapp "eucli-code-factory/internal/feedback/app"
	feedback "eucli-code-factory/internal/feedback/domain"
	"eucli-code-factory/internal/guide"
)

func (s *Server) ListGuides(context.Context, api.ListGuidesRequestObject) (api.ListGuidesResponseObject, error) {
	list := guide.List()
	out := make([]api.GuideMeta, 0, len(list))
	for _, m := range list {
		out = append(out, api.GuideMeta{
			Name:    m.Name,
			Title:   m.Title,
			Summary: m.Summary,
			When:    m.When,
		})
	}
	return api.ListGuides200JSONResponse{Guides: out}, nil
}

func (s *Server) GetGuide(_ context.Context, req api.GetGuideRequestObject) (api.GetGuideResponseObject, error) {
	g, err := guide.Get(req.Name)
	if err != nil {
		return nil, err
	}
	return api.GetGuide200JSONResponse{
		Name:    g.Name,
		Title:   g.Title,
		Summary: g.Summary,
		When:    g.When,
		Content: g.Content,
	}, nil
}

func (s *Server) ListFeedback(_ context.Context, req api.ListFeedbackRequestObject) (api.ListFeedbackResponseObject, error) {
	if s.feedback == nil {
		return nil, fmt.Errorf("服务器未启用体系反馈模块")
	}
	var status, kind string
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	if req.Params.Kind != nil {
		kind = string(*req.Params.Kind)
	}
	entries, err := s.feedback.List(status, kind)
	if err != nil {
		return nil, err
	}
	items := make([]api.FeedbackEntry, 0, len(entries))
	for _, e := range entries {
		items = append(items, feedbackResponse(e))
	}
	return api.ListFeedback200JSONResponse{Items: items}, nil
}

func (s *Server) AddFeedback(_ context.Context, req api.AddFeedbackRequestObject) (api.AddFeedbackResponseObject, error) {
	if s.feedback == nil {
		return nil, fmt.Errorf("服务器未启用体系反馈模块")
	}
	b := *req.Body
	in := feedbackapp.AddInput{
		Kind:   string(b.Kind),
		Title:  b.Title,
		Detail: b.Detail,
	}
	if b.Cwd != nil {
		in.Cwd = *b.Cwd
	}
	if b.Space != nil {
		in.Space = *b.Space
	}
	if b.Branch != nil {
		in.Branch = *b.Branch
	}
	entry, err := s.feedback.Add(in)
	if err != nil {
		return nil, err
	}
	return api.AddFeedback201JSONResponse(feedbackResponse(entry)), nil
}

func (s *Server) UpdateFeedback(_ context.Context, req api.UpdateFeedbackRequestObject) (api.UpdateFeedbackResponseObject, error) {
	if s.feedback == nil {
		return nil, fmt.Errorf("服务器未启用体系反馈模块")
	}
	var note string
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	entry, err := s.feedback.UpdateStatus(req.Id, string(req.Body.Status), note)
	if err != nil {
		return nil, err
	}
	return api.UpdateFeedback200JSONResponse(feedbackResponse(entry)), nil
}

func feedbackResponse(e feedback.Entry) api.FeedbackEntry {
	out := api.FeedbackEntry{
		Id:        e.ID,
		CreatedAt: e.CreatedAt,
		Kind:      api.FeedbackEntryKind(e.Kind),
		Title:     e.Title,
		Detail:    e.Detail,
		Status:    api.FeedbackEntryStatus(e.Status),
	}
	optional := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	out.Note = optional(e.Note)
	out.ResolvedAt = e.ResolvedAt
	out.SpaceId = optional(e.SpaceID)
	out.SpaceRoot = optional(e.SpaceRoot)
	out.Branch = optional(e.Branch)
	out.ServerVersion = optional(e.ServerVersion)
	return out
}
