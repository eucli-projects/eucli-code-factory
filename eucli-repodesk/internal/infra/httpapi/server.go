// Package httpapi 是服务器的 HTTP 接口：实现由 api/openapi.yaml 生成的服务器接口，并校验 Key 与接口版本。
package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"

	"eucli-repodesk/internal/api"
	fileviewapp "eucli-repodesk/internal/fileview/app"
	gitviewapp "eucli-repodesk/internal/gitview/app"
	spaceapp "eucli-repodesk/internal/space/app"
	space "eucli-repodesk/internal/space/domain"
)

// Deps 汇集 HTTP 接口转交请求的用例。
type Deps struct {
	Spaces   *spaceapp.Service
	GitView  *gitviewapp.Service
	FileView *fileviewapp.Service
}

// Server 实现生成的严格服务器接口。
type Server struct {
	spaces   *spaceapp.Service
	gitview  *gitviewapp.Service
	fileview *fileviewapp.Service
	info     api.Ping
}

var _ api.StrictServerInterface = (*Server)(nil)

// New 创建 HTTP 接口。
func New(d Deps, version string) *Server {
	return &Server{
		spaces:   d.Spaces,
		gitview:  d.GitView,
		fileview: d.FileView,
		info:     api.Ping{Version: version, ApiVersion: api.APIVersion},
	}
}

// Handler 返回带 Key 与接口版本检查的 HTTP 处理器。keySHA256 是 Key 的 SHA-256 十六进制值。
func (s *Server) Handler(keySHA256 string) (http.Handler, error) {
	want, err := hex.DecodeString(keySHA256)
	if err != nil || len(want) != sha256.Size {
		return nil, fmt.Errorf("服务器配置中的 key-sha256 不合法")
	}
	strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, "请求格式错误："+err.Error())
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, err.Error())
		},
	})
	routes := api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, "请求格式错误："+err.Error())
		},
	})
	return guard(want, s.withRawFileRoutes(routes)), nil
}

// guard 校验 Key 与接口版本。
func guard(want []byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(token))
		if !ok || subtle.ConstantTimeCompare(sum[:], want) != 1 {
			writeError(w, http.StatusUnauthorized, "Key 不正确")
			return
		}
		if v := r.Header.Get(api.VersionHeader); v != api.APIVersion {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("接口版本不一致：客户端为 %q，服务器为 %q", v, api.APIVersion))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(api.Error{Error: msg})
}

// HashKey 返回 Key 的 SHA-256 十六进制值，服务器只保存这个值。
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// NewKey 由随机字节生成 Key。
func NewKey(random [32]byte) string { return hex.EncodeToString(random[:]) }

// ValidateListen 校验监听地址：协议规定只监听本机地址。
func ValidateListen(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return fmt.Errorf("监听地址 %q 不合法：应为 主机:端口", addr)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("监听地址 %q 不是本机地址：服务器只能监听 127.0.0.1、::1 或 localhost", addr)
	}
	return nil
}

func (s *Server) Ping(context.Context, api.PingRequestObject) (api.PingResponseObject, error) {
	return api.Ping200JSONResponse(s.info), nil
}

func (s *Server) ListSpaces(context.Context, api.ListSpacesRequestObject) (api.ListSpacesResponseObject, error) {
	list, err := s.spaces.List()
	if err != nil {
		return nil, err
	}
	out := make(api.ListSpaces200JSONResponse, 0, len(list))
	for _, r := range list {
		out = append(out, registration(r))
	}
	return out, nil
}

func (s *Server) RegisterSpace(_ context.Context, req api.RegisterSpaceRequestObject) (api.RegisterSpaceResponseObject, error) {
	reg, err := s.spaces.Register(req.Body.Path)
	if err != nil {
		return nil, err
	}
	return api.RegisterSpace200JSONResponse(registration(reg)), nil
}

