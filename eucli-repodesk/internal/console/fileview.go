package console

import (
	"context"
	"encoding/json"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// fileViewMethods 是界面浏览目录树、文件内容与实时保存的方法组。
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
			Repo:           optionalString(p.Repo),
			Scope:          api.FileScope(p.Scope),
			Target:         optionalString(p.Target),
			Path:           optionalString(p.Path),
			IncludeIgnored: p.IncludeIgnored,
		}
		resp, err := c.SpaceFileTreeWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
			Repo:   optionalString(p.Repo),
			Scope:  api.FileScope(p.Scope),
			Target: optionalString(p.Target),
			Path:   p.Path,
		}
		resp, err := c.SpaceFileContentWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"files.changes": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[filesChangesParams](raw)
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
		params := &api.SpaceFileChangesParams{
			Repo:   optionalString(p.Repo),
			Scope:  api.FileScope(p.Scope),
			Target: optionalString(p.Target),
			Since:  p.Since,
		}
		resp, err := c.SpaceFileChangesWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"files.save": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[filesSaveParams](raw)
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
		if p.Content == nil {
			return nil, &paramsError{msg: "缺少参数 content"}
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		body := api.SaveFileRequest{
			Repo:         optionalString(p.Repo),
			Scope:        api.FileScope(p.Scope),
			Target:       optionalString(p.Target),
			Path:         p.Path,
			Content:      *p.Content,
			ExpectedHash: optionalString(p.ExpectedHash),
			Force:        p.Force,
		}
		resp, err := c.SaveSpaceFileContentWithResponse(ctx, p.Space, body)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		if resp.JSON200 != nil {
			return resp.JSON200, nil
		}
		if resp.JSON409 != nil {
			return resp.JSON409, nil
		}
		return rddclient.Expect[api.FileSaveResult](resp.StatusCode(), resp.Body, nil, resp.JSONDefault)
	},
}

type filesTreeParams struct {
	Space          string `json:"space"`
	Repo           string `json:"repo"`
	Scope          string `json:"scope"`
	Target         string `json:"target"`
	Path           string `json:"path"`
	IncludeIgnored *bool  `json:"includeIgnored"`
}

type filesContentParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Scope  string `json:"scope"`
	Target string `json:"target"`
	Path   string `json:"path"`
}

type filesChangesParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Scope  string `json:"scope"`
	Target string `json:"target"`
	Since  *int64 `json:"since"`
}

type filesSaveParams struct {
	Space        string  `json:"space"`
	Repo         string  `json:"repo"`
	Scope        string  `json:"scope"`
	Target       string  `json:"target"`
	Path         string  `json:"path"`
	Content      *string `json:"content"`
	ExpectedHash string  `json:"expectedHash"`
	Force        *bool   `json:"force"`
}
