package console

import (
	"context"
	"encoding/json"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// gitViewMethods 是界面查看 Git 的方法：目标、提交图、提交详情、工作区状态、文件两侧内容与变化通知。
// 全部只读，参数与结果形状与服务器接口一致。
var gitViewMethods = map[string]handler{
	"gitview.targets": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewTargetsWithResponse(ctx, p.Space)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.log": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewLogParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		params := &api.GitViewLogParams{Skip: p.Skip, Limit: p.Limit}
		if p.Target != "" {
			params.Target = &p.Target
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewLogWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.commit": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewCommitParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("commit", p.Commit); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewCommitWithResponse(ctx, p.Space, p.Commit)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.status": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewTargetParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("target", p.Target); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewStatusWithResponse(ctx, p.Space, &api.GitViewStatusParams{Target: p.Target})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.file": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewFileParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("side", p.Side); err != nil {
			return nil, err
		}
		if err := required("path", p.Path); err != nil {
			return nil, err
		}
		params := api.GitViewFileParams{Side: api.GitViewFileParamsSide(p.Side), Path: p.Path,
			Target: optionalString(p.Target), Commit: optionalString(p.Commit), OldPath: optionalString(p.OldPath)}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewFileWithResponse(ctx, p.Space, &params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.files": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewFilesParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("side", p.Side); err != nil {
			return nil, err
		}
		if len(p.Items) == 0 {
			return nil, &paramsError{msg: "缺少参数 items：至少要有一个文件"}
		}
		items := make([]api.GitFilesItem, 0, len(p.Items))
		for _, item := range p.Items {
			if err := required("items[].path", item.Path); err != nil {
				return nil, err
			}
			items = append(items, api.GitFilesItem{Path: item.Path, OldPath: optionalString(item.OldPath)})
		}
		body := api.GitFilesRequest{Side: api.GitFilesRequestSide(p.Side), Items: items,
			Target: optionalString(p.Target), Commit: optionalString(p.Commit)}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewFilesWithResponse(ctx, p.Space, body)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.changes": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewChangesParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("target", p.Target); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewChangesWithResponse(ctx, p.Space, &api.GitViewChangesParams{Target: p.Target, Since: p.Since})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
}

// gitViewTargetParams 是只带目标的方法参数，如 gitview.status。
type gitViewTargetParams struct {
	Space  string `json:"space"`
	Target string `json:"target"`
}

// gitViewLogParams 是 gitview.log 的参数。
type gitViewLogParams struct {
	Space  string `json:"space"`
	Target string `json:"target"`
	Skip   *int   `json:"skip"`
	Limit  *int   `json:"limit"`
}

// gitViewCommitParams 是 gitview.commit 的参数。
type gitViewCommitParams struct {
	Space  string `json:"space"`
	Commit string `json:"commit"`
}

// gitViewFileParams 是 gitview.file 的参数。
type gitViewFileParams struct {
	Space   string `json:"space"`
	Side    string `json:"side"`
	Target  string `json:"target"`
	Commit  string `json:"commit"`
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
}

// gitViewChangesParams 是 gitview.changes 的参数；since 缺省为 0。
type gitViewChangesParams struct {
	Space  string `json:"space"`
	Target string `json:"target"`
	Since  *int64 `json:"since"`
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// gitViewFilesParams 是 gitview.files 的参数。
type gitViewFilesParams struct {
	Space  string                   `json:"space"`
	Side   string                   `json:"side"`
	Target string                   `json:"target"`
	Commit string                   `json:"commit"`
	Items  []gitViewFilesParamsItem `json:"items"`
}

// gitViewFilesParamsItem 是批量里的一个文件。
type gitViewFilesParamsItem struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
}
