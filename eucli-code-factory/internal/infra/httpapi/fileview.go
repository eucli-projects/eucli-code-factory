package httpapi

import (
	"context"
	"errors"

	"eucli-code-factory/internal/api"
	fileviewapp "eucli-code-factory/internal/fileview/app"
	fileview "eucli-code-factory/internal/fileview/domain"
	space "eucli-code-factory/internal/space/domain"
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
	preview, err := svc.ReadFile(ctx, id, fileview.Scope(p.Scope), deref(p.Target), p.Path)
	if err != nil {
		return nil, err
	}
	return api.SpaceFileContent200JSONResponse(api.FilePreview{
		Scope:           api.FileScope(preview.Scope),
		Target:          optional(preview.Target),
		Source:          api.FileSourceKind(preview.Source),
		Commit:          optional(preview.Commit),
		Path:            preview.Path,
		EntryKind:       api.FilePreviewKind(preview.EntryKind),
		Size:            preview.Size,
		LinkTarget:      optional(preview.LinkTarget),
		SubmoduleCommit: optional(preview.SubmoduleCommit),
		Content:         fileContent(preview.Content),
	}), nil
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
