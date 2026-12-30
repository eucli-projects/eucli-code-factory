package httpapi

import (
	"context"
	"errors"

	"eucli-repodesk/internal/api"
	fileviewapp "eucli-repodesk/internal/fileview/app"
	fileview "eucli-repodesk/internal/fileview/domain"
	space "eucli-repodesk/internal/space/domain"
)

var errFileViewMissing = errors.New("文件视图服务尚未装配")

func (s *Server) fileViewFor(rawID string) (*fileviewapp.Service, string, error) {
	if s.fileview == nil {
		return nil, "", errFileViewMissing
	}
	id, err := space.ParseID(rawID)
	if err != nil {
		return nil, "", err
	}
	return s.fileview, id.String(), nil
}

func (s *Server) SpaceFileTree(ctx context.Context, req api.SpaceFileTreeRequestObject) (api.SpaceFileTreeResponseObject, error) {
	svc, id, err := s.fileViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	p := req.Params
	listing, err := svc.ListTree(
		ctx,
		id,
		deref(p.Repo),
		fileview.Scope(p.Scope),
		deref(p.Target),
		deref(p.Path),
		derefBool(p.IncludeIgnored),
	)
	if err != nil {
		return nil, err
	}
	entries := make([]api.FileEntry, 0, len(listing.Entries))
	for _, item := range listing.Entries {
		entries = append(entries, api.FileEntry{
			Name:    item.Name,
			Path:    item.Path,
			Kind:    api.FileEntryKind(item.Kind),
			Size:    item.Size,
			Ignored: item.Ignored,
		})
	}
	return api.SpaceFileTree200JSONResponse(api.FileTree{
		Scope:              api.FileScope(listing.Scope),
		Repo:               optional(listing.Repo),
		Target:             optional(listing.Target),
		Source:             api.FileSourceKind(listing.Source),
		Commit:             optional(listing.Commit),
		Path:               listing.Path,
		IncludeIgnored:     listing.IncludeIgnored,
		HiddenIgnoredCount: listing.HiddenIgnoredCount,
		Entries:            entries,
	}), nil
}

func (s *Server) SpaceFileContent(ctx context.Context, req api.SpaceFileContentRequestObject) (api.SpaceFileContentResponseObject, error) {
	svc, id, err := s.fileViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	p := req.Params
	preview, err := svc.ReadFile(ctx, id, deref(p.Repo), fileview.Scope(p.Scope), deref(p.Target), p.Path)
	if err != nil {
		return nil, err
	}
	return api.SpaceFileContent200JSONResponse(apiFilePreview(preview)), nil
}

func (s *Server) SaveSpaceFileContent(ctx context.Context, req api.SaveSpaceFileContentRequestObject) (api.SaveSpaceFileContentResponseObject, error) {
	svc, id, err := s.fileViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errors.New("缺少请求体")
	}
	outcome, err := svc.WriteFile(ctx, id, fileview.SaveRequest{
		Scope:        fileview.Scope(req.Body.Scope),
		Repo:         deref(req.Body.Repo),
		Target:       deref(req.Body.Target),
		Path:         req.Body.Path,
		Content:      req.Body.Content,
		ExpectedHash: deref(req.Body.ExpectedHash),
		Force:        derefBool(req.Body.Force),
	})
	if err != nil {
		return nil, err
	}
	if outcome.Status == fileview.SaveStatusConflict && outcome.Conflict != nil {
		c := outcome.Conflict
		return api.SaveSpaceFileContent409JSONResponse(api.FileSaveResult{
			Status: api.Conflict,
			Conflict: &api.FileSaveConflict{
				DiskState:   api.FileConflictDiskState(c.DiskState),
				DiskContent: optional(c.DiskContent),
				DiskHash:    optional(c.DiskHash),
				DiskSize:    c.DiskSize,
			},
		}), nil
	}
	var savedFile *api.FilePreview
	if outcome.File != nil {
		f := apiFilePreview(*outcome.File)
		savedFile = &f
	}
	return api.SaveSpaceFileContent200JSONResponse(api.FileSaveResult{
		Status: api.Saved,
		File:   savedFile,
	}), nil
}

func apiFilePreview(preview fileview.FilePreview) api.FilePreview {
	return api.FilePreview{
		Scope:           api.FileScope(preview.Scope),
		Repo:            optional(preview.Repo),
		Target:          optional(preview.Target),
		Source:          api.FileSourceKind(preview.Source),
		Commit:          optional(preview.Commit),
		Path:            preview.Path,
		EntryKind:       api.FilePreviewKind(preview.EntryKind),
		Size:            preview.Size,
		ContentHash:     optional(preview.ContentHash),
		LinkTarget:      optional(preview.LinkTarget),
		SubmoduleCommit: optional(preview.SubmoduleCommit),
		Content:         fileContent(preview.Content),
	}
}

func (s *Server) SpaceFileChanges(ctx context.Context, req api.SpaceFileChangesRequestObject) (api.SpaceFileChangesResponseObject, error) {
	svc, id, err := s.fileViewFor(req.Id)
	if err != nil {
		return nil, err
	}
	var since uint64
	if req.Params.Since != nil && *req.Params.Since > 0 {
		since = uint64(*req.Params.Since)
	}
	version, err := svc.Changes(ctx, id, deref(req.Params.Repo), fileview.Scope(req.Params.Scope), deref(req.Params.Target), since)
	if err != nil {
		return nil, err
	}
	return api.SpaceFileChanges200JSONResponse(api.GitChanges{Version: int64(version)}), nil
}

func fileContent(c fileview.Content) api.GitContent {
	out := api.GitContent{Kind: api.GitContentKind(c.Kind)}
	switch c.Kind {
	case fileview.ContentText:
		text := c.Text
		size := c.Size
		out.Text = &text
		out.Size = &size
	case fileview.ContentBinary, fileview.ContentTooLarge:
		size := c.Size
		out.Size = &size
	}
	return out
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}
