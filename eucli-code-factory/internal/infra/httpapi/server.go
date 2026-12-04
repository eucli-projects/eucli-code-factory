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
	"sort"
	"strings"

	"eucli-code-factory/internal/api"
	branchapp "eucli-code-factory/internal/branch/app"
	feedbackapp "eucli-code-factory/internal/feedback/app"
	gitviewapp "eucli-code-factory/internal/gitview/app"
	prapp "eucli-code-factory/internal/pr/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
	taskapp "eucli-code-factory/internal/task/app"
)

// Deps 汇集 HTTP 接口转交请求的用例。
type Deps struct {
	Spaces   *spaceapp.Service
	Branches *branchapp.Service
	Tasks    *taskapp.Service
	Feedback *feedbackapp.Service
	PRs      *prapp.Service
	GitView  *gitviewapp.Service
}

// Server 实现生成的严格服务器接口。
type Server struct {
	spaces   *spaceapp.Service
	branches *branchapp.Service
	tasks    *taskapp.Service
	feedback *feedbackapp.Service
	prs      *prapp.Service
	gitview  *gitviewapp.Service
	info     api.Ping
}

var _ api.StrictServerInterface = (*Server)(nil)

// New 创建 HTTP 接口。gitInfo 描述服务器所用的 git。
func New(d Deps, version, gitInfo string) *Server {
	return &Server{spaces: d.Spaces, branches: d.Branches, tasks: d.Tasks, feedback: d.Feedback, prs: d.PRs,
		gitview: d.GitView, info: api.Ping{Version: version, ApiVersion: api.APIVersion, Git: gitInfo}}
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
	return guard(want, routes), nil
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
	out := api.ListSpaces200JSONResponse{}
	for _, r := range list {
		out = append(out, registration(r))
	}
	return out, nil
}

func (s *Server) InitSpace(ctx context.Context, req api.InitSpaceRequestObject) (api.InitSpaceResponseObject, error) {
	reg, err := s.spaces.Init(ctx, req.Body.Source, req.Body.Parent)
	if err != nil {
		return nil, err
	}
	return api.InitSpace201JSONResponse(registration(reg)), nil
}

func (s *Server) RegisterSpace(_ context.Context, req api.RegisterSpaceRequestObject) (api.RegisterSpaceResponseObject, error) {
	reg, err := s.spaces.Register(req.Body.Path)
	if err != nil {
		return nil, err
	}
	return api.RegisterSpace200JSONResponse(registration(reg)), nil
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

func (s *Server) SpaceStatus(ctx context.Context, req api.SpaceStatusRequestObject) (api.SpaceStatusResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	st, err := s.branches.Status(ctx, id)
	if err != nil {
		return nil, err
	}
	out := api.Status{Id: st.ID, Root: st.Root, MainBranch: st.MainBranch, Problems: st.Problems,
		Branches: []api.BranchStatus{}}
	if out.Problems == nil {
		out.Problems = []string{}
	}
	if st.MainCommit != "" {
		mc := st.MainCommit
		out.MainCommit = &mc
	}
	for _, b := range st.Branches {
		out.Branches = append(out.Branches, api.BranchStatus{Name: b.Name, Instance: b.Instance, Worktree: b.Worktree,
			Ports: portList(b.Ports)})
	}
	return api.SpaceStatus200JSONResponse(out), nil
}

func (s *Server) Resolve(_ context.Context, req api.ResolveRequestObject) (api.ResolveResponseObject, error) {
	loc, err := s.spaces.Resolve(req.Body.Path)
	if err != nil {
		return nil, err
	}
	out := api.Location{Space: registration(loc.Registration), Area: api.LocationArea(loc.Area)}
	if loc.Area == spaceapp.AreaBranch {
		name := loc.Task + "/" + loc.Topic
		out.Branch = &name
	}
	return api.Resolve200JSONResponse(out), nil
}

func (s *Server) OpenBranch(ctx context.Context, req api.OpenBranchRequestObject) (api.OpenBranchResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	o, err := s.branches.Open(ctx, id, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	return api.OpenBranch201JSONResponse(api.OpenedBranch{Branch: o.Branch, Instance: o.Instance, Worktree: o.Worktree,
		Commit: o.Commit, Ports: portList(o.Ports), Files: nonNilStrings(o.Files)}), nil
}

func (s *Server) RetireBranch(ctx context.Context, req api.RetireBranchRequestObject) (api.RetireBranchResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	r, err := s.branches.Retire(ctx, id, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	return api.RetireBranch200JSONResponse(api.RetiredBranch{Branch: r.Branch, ReleasedPorts: portList(r.ReleasedPorts)}), nil
}

func (s *Server) RefreshPorts(ctx context.Context, req api.RefreshPortsRequestObject) (api.RefreshPortsResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	r, err := s.branches.RefreshPorts(ctx, id, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	changes := make([]api.PortChange, 0, len(r.Changes))
	for _, c := range r.Changes {
		pc := api.PortChange{Name: c.Name}
		if c.Old != 0 {
			old := c.Old
			pc.Old = &old
		}
		if c.New != 0 {
			n := c.New
			pc.New = &n
		}
		changes = append(changes, pc)
	}
	return api.RefreshPorts200JSONResponse(api.RefreshedPorts{Branch: r.Branch, Ports: portList(r.Ports),
		Changes: changes, Files: nonNilStrings(r.Files)}), nil
}

func registration(r space.Registration) api.Registration {
	return api.Registration{Id: r.ID.String(), Root: r.Root}
}

// portList 把端口表转成按端口名排列的列表。
func portList(ports map[string]int) []api.PortAssignment {
	out := make([]api.PortAssignment, 0, len(ports))
	for name, p := range ports {
		out = append(out, api.PortAssignment{Name: name, Port: p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func nonNilStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