func (s *Server) ReorderSpaces(_ context.Context, req api.ReorderSpacesRequestObject) (api.ReorderSpacesResponseObject, error) {
	ids := make([]space.ID, 0, len(req.Body.Ids))
	for _, raw := range req.Body.Ids {
		id, err := space.ParseID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	list, err := s.spaces.Reorder(ids)
	if err != nil {
		return nil, err
	}
	out := make(api.ReorderSpaces200JSONResponse, 0, len(list))
	for _, r := range list {
		out = append(out, registration(r))
	}
	return out, nil
}

func (s *Server) UnregisterSpace(_ context.Context, req api.UnregisterSpaceRequestObject) (api.UnregisterSpaceResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	if err := s.spaces.Unregister(id); err != nil {
		return nil, err
	}
	return api.UnregisterSpace204Response{}, nil
}

func (s *Server) SetSpaceIcon(_ context.Context, req api.SetSpaceIconRequestObject) (api.SetSpaceIconResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	reg, err := s.spaces.SetIcon(id, req.Body.IconSvg)
	if err != nil {
		return nil, err
	}
	return api.SetSpaceIcon200JSONResponse(registration(reg)), nil
}

func (s *Server) ClearSpaceIcon(_ context.Context, req api.ClearSpaceIconRequestObject) (api.ClearSpaceIconResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	reg, err := s.spaces.ClearIcon(id)
	if err != nil {
		return nil, err
	}
	return api.ClearSpaceIcon200JSONResponse(registration(reg)), nil
}

func (s *Server) SpaceStatus(ctx context.Context, req api.SpaceStatusRequestObject) (api.SpaceStatusResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	st, err := s.spaces.Status(ctx, id)
	if err != nil {
		return nil, err
	}
	out := api.Status{
		Id:         st.ID,
		Root:       st.Root,
		Kind:       api.SpaceKind(st.Kind),
		IconSvg:    optional(st.IconSVG),
		Repos:      make([]api.RepoStatus, 0, len(st.Repos)),
		RepoRoot:   st.RepoRoot,
		MainBranch: st.MainBranch,
		MainCommit: optional(st.MainCommit),
		Branches:   apiBranches(st.Branches),
		Problems:   nonNilStrings(st.Problems),
	}
	for _, repo := range st.Repos {
		out.Repos = append(out.Repos, api.RepoStatus{
			Id:         repo.ID,
			Name:       repo.Name,
			Root:       repo.Root,
			MainBranch: repo.MainBranch,
			MainCommit: optional(repo.MainCommit),
			Branches:   apiBranches(repo.Branches),
			Problems:   nonNilStrings(repo.Problems),
		})
	}
	return api.SpaceStatus200JSONResponse(out), nil
}

func apiBranches(in []space.BranchTarget) []api.BranchStatus {
	out := make([]api.BranchStatus, 0, len(in))
	for _, b := range in {
		out = append(out, api.BranchStatus{
			Name:       b.Name,
			Main:       b.Main,
			CheckedOut: b.CheckedOut,
			Detached:   optionalBool(b.Detached),
			Worktree:   optional(b.Worktree),
			Head:       optional(b.Head),
			Problem:    optional(b.Problem),
		})
	}
	return out
}

func (s *Server) Resolve(ctx context.Context, req api.ResolveRequestObject) (api.ResolveResponseObject, error) {
	loc, err := s.spaces.Resolve(ctx, req.Body.Path)
	if err != nil {
		return nil, err
	}
	out := api.Location{
		Space:  registration(loc.Registration),
		Area:   api.LocationArea(loc.Area),
		Repo:   optional(loc.Repo),
		Branch: optional(loc.Branch),
	}
	return api.Resolve200JSONResponse(out), nil
}

func registration(r space.Registration) api.Registration {
	reg := api.Registration{Id: r.ID.String(), Root: r.Root}
	if r.Kind != "" {
		k := api.SpaceKind(r.Kind)
		reg.Kind = &k
		rc := r.RepoCount
		reg.RepoCount = &rc
	}
	if r.ModifiedAt > 0 {
		ts := r.ModifiedAt
		reg.ModifiedAt = &ts
	}
	if r.IconSVG != "" {
		svg := r.IconSVG
		reg.IconSvg = &svg
	}
	return reg
}

func optionalBool(v bool) *bool {
	if !v {
		return nil
	}
	return &v
}

func nonNilStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
