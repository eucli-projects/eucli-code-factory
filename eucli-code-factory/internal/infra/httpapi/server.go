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
	"path/filepath"
	"strings"
	"time"

	"eucli-code-factory/internal/api"
	branchapp "eucli-code-factory/internal/branch/app"
	branch "eucli-code-factory/internal/branch/domain"
	feedbackapp "eucli-code-factory/internal/feedback/app"
	jobapp "eucli-code-factory/internal/job/app"
	job "eucli-code-factory/internal/job/domain"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
	prapp "eucli-code-factory/internal/pr/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
	taskapp "eucli-code-factory/internal/task/app"
)

// maxWait 是查询作业时单次等待的上限。
const maxWait = 300 * time.Second

// defaultJobLimit 是列出作业时缺省返回的条数。
const defaultJobLimit = 50

// Deps 汇集 HTTP 接口转交请求的用例。
type Deps struct {
	Spaces    *spaceapp.Service
	Branches  *branchapp.Service
	Tasks     *taskapp.Service
	Queue     *mergequeueapp.Service   // 查看合并队列状态
	Scheduler *mergequeueapp.Scheduler // 排队与执行一轮
	Jobs      *jobapp.Manager
	Feedback  *feedbackapp.Service
	PRs       *prapp.Service // PR 看板用例
}

// Server 实现生成的严格服务器接口。
type Server struct {
	spaces    *spaceapp.Service
	branches  *branchapp.Service
	tasks     *taskapp.Service
	queue     *mergequeueapp.Service
	scheduler *mergequeueapp.Scheduler
	jobs      *jobapp.Manager
	feedback  *feedbackapp.Service
	prs       *prapp.Service
	info      api.Ping
}

var _ api.StrictServerInterface = (*Server)(nil)

// New 创建 HTTP 接口。gitInfo 描述服务器所用的 git。
func New(d Deps, version, gitInfo string) *Server {
	return &Server{spaces: d.Spaces, branches: d.Branches, tasks: d.Tasks, queue: d.Queue, scheduler: d.Scheduler,
		jobs: d.Jobs, feedback: d.Feedback, prs: d.PRs,
		info: api.Ping{Version: version, ApiVersion: api.APIVersion, Git: gitInfo}}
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

func (s *Server) InitSpace(_ context.Context, req api.InitSpaceRequestObject) (api.InitSpaceResponseObject, error) {
	b := *req.Body
	repo, err := space.RepoNameFromSource(b.Source)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(b.Parent) {
		return nil, fmt.Errorf("目标目录 %s 不是绝对路径", b.Parent)
	}
	j, err := s.jobs.Submit(job.KindInit, "", filepath.Join(b.Parent, space.DirName(repo)),
		func(ctx context.Context) (any, error) {
			reg, err := s.spaces.Init(ctx, b.Source, b.Parent)
			if err != nil {
				return nil, err
			}
			return registration(reg), nil
		})
	if err != nil {
		return nil, err
	}
	resp, err := jobResponse(j)
	return api.InitSpace202JSONResponse{JobJSONResponse: resp}, err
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
		bs := api.BranchStatus{Name: b.Name, Slot: b.Slot, Suffix: b.Suffix, PortBase: b.PortBase, Worktree: b.Worktree}
		if b.DebugRunning {
			running := true
			bs.DebugRunning = &running
		}
		if v := b.LastVerify; v != nil {
			info := api.VerifyInfo{Commit: v.Commit, Result: api.VerifyInfoResult(v.Result), Time: v.Time}
			if v.Reason != "" {
				reason := v.Reason
				info.Reason = &reason
			}
			bs.LastVerify = &info
		}
		out.Branches = append(out.Branches, bs)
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

// branchJob 校验开发空间 ID 与分支名后提交分支作业。
func (s *Server) branchJob(rawID, rawBranch string, kind job.Kind,
	run func(ctx context.Context, id space.ID, name string) (any, error)) (api.JobJSONResponse, error) {
	id, err := space.ParseID(rawID)
	if err != nil {
		return api.JobJSONResponse{}, err
	}
	name, err := branch.ParseName(rawBranch)
	if err != nil {
		return api.JobJSONResponse{}, err
	}
	j, err := s.jobs.Submit(kind, id.String(), name.String(), func(ctx context.Context) (any, error) {
		return run(ctx, id, name.String())
	})
	if err != nil {
		return api.JobJSONResponse{}, err
	}
	return jobResponse(j)
}

func (s *Server) OpenBranch(_ context.Context, req api.OpenBranchRequestObject) (api.OpenBranchResponseObject, error) {
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindOpen, func(ctx context.Context, id space.ID, name string) (any, error) {
		return s.branches.Open(ctx, id, name)
	})
	if err != nil {
		return nil, err
	}
	return api.OpenBranch202JSONResponse{JobJSONResponse: j}, nil
}

func (s *Server) VerifyBranch(_ context.Context, req api.VerifyBranchRequestObject) (api.VerifyBranchResponseObject, error) {
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindVerify, func(ctx context.Context, id space.ID, name string) (any, error) {
		return s.branches.Verify(ctx, id, name)
	})
	if err != nil {
		return nil, err
	}
	return api.VerifyBranch202JSONResponse{JobJSONResponse: j}, nil
}

