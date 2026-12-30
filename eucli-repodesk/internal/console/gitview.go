package console

import (
	"context"
	"encoding/json"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// gitViewMethods 是界面查看 Git 的方法：目标、提交图、提交详情、工作区状态、文件两侧内容与变化通知。
// 全部只读，参数与结果形状与服务器接口一致（支持多仓库目录内按 repo 选择子仓库）。
var gitViewMethods = map[string]handler{
	"gitview.targets": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewRepoParams](raw)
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
		resp, err := c.GitViewTargetsWithResponse(ctx, p.Space, &api.GitViewTargetsParams{
			Repo: optionalString(p.Repo),
		})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"gitview.log": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[gitViewLogParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		params := &api.GitViewLogParams{
			Repo:   optionalString(p.Repo),
			Target: optionalString(p.Target),
			Skip:   p.Skip,
			Limit:  p.Limit,
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewLogWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
		resp, err := c.GitViewCommitWithResponse(ctx, p.Space, p.Commit, &api.GitViewCommitParams{
			Repo: optionalString(p.Repo),
		})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
		resp, err := c.GitViewStatusWithResponse(ctx, p.Space, &api.GitViewStatusParams{
			Repo:   optionalString(p.Repo),
			Target: p.Target,
		})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
		params := api.GitViewFileParams{
			Repo:    optionalString(p.Repo),
			Side:    api.GitViewFileParamsSide(p.Side),
			Path:    p.Path,
			Target:  optionalString(p.Target),
			Commit:  optionalString(p.Commit),
			OldPath: optionalString(p.OldPath),
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewFileWithResponse(ctx, p.Space, &params)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
		body := api.GitFilesRequest{
			Repo:   optionalString(p.Repo),
			Side:   api.GitFilesRequestSide(p.Side),
			Items:  items,
			Target: optionalString(p.Target),
			Commit: optionalString(p.Commit),
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.GitViewFilesWithResponse(ctx, p.Space, body)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
		resp, err := c.GitViewChangesWithResponse(ctx, p.Space, &api.GitViewChangesParams{
			Repo:   optionalString(p.Repo),
			Target: p.Target,
			Since:  p.Since,
		})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
}

type gitViewRepoParams struct {
	Space string `json:"space"`
	Repo  string `json:"repo"`
}

type gitViewTargetParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Target string `json:"target"`
}

type gitViewLogParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Target string `json:"target"`
	Skip   *int   `json:"skip"`
	Limit  *int   `json:"limit"`
}

type gitViewCommitParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
}

type gitViewFileParams struct {
	Space   string `json:"space"`
	Repo    string `json:"repo"`
	Side    string `json:"side"`
	Target  string `json:"target"`
	Commit  string `json:"commit"`
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
}

type gitViewChangesParams struct {
	Space  string `json:"space"`
	Repo   string `json:"repo"`
	Target string `json:"target"`
	Since  *int64 `json:"since"`
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type gitViewFilesParams struct {
	Space  string                   `json:"space"`
	Repo   string                   `json:"repo"`
	Side   string                   `json:"side"`
	Target string                   `json:"target"`
	Commit string                   `json:"commit"`
	Items  []gitViewFilesParamsItem `json:"items"`
}

type gitViewFilesParamsItem struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
}
