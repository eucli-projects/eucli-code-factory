package console

import (
	"context"
	"encoding/json"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// fileViewMethods 是界面浏览目录树与文件内容的只读方法组。
var fileViewMethods = map[string]handler{
	"files.tree": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[filesTreeParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("scope", p.Scope); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		params := &api.SpaceFileTreeParams{
			Scope:          api.FileScope(p.Scope),
			Target:         optionalString(p.Target),
			Path:           optionalString(p.Path),
			IncludeIgnored: p.IncludeIgnored,
		}
		resp, err := c.SpaceFileTreeWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"files.content": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[filesContentParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("scope", p.Scope); err != nil {
			return nil, err
		}
		if err := required("path", p.Path); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		params := &api.SpaceFileContentParams{
			Scope:  api.FileScope(p.Scope),
			Target: optionalString(p.Target),
			Path:   p.Path,
		}
		resp, err := c.SpaceFileContentWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
}

type filesTreeParams struct {
	Space          string `json:"space"`
	Scope          string `json:"scope"`
	Target         string `json:"target"`
	Path           string `json:"path"`
	IncludeIgnored *bool  `json:"includeIgnored"`
}

type filesContentParams struct {
	Space  string `json:"space"`
	Scope  string `json:"scope"`
	Target string `json:"target"`
	Path   string `json:"path"`
}
