package console

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// handler 处理一个界面请求。参数是界面传来的原始 JSON，结果原样带回界面。
type handler func(ctx context.Context, s *Service, params json.RawMessage) (any, error)

// methods 是界面可以调用的方法表。
var methods = map[string]handler{
	"connection.get": func(_ context.Context, s *Service, _ json.RawMessage) (any, error) {
		conn, _, err := s.current()
		if err != nil {
			return nil, err
		}
		return conn.View(), nil
	},
	"connection.save": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[saveParams](raw)
		if err != nil {
			return nil, err
		}
		next := Connection{Server: strings.TrimSpace(p.Server), Key: strings.TrimSpace(p.Key)}
		if err := cfdclient.ValidateServer(next.Server); err != nil {
			return nil, &paramsError{msg: err.Error()}
		}
		if next.Key == "" {
			conn, _, err := s.current()
			if err != nil {
				return nil, err
			}
			if conn.Key == "" {
				return nil, &paramsError{msg: "缺少参数 key：首次保存连接必须填写 Key"}
			}
			next.Key = conn.Key
		}
		if err := s.save(next); err != nil {
			return nil, err
		}
		return next.View(), nil
	},
	"server.ping": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.PingWithResponse(ctx)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.list": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListSpacesWithResponse(ctx)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.init": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[initParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("source", p.Source); err != nil {
			return nil, err
		}
		if err := required("parent", p.Parent); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.InitSpaceWithResponse(ctx, api.InitRequest{Source: p.Source, Parent: p.Parent})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"spaces.register": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[pathParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("path", p.Path); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.RegisterSpaceWithResponse(ctx, api.PathRequest{Path: p.Path})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.unregister": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.UnregisterSpaceWithResponse(ctx, p.Space)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		if resp.StatusCode() == http.StatusNoContent {
			return struct{}{}, nil
		}
		return cfdclient.Expect[struct{}](resp.StatusCode(), resp.Body, nil, resp.JSONDefault)
	},
	"spaces.status": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.SpaceStatusWithResponse(ctx, p.Space)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"branches.open": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.OpenBranchWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"branches.verify": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.VerifyBranchWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"branches.retire": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.RetireBranchWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"branches.seed": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.SeedBranchDataWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"branches.instanceStart": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[startInstanceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("branch", p.Branch); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		seed := p.Seed
		resp, err := c.StartBranchInstanceWithResponse(ctx, p.Space, api.InstanceStartRequest{Branch: p.Branch, Seed: &seed})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"branches.instanceStop": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.StopBranchInstanceWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"prs.list": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[listPRsParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		params := &api.ListPRsParams{}
		if p.Status != "" {
			status := api.ListPRsParamsStatus(p.Status)
			params.Status = &status
		}
		if p.Branch != "" {
			branch := p.Branch
			params.Branch = &branch
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListPRsWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"prs.create": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[createPRParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("branch", p.Branch); err != nil {
			return nil, err
		}
		if err := required("title", p.Title); err != nil {
			return nil, err
		}
		if err := required("description", p.Description); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.CreatePRWithResponse(ctx, p.Space,
			api.CreatePRRequest{Branch: p.Branch, Title: p.Title, Description: p.Description})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON201, resp.JSONDefault)
	},
	"prs.get": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[getPRParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("prId", p.PRID); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.GetPRWithResponse(ctx, p.Space, p.PRID)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"prs.update": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[updatePRParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("prId", p.PRID); err != nil {
			return nil, err
		}
		body := api.UpdatePRRequest{Title: p.Title, Description: p.Description, Sync: p.Sync, Note: p.Note}
		if p.Status != nil {
			status := api.UpdatePRRequestStatus(*p.Status)
			body.Status = &status
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.UpdatePRWithResponse(ctx, p.Space, p.PRID, body)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"queue.status": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.QueueStatusWithResponse(ctx, p.Space)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"queue.add": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := branchParamsOf(raw)
		if err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.EnqueueBranchWithResponse(ctx, p.Space, api.BranchRequest{Branch: p.Branch})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"queue.run": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.RunRoundWithResponse(ctx, p.Space)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	},
	"tasks.list": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[listTasksParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		params := &api.ListTasksParams{}
		if p.Status != "" {
			status := api.ListTasksParamsStatus(p.Status)
			params.Status = &status
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListTasksWithResponse(ctx, p.Space, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"tasks.create": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[createTaskParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("name", p.Name); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.CreateTaskWithResponse(ctx, p.Space, api.CreateTaskRequest{Name: p.Name})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON201, resp.JSONDefault)
	},
	"tasks.archive": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[archiveTaskParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("task", p.Task); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ArchiveTaskWithResponse(ctx, p.Space, api.ArchiveTaskRequest{Task: p.Task})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"jobs.list": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[listJobsParams](raw)
		if err != nil {
			return nil, err
		}
		params := &api.ListJobsParams{Space: p.Space, Limit: p.Limit}
		if p.State != nil {
			state := api.ListJobsParamsState(*p.State)
			params.State = &state
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListJobsWithResponse(ctx, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"jobs.get": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[jobParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("job", p.Job); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.GetJobWithResponse(ctx, p.Job, &api.GetJobParams{})
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"guides.list": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListGuidesWithResponse(ctx)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"guides.get": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[nameParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("name", p.Name); err != nil {
			return nil, err
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.GetGuideWithResponse(ctx, p.Name)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"feedback.list": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[listFeedbackParams](raw)
		if err != nil {
			return nil, err
		}
		params := &api.ListFeedbackParams{}
		if p.Status != "" {
			status := api.ListFeedbackParamsStatus(p.Status)
			params.Status = &status
		}
		if p.Kind != "" {
			kind := api.ListFeedbackParamsKind(p.Kind)
			params.Kind = &kind
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.ListFeedbackWithResponse(ctx, params)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"feedback.update": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[updateFeedbackParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("id", p.ID); err != nil {
			return nil, err
		}
		if err := required("status", p.Status); err != nil {
			return nil, err
		}
		body := api.UpdateFeedbackRequest{Status: api.UpdateFeedbackRequestStatus(p.Status)}
		if p.Note != "" {
			note := p.Note
			body.Note = &note
		}
		c, server, err := s.connected()
		if err != nil {
			return nil, err
		}
		resp, err := c.UpdateFeedbackWithResponse(ctx, p.ID, body)
		if err != nil {
			return nil, cfdclient.Unreachable(server, err)
		}
		return cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
}

// saveParams 是 connection.save 的参数。
type saveParams struct {
	Server string `json:"server"`
	Key    string `json:"key"`
}

// initParams 是 spaces.init 的参数。
type initParams struct {
	Source string `json:"source"`
	Parent string `json:"parent"`
}

// pathParams 是 spaces.register 的参数。
type pathParams struct {
	Path string `json:"path"`
}

// spaceParams 是只带开发空间的参数。
type spaceParams struct {
	Space string `json:"space"`
}

// branchParams 是分支类方法的共用参数。
type branchParams struct {
	Space  string `json:"space"`
	Branch string `json:"branch"`
}

// startInstanceParams 是 branches.instanceStart 的参数。
type startInstanceParams struct {
	Space  string `json:"space"`
	Branch string `json:"branch"`
	Seed   bool   `json:"seed"`
}

// listPRsParams 是 prs.list 的参数。
type listPRsParams struct {
	Space  string `json:"space"`
	Status string `json:"status"`
	Branch string `json:"branch"`
}

// createPRParams 是 prs.create 的参数。
type createPRParams struct {
	Space       string `json:"space"`
	Branch      string `json:"branch"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// getPRParams 是 prs.get 的参数。
type getPRParams struct {
	Space string `json:"space"`
	PRID  string `json:"prId"`
}

// updatePRParams 是 prs.update 的参数。
type updatePRParams struct {
	Space       string  `json:"space"`
	PRID        string  `json:"prId"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Sync        *bool   `json:"sync"`
	Status      *string `json:"status"`
	Note        *string `json:"note"`
}

// listTasksParams 是 tasks.list 的参数。
type listTasksParams struct {
	Space  string `json:"space"`
	Status string `json:"status"`
}

// createTaskParams 是 tasks.create 的参数。
type createTaskParams struct {
	Space string `json:"space"`
	Name  string `json:"name"`
}

// archiveTaskParams 是 tasks.archive 的参数。
type archiveTaskParams struct {
	Space string `json:"space"`
	Task  string `json:"task"`
}

// listJobsParams 是 jobs.list 的参数。
type listJobsParams struct {
	Space *string `json:"space"`
	State *string `json:"state"`
	Limit *int    `json:"limit"`
}

// jobParams 是 jobs.get 的参数。
type jobParams struct {
	Job string `json:"job"`
}

// nameParams 是只带名称的参数，如 guides.get。
type nameParams struct {
	Name string `json:"name"`
}

// listFeedbackParams 是 feedback.list 的参数。
type listFeedbackParams struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
}

// updateFeedbackParams 是 feedback.update 的参数。
type updateFeedbackParams struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

// decode 严格解码参数：空参数视为 {}；有未知字段或类型不对时返回 *paramsError。
func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	data := bytes.TrimSpace(raw)
	if len(data) == 0 {
		data = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, &paramsError{msg: err.Error()}
	}
	return v, nil
}

// required 检查必填参数非空。
func required(name, value string) error {
	if value == "" {
		return &paramsError{msg: fmt.Sprintf("缺少参数 %s", name)}
	}
	return nil
}

// branchParamsOf 解码分支类方法的共用参数并检查必填项。
func branchParamsOf(raw json.RawMessage) (branchParams, error) {
	p, err := decode[branchParams](raw)
	if err != nil {
		return p, err
	}
	if err := required("space", p.Space); err != nil {
		return p, err
	}
	if err := required("branch", p.Branch); err != nil {
		return p, err
	}
	return p, nil
}
