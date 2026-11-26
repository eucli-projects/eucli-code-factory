package httpapi

import (
	"context"
	"errors"

	"eucli-code-factory/internal/api"
)

// PR 端点目前只是最小占位存根：保证生成的严格服务器接口可编译，
// 阶段 2 的 T04 会把它们替换为真实实现。
func (s *Server) ListPRs(context.Context, api.ListPRsRequestObject) (api.ListPRsResponseObject, error) {
	return nil, errors.New("PR 服务尚未装配")
}

func (s *Server) CreatePR(context.Context, api.CreatePRRequestObject) (api.CreatePRResponseObject, error) {
	return nil, errors.New("PR 服务尚未装配")
}

func (s *Server) GetPR(context.Context, api.GetPRRequestObject) (api.GetPRResponseObject, error) {
	return nil, errors.New("PR 服务尚未装配")
}

func (s *Server) UpdatePR(context.Context, api.UpdatePRRequestObject) (api.UpdatePRResponseObject, error) {
	return nil, errors.New("PR 服务尚未装配")
}