func (s *Server) RetireBranch(_ context.Context, req api.RetireBranchRequestObject) (api.RetireBranchResponseObject, error) {
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindRetire, func(ctx context.Context, id space.ID, name string) (any, error) {
		if err := s.branches.Retire(ctx, id, name); err != nil {
			return nil, err
		}
		return map[string]string{"branch": name}, nil
	})
	if err != nil {
		return nil, err
	}
	return api.RetireBranch202JSONResponse{JobJSONResponse: j}, nil
}

func (s *Server) BranchEnv(ctx context.Context, req api.BranchEnvRequestObject) (api.BranchEnvResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	env, err := s.branches.Env(ctx, id, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	return api.BranchEnv200JSONResponse(api.Env{Env: env}), nil
}

func (s *Server) SeedBranchData(_ context.Context, req api.SeedBranchDataRequestObject) (api.SeedBranchDataResponseObject, error) {
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindDataSeed, func(ctx context.Context, id space.ID, name string) (any, error) {
		return s.branches.DataSeed(ctx, id, name)
	})
	if err != nil {
		return nil, err
	}
	return api.SeedBranchData202JSONResponse{JobJSONResponse: j}, nil
}

func (s *Server) StartBranchInstance(_ context.Context, req api.StartBranchInstanceRequestObject) (api.StartBranchInstanceResponseObject, error) {
	withSeed := req.Body.Seed != nil && *req.Body.Seed
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindInstanceStart, func(ctx context.Context, id space.ID, name string) (any, error) {
		return s.branches.InstanceStart(ctx, id, name, withSeed)
	})
	if err != nil {
		return nil, err
	}
	return api.StartBranchInstance202JSONResponse{JobJSONResponse: j}, nil
}

func (s *Server) StopBranchInstance(_ context.Context, req api.StopBranchInstanceRequestObject) (api.StopBranchInstanceResponseObject, error) {
	j, err := s.branchJob(req.Id, req.Body.Branch, job.KindInstanceStop, func(ctx context.Context, id space.ID, name string) (any, error) {
		return s.branches.InstanceStop(ctx, id, name)
	})
	if err != nil {
		return nil, err
	}
	return api.StopBranchInstance202JSONResponse{JobJSONResponse: j}, nil
}

// ListJobs 按创建时间倒序列出最近的作业。
func (s *Server) ListJobs(_ context.Context, req api.ListJobsRequestObject) (api.ListJobsResponseObject, error) {
	f := job.Filter{Limit: defaultJobLimit}
	if req.Params.Space != nil {
		f.Space = *req.Params.Space
	}
	if req.Params.State != nil {
		f.State = job.StateFilter(*req.Params.State)
	}
	if req.Params.Limit != nil {
		f.Limit = *req.Params.Limit
	}
	list, err := s.jobs.List(f)
	if err != nil {
		return nil, err
	}
	items := make([]api.Job, 0, len(list))
	for _, j := range list {
		resp, err := jobResponse(j)
		if err != nil {
			return nil, err
		}
		items = append(items, api.Job(resp))
	}
	return api.ListJobs200JSONResponse(api.JobList{Items: items}), nil
}

func (s *Server) GetJob(ctx context.Context, req api.GetJobRequestObject) (api.GetJobResponseObject, error) {
	id := job.ID(req.Id)
	var j job.Job
	var err error
	if req.Params.Wait != nil && *req.Params.Wait > 0 {
		wait := min(time.Duration(*req.Params.Wait)*time.Second, maxWait)
		j, err = s.jobs.Wait(ctx, id, wait)
	} else {
		j, err = s.jobs.Get(id)
	}
	if err != nil {
		return nil, err
	}
	resp, err := jobResponse(j)
	return api.GetJob200JSONResponse{JobJSONResponse: resp}, err
}

func registration(r space.Registration) api.Registration {
	return api.Registration{Id: r.ID.String(), Root: r.Root}
}

func jobResponse(j job.Job) (api.JobJSONResponse, error) {
	out := api.Job{Id: string(j.ID), Kind: api.JobKind(j.Kind), State: api.JobState(j.State), Created: j.Created}
	optional := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	out.Space, out.Target, out.Reason = optional(j.Space), optional(j.Target), optional(j.Reason)
	if !j.Started.IsZero() {
		out.Started = &j.Started
	}
	if !j.Finished.IsZero() {
		out.Finished = &j.Finished
	}
	if len(j.Result) > 0 {
		var result map[string]any
		if err := json.Unmarshal(j.Result, &result); err != nil {
			return api.JobJSONResponse{}, fmt.Errorf("作业 %s 的结果不是 JSON 对象：%w", j.ID, err)
		}
		out.Result = &result
	}
	return api.JobJSONResponse(out), nil
}
