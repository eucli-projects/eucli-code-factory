package httpapi

import (
	"context"
	"errors"

	"eucli-repodesk/internal/api"
	gitviewapp "eucli-repodesk/internal/gitview/app"
	gitview "eucli-repodesk/internal/gitview/domain"
	space "eucli-repodesk/internal/space/domain"
)

// errGitViewMissing 表示服务器没有装配 Git 视图服务。
var errGitViewMissing = errors.New("Git 视图服务尚未装配")

// gitView 返回已装配的 Git 视图服务。
func (s *Server) gitView() (*gitviewapp.Service, error) {
	if s.gitview == nil {
		return nil, errGitViewMissing
	}
	return s.gitview, nil
}

func (s *Server) GitViewTargets(ctx context.Context, req api.GitViewTargetsRequestObject) (api.GitViewTargetsResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	targets, err := svc.Targets(ctx, id, deref(req.Params.Repo))
	if err != nil {
		return nil, err
	}
	out := api.GitTargetList{Targets: make([]api.GitTarget, 0, len(targets))}
	for _, t := range targets {
		out.Targets = append(out.Targets, api.GitTarget{
			Name:       t.Name,
			Worktree:   optional(t.Worktree),
			Main:       t.Main,
			CheckedOut: t.CheckedOut,
			Detached:   optionalBool(t.Detached),
			Head:       optional(t.Head),
			Problem:    optional(t.Problem),
		})
	}
	return api.GitViewTargets200JSONResponse(out), nil
}

func (s *Server) GitViewLog(ctx context.Context, req api.GitViewLogRequestObject) (api.GitViewLogResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	page, err := svc.Log(ctx, id, deref(req.Params.Repo), deref(req.Params.Target), derefInt(req.Params.Skip), derefInt(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := api.GitLogPage{Commits: make([]api.GitCommit, 0, len(page.Commits)), HasMore: page.HasMore}
	for _, c := range page.Commits {
		out.Commits = append(out.Commits, api.GitCommit{Id: c.ID, Parents: nonNilStrings(c.Parents), Author: c.Author,
			Email: c.Email, Time: c.Time, Summary: c.Summary})
	}
	return api.GitViewLog200JSONResponse(out), nil
}

func (s *Server) GitViewCommit(ctx context.Context, req api.GitViewCommitRequestObject) (api.GitViewCommitResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	d, err := svc.Commit(ctx, id, deref(req.Params.Repo), req.Commit)
	if err != nil {
		return nil, err
	}
	return api.GitViewCommit200JSONResponse(api.GitCommitDetail{Id: d.ID, Parents: nonNilStrings(d.Parents),
		Author: d.Author, Email: d.Email, Time: d.Time, Message: d.Message, Files: fileChanges(d.Files)}), nil
}

func (s *Server) GitViewStatus(ctx context.Context, req api.GitViewStatusRequestObject) (api.GitViewStatusResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	st, err := svc.Status(ctx, id, deref(req.Params.Repo), req.Params.Target)
	if err != nil {
		return nil, err
	}
	return api.GitViewStatus200JSONResponse(api.GitWorktreeStatus{Head: optional(st.Head),
		Staged: fileChanges(st.Staged), Unstaged: fileChanges(st.Unstaged)}), nil
}

func (s *Server) GitViewFile(ctx context.Context, req api.GitViewFileRequestObject) (api.GitViewFileResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	p := req.Params
	scope := gitview.FileScope{Side: gitview.Side(p.Side), Target: deref(p.Target), Commit: deref(p.Commit)}
	pair, err := svc.File(ctx, id, deref(p.Repo), gitview.FileQuery{Scope: scope, Path: p.Path, OldPath: deref(p.OldPath)})
	if err != nil {
		return nil, err
	}
	return api.GitViewFile200JSONResponse(api.GitFilePair{Before: content(pair.Before), After: content(pair.After)}), nil
}

func (s *Server) GitViewFiles(ctx context.Context, req api.GitViewFilesRequestObject) (api.GitViewFilesResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	scope := gitview.FileScope{Side: gitview.Side(req.Body.Side), Target: deref(req.Body.Target), Commit: deref(req.Body.Commit)}
	items := make([]gitview.FileItem, 0, len(req.Body.Items))
	for _, item := range req.Body.Items {
		items = append(items, gitview.FileItem{Path: item.Path, OldPath: deref(item.OldPath)})
	}
	files, err := svc.Files(ctx, id, deref(req.Body.Repo), gitview.FilesQuery{Scope: scope, Items: items})
	if err != nil {
		return nil, err
	}
	out := api.GitFilesResult{Files: make([]api.GitFilesEntry, 0, len(files))}
	for _, f := range files {
		entry := api.GitFilesEntry{Path: f.Path}
		if f.Error != "" {
			message := f.Error
			entry.Error = &message
		} else {
			before, after := content(f.Before), content(f.After)
			entry.Before, entry.After = &before, &after
		}
		out.Files = append(out.Files, entry)
	}
	return api.GitViewFiles200JSONResponse(out), nil
}

func (s *Server) GitViewChanges(ctx context.Context, req api.GitViewChangesRequestObject) (api.GitViewChangesResponseObject, error) {
	svc, id, err := s.gitViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	var since uint64
	if req.Params.Since != nil {
		if *req.Params.Since < 0 {
			return nil, errors.New("since 不能为负数")
		}
		since = uint64(*req.Params.Since)
	}
	v, err := svc.Changes(ctx, id, deref(req.Params.Repo), req.Params.Target, since)
	if err != nil {
		return nil, err
	}
	return api.GitViewChanges200JSONResponse(api.GitChanges{Version: int64(v)}), nil
}

func (s *Server) gitViewFor(rawID string) (*gitviewapp.Service, string, error) {
	svc, err := s.gitView()
	if err != nil {
		return nil, "", err
	}
	id, err := space.ParseID(rawID)
	if err != nil {
		return nil, "", err
	}
	return svc, id.String(), nil
}

func fileChanges(in []gitview.FileChange) []api.GitFileChange {
	out := make([]api.GitFileChange, 0, len(in))
	for _, c := range in {
		fc := api.GitFileChange{Path: c.Path, OldPath: optional(c.OldPath), Kind: api.GitFileChangeKind(c.Kind),
			Binary: c.Binary}
		if c.Stats != nil {
			fc.Stats = &api.GitLineStats{Added: c.Stats.Added, Removed: c.Stats.Removed}
		}
		out = append(out, fc)
	}
	return out
}

func content(c gitview.Content) api.GitContent {
	out := api.GitContent{Kind: api.GitContentKind(c.Kind)}
	switch c.Kind {
	case gitview.Text:
		text := c.Text
		out.Text = &text
	case gitview.Binary, gitview.TooLarge:
		size := c.Size
		out.Size = &size
	}
	return out
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
