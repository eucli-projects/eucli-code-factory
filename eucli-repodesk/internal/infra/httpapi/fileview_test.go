package httpapi

import (
	"context"
	"testing"

	"eucli-repodesk/internal/api"
)

func TestFileViewEndpointsRequireService(t *testing.T) {
	s := New(Deps{}, "test")
	if _, err := s.SpaceFileTree(context.Background(), api.SpaceFileTreeRequestObject{
		Id:     "0123456789abcdef",
		Params: api.SpaceFileTreeParams{Scope: api.Space},
	}); err == nil {
		t.Fatal("未装配 fileview 服务时 SpaceFileTree 应报错")
	}
	if _, err := s.SpaceFileContent(context.Background(), api.SpaceFileContentRequestObject{
		Id:     "0123456789abcdef",
		Params: api.SpaceFileContentParams{Scope: api.Space, Path: "README.md"},
	}); err == nil {
		t.Fatal("未装配 fileview 服务时 SpaceFileContent 应报错")
	}
	if _, err := s.SaveSpaceFileContent(context.Background(), api.SaveSpaceFileContentRequestObject{
		Id:   "0123456789abcdef",
		Body: &api.SaveFileRequest{Scope: api.Space, Path: "README.md", Content: "hi"},
	}); err == nil {
		t.Fatal("未装配 fileview 服务时 SaveSpaceFileContent 应报错")
	}
}
