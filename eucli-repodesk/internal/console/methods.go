package console

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// handler 处理一个界面请求。参数是界面传来的原始 JSON，结果原样带回界面。
type handler func(ctx context.Context, s *Service, params json.RawMessage) (any, error)

// methods 是界面可以调用的方法表，由各模块的方法组拼成；同名方法在启动时即报错。
var methods = mergeMethods(spaceMethods, gitViewMethods, fileViewMethods, appearanceMethods, preferencesMethods, openFolderMethods)

func mergeMethods(groups ...map[string]handler) map[string]handler {
	all := map[string]handler{}
	for _, group := range groups {
		for name, h := range group {
			if _, ok := all[name]; ok {
				panic("控制台方法重复：" + name)
			}
			all[name] = h
		}
	}
	return all
}

// spaceMethods 是连接管理与仓库/开发空间登记、查询的方法组。
var spaceMethods = map[string]handler{
	"connection.get": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		return s.view(ctx)
	},
	"connection.save": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[saveParams](raw)
		if err != nil {
			return nil, err
		}
		saved, _, err := s.current()
		if err != nil {
			return nil, err
		}
		mode := ConnectionMode(strings.TrimSpace(p.Mode))
		if mode == "" {
			mode = ModeExternal
		}
		switch mode {
		case ModeBuiltin:
			if !s.builtinAvailable() {
				return nil, &paramsError{msg: "当前环境未附带内置 eucli-rdd 服务器"}
			}
			next := Connection{Mode: ModeBuiltin, Server: saved.Server, Key: saved.Key}
			if err := s.save(next); err != nil {
				return nil, err
			}
			return s.view(ctx)
		case ModeExternal:
			next := Connection{
				Mode:   ModeExternal,
				Server: strings.TrimSpace(p.Server),
				Key:    strings.TrimSpace(p.Key),
			}
			if err := rddclient.ValidateServer(next.Server); err != nil {
				return nil, &paramsError{msg: err.Error()}
			}
			if next.Key == "" {
				if saved.Key == "" {
					return nil, &paramsError{msg: "缺少参数 key：首次保存外部连接必须填写 Key"}
				}
				next.Key = saved.Key
			}
			if err := s.save(next); err != nil {
				return nil, err
			}
			return s.view(ctx)
		default:
			return nil, &paramsError{msg: fmt.Sprintf("不支持的连接模式 %q：应为 builtin 或 external", mode)}
		}
	},
	"server.ping": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.PingWithResponse(ctx)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.list": func(ctx context.Context, s *Service, _ json.RawMessage) (any, error) {
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.ListSpacesWithResponse(ctx)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.register": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[pathParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("path", p.Path); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.RegisterSpaceWithResponse(ctx, api.PathRequest{Path: p.Path})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.reorder": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[reorderParams](raw)
		if err != nil {
			return nil, err
		}
		if len(p.IDs) == 0 {
			return nil, &paramsError{msg: "缺少参数 ids：重排顺序不能为空"}
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.ReorderSpacesWithResponse(ctx, api.ReorderSpacesRequest{Ids: p.IDs})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.setIcon": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[setIconParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		if err := required("iconSvg", p.IconSVG); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.SetSpaceIconWithResponse(ctx, p.Space, api.SetSpaceIconRequest{IconSvg: p.IconSVG})
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.clearIcon": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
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
		resp, err := c.ClearSpaceIconWithResponse(ctx, p.Space)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
	"spaces.unregister": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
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
		resp, err := c.UnregisterSpaceWithResponse(ctx, p.Space)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		if resp.StatusCode() == http.StatusNoContent {
			return struct{}{}, nil
		}
		return rddclient.Expect[struct{}](resp.StatusCode(), resp.Body, nil, resp.JSONDefault)
	},
	"spaces.status": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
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
		resp, err := c.SpaceStatusWithResponse(ctx, p.Space)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		return rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	},
}

// saveParams 是 connection.save 的参数。
type saveParams struct {
	Mode   string `json:"mode"`
	Server string `json:"server"`
	Key    string `json:"key"`
}

// pathParams 是 spaces.register 的参数。
type pathParams struct {
	Path string `json:"path"`
}

// spaceParams 是只带仓库/开发空间 ID 的参数。
type spaceParams struct {
	Space string `json:"space"`
}

// reorderParams 是 spaces.reorder 的参数。
type reorderParams struct {
	IDs []string `json:"ids"`
}

// setIconParams 是 spaces.setIcon 的参数。
type setIconParams struct {
	Space   string `json:"space"`
	IconSVG string `json:"iconSvg"`
}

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

func required(name, value string) error {
	if value == "" {
		return &paramsError{msg: fmt.Sprintf("缺少参数 %s", name)}
	}
	return nil
}
