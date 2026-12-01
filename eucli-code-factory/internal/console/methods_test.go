package console

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
)

// recorded 是一次被假服务器收到的请求。
type recorded struct {
	Method  string
	Path    string
	Query   url.Values
	Body    string
	Auth    string
	Version string
}

// fakeServer 是按路径返回固定 JSON 并记录请求的假服务器。
type fakeServer struct {
	mu       sync.Mutex
	requests []recorded
	mux      *http.ServeMux
	srv      *httptest.Server
}

// newFakeServer 启动假服务器；用例用 handle 注册路径。
func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{mux: http.NewServeMux()}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body strings.Builder
		if r.Body != nil {
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("读取请求体失败：%v", err)
			}
			body.Write(data)
		}
		f.mu.Lock()
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(),
			Body: body.String(), Auth: r.Header.Get("Authorization"), Version: r.Header.Get(api.VersionHeader)})
		f.mu.Unlock()
		f.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// handle 为路径注册返回响应体与状态码的处理函数。
func (f *fakeServer) handle(path string, status int, body string) {
	f.mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if body != "" {
			_, _ = w.Write([]byte(body))
		}
	})
}

// last 返回最近一次收到的请求。
func (f *fakeServer) last(t *testing.T) recorded {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("假服务器没有收到任何请求")
	}
	return f.requests[len(f.requests)-1]
}

// newTestService 在临时目录中创建 Service，超时 5 秒。
func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml")), 5*time.Second)
}

// saveConn 保存连接，用例的前置步骤。
func saveConn(t *testing.T, s *Service, server, key string) {
	t.Helper()
	params, err := json.Marshal(saveParams{Server: server, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Call(context.Background(), "connection.save", params); err != nil {
		t.Fatalf("保存连接失败：%v", err)
	}
}

// sameJSON 判断两段 JSON 的内容是否相同（忽略字段顺序）。
func sameJSON(t *testing.T, got json.RawMessage, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("结果不是 JSON：%s", got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	gotData, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(gotData) == string(wantData)
}

// callJSON 执行方法并把结果编码为 JSON，便于与假服务器的响应比较。
func callJSON(t *testing.T, s *Service, method string, params any) (json.RawMessage, error) {
	t.Helper()
	var raw json.RawMessage
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		raw = data
	}
	result, err := s.Call(context.Background(), method, raw)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return data, nil
}

func TestNotConfigured(t *testing.T) {
	s := newTestService(t)
	_, err := s.Call(context.Background(), "spaces.list", nil)
	if code := ErrorCode(err); code != "not-configured" {
		t.Fatalf("未配置时应为 not-configured，实际 %s：%v", code, err)
	}
}

func TestSaveConnectionRejectsBadServer(t *testing.T) {
	s := newTestService(t)
	_, err := callJSON(t, s, "connection.save", saveParams{Server: "127.0.0.1:1", Key: "k"})
	if code := ErrorCode(err); code != "bad-params" {
		t.Fatalf("地址不合法时应为 bad-params，实际 %s：%v", code, err)
	}
}

func TestSaveConnectionRequiresKeyFirstTime(t *testing.T) {
	s := newTestService(t)
	_, err := callJSON(t, s, "connection.save", saveParams{Server: "http://127.0.0.1:47100"})
	if code := ErrorCode(err); code != "bad-params" || !strings.Contains(err.Error(), "首次保存连接必须填写 Key") {
		t.Fatalf("首次保存不带 key 时应为 bad-params 并说明原因，实际 %s：%v", code, err)
	}
}

func TestSaveThenGetConnection(t *testing.T) {
	s := newTestService(t)
	saveConn(t, s, "http://127.0.0.1:47100", "abcdef123456")
	data, err := callJSON(t, s, "connection.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var view ConnectionView
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	if !view.Configured || view.KeyMasked != "abcd********" {
		t.Fatalf("保存后应能从界面看到打码后的连接：%s", data)
	}
}

func TestSaveKeepsKeyAndSwitchesServer(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces", http.StatusOK, `[]`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "abcdef123456")
	if _, err := callJSON(t, s, "spaces.list", nil); err != nil {
		t.Fatal(err)
	}

	other := newFakeServer(t)
	other.handle("/v1/spaces", http.StatusOK, `[]`)
	saveConn(t, s, other.srv.URL, "")
	conn, _, err := s.current()
	if err != nil || conn.Key != "abcdef123456" || conn.Server != other.srv.URL {
		t.Fatalf("不带 key 再保存时应沿用原 Key 并换地址：%+v，%v", conn, err)
	}
	if _, err := callJSON(t, s, "spaces.list", nil); err != nil {
		t.Fatal(err)
	}
	other.last(t)
	f.mu.Lock()
	n := len(f.requests)
	f.mu.Unlock()
	if n != 1 {
		t.Fatalf("换地址后请求应发往新地址，旧地址收到 %d 次", n)
	}
}

func TestSpaceStatusForwardsRequest(t *testing.T) {
	f := newFakeServer(t)
	const body = `{"id":"abc","root":"E:/s/abc","mainBranch":"main","branches":[],"problems":[]}`
	f.handle("/v1/spaces/abc/status", http.StatusOK, body)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "abcdef123456")

	data, err := callJSON(t, s, "spaces.status", spaceParams{Space: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodGet || got.Path != "/v1/spaces/abc/status" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	if got.Auth != "Bearer abcdef123456" || got.Version != api.APIVersion {
		t.Fatalf("请求头不对：%q，%q", got.Auth, got.Version)
	}
	if !sameJSON(t, data, body) {
		t.Fatalf("结果应原样返回服务器响应：%s，应为 %s", data, body)
	}
}

func TestBranchMethodsForwardResults(t *testing.T) {
	cases := []struct {
		method, path string
		status       int
		body         string
	}{
		{"branches.open", "/v1/spaces/abc/branches/open", http.StatusCreated,
			`{"branch":"001-a/x","instance":"001-x","worktree":"E:/s/w","commit":"` + strings.Repeat("a", 40) + `","ports":[{"name":"web","port":20000}],"files":[".env.local"]}`},
		{"branches.retire", "/v1/spaces/abc/branches/retire", http.StatusOK,
			`{"branch":"001-a/x","releasedPorts":[{"name":"web","port":20000}]}`},
		{"branches.refreshPorts", "/v1/spaces/abc/branches/ports/refresh", http.StatusOK,
			`{"branch":"001-a/x","ports":[{"name":"web","port":20001}],"changes":[{"name":"web","old":20000,"new":20001}],"files":[".env.local"]}`},
	}
	for _, c := range cases {
		t.Run(c.method, func(t *testing.T) {
			f := newFakeServer(t)
			f.handle(c.path, c.status, c.body)
			s := newTestService(t)
			saveConn(t, s, f.srv.URL, "k")

			data, err := callJSON(t, s, c.method, branchParams{Space: "abc", Branch: "001-a/x"})
			if err != nil {
				t.Fatal(err)
			}
			got := f.last(t)
			if got.Method != http.MethodPost || got.Path != c.path {
				t.Fatalf("请求不对：%s %s", got.Method, got.Path)
			}
			var body api.BranchRequest
			if err := json.Unmarshal([]byte(got.Body), &body); err != nil || body.Branch != "001-a/x" {
				t.Fatalf("请求体不对：%s，%v", got.Body, err)
			}
			if !sameJSON(t, data, c.body) {
				t.Fatalf("结果应原样返回服务器响应：%s，应为 %s", data, c.body)
			}
		})
	}
}

const prBody = `{"id":"pr-001","branch":"001-a/x","commit":"abc123","title":"标题","description":"说明",` +
	`"status":"open","createdAt":"2026-11-19T09:00:00Z","updatedAt":"2026-11-19T09:00:00Z",` +
	`"branchExists":true,"headMatchesPR":true}`

func TestPRsListForwardsQuery(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc/prs", http.StatusOK, `{"items":[`+prBody+`]}`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	data, err := callJSON(t, s, "prs.list", listPRsParams{Space: "abc", Status: "all", Branch: "001-a/x"})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodGet || got.Path != "/v1/spaces/abc/prs" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	if got.Query.Get("status") != "all" || got.Query.Get("branch") != "001-a/x" {
		t.Fatalf("查询参数不对：%v", got.Query)
	}
	if !sameJSON(t, data, `{"items":[`+prBody+`]}`) {
		t.Fatalf("结果应原样返回服务器响应：%s", data)
	}
}

func TestPRsListOmitsEmptyFilters(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc/prs", http.StatusOK, `{"items":[]}`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	if _, err := callJSON(t, s, "prs.list", listPRsParams{Space: "abc"}); err != nil {
		t.Fatal(err)
	}
	if query := f.last(t).Query; len(query) != 0 {
		t.Fatalf("未传的过滤条件不应出现在查询中：%v", query)
	}
}

func TestPRsCreateForwardsBody(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc/prs", http.StatusCreated, prBody)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	data, err := callJSON(t, s, "prs.create", createPRParams{
		Space: "abc", Branch: "001-a/x", Title: "标题", Description: "说明",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodPost || got.Path != "/v1/spaces/abc/prs" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	var body api.CreatePRRequest
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Branch != "001-a/x" || body.Title != "标题" || body.Description != "说明" {
		t.Fatalf("请求体不对：%s", got.Body)
	}
	if !sameJSON(t, data, prBody) {
		t.Fatalf("结果应原样返回服务器响应：%s", data)
	}
}

func TestPRsGetForwardsPath(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc/prs/pr-001", http.StatusOK, prBody)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	data, err := callJSON(t, s, "prs.get", getPRParams{Space: "abc", PRID: "pr-001"})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodGet || got.Path != "/v1/spaces/abc/prs/pr-001" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	if !sameJSON(t, data, prBody) {
		t.Fatalf("结果应原样返回服务器响应：%s", data)
	}
}

func TestPRsUpdateForwardsBody(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc/prs/pr-001", http.StatusOK, prBody)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	title, status, sync, note := "新标题", "merged", true, "已合并"
	data, err := callJSON(t, s, "prs.update", updatePRParams{
		Space: "abc", PRID: "pr-001", Title: &title, Status: &status, Sync: &sync, Note: &note,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodPatch || got.Path != "/v1/spaces/abc/prs/pr-001" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	var body api.UpdatePRRequest
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Title == nil || *body.Title != "新标题" || body.Status == nil || *body.Status != api.UpdatePRRequestStatusMerged ||
		body.Sync == nil || !*body.Sync || body.Note == nil || *body.Note != "已合并" {
		t.Fatalf("请求体不对：%s", got.Body)
	}
	if body.Description != nil {
		t.Fatalf("未传的字段不应出现在请求体中：%s", got.Body)
	}
	if !sameJSON(t, data, prBody) {
		t.Fatalf("结果应原样返回服务器响应：%s", data)
	}
}

func TestPRsRequireParams(t *testing.T) {
	cases := []struct {
		method string
		raw    string
		want   string
	}{
		{"prs.list", `{}`, "缺少参数 space"},
		{"prs.create", `{"space":"abc","branch":"b","title":"t"}`, "缺少参数 description"},
		{"prs.create", `{"space":"abc","branch":"b","description":"d"}`, "缺少参数 title"},
		{"prs.create", `{"space":"abc","title":"t","description":"d"}`, "缺少参数 branch"},
		{"prs.get", `{"space":"abc"}`, "缺少参数 prId"},
		{"prs.get", `{"prId":"pr-001"}`, "缺少参数 space"},
		{"prs.update", `{"prId":"pr-001"}`, "缺少参数 space"},
		{"prs.update", `{"space":"abc"}`, "缺少参数 prId"},
	}
	s := newTestService(t)
	for _, c := range cases {
		_, err := s.Call(context.Background(), c.method, json.RawMessage(c.raw))
		if code := ErrorCode(err); code != "bad-params" || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s 应为 bad-params 并说明「%s」，实际 %s：%v", c.method, c.raw, c.want, code, err)
		}
	}
}

func TestUnauthorized(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces", http.StatusUnauthorized, `{"error":"Key 不正确"}`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	_, err := s.Call(context.Background(), "spaces.list", nil)
	if code := ErrorCode(err); code != "unauthorized" {
		t.Fatalf("401 应为 unauthorized，实际 %s：%v", code, err)
	}
	if err.Error() != "Key 不正确" {
		t.Fatalf("错误文案应原样沿用服务器原文：%q", err.Error())
	}
}

func TestServerError(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces", http.StatusBadRequest, `{"error":"接口版本不一致：客户端为 \"1\"，服务器为 \"2\""}`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	_, err := s.Call(context.Background(), "spaces.list", nil)
	if code := ErrorCode(err); code != "server-error" {
		t.Fatalf("其他错误响应应为 server-error，实际 %s：%v", code, err)
	}
}

func TestUnreachable(t *testing.T) {
	f := newFakeServer(t)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")
	f.srv.Close()

	_, err := s.Call(context.Background(), "spaces.list", nil)
	if code := ErrorCode(err); code != "unreachable" {
		t.Fatalf("连接失败应为 unreachable，实际 %s：%v", code, err)
	}
}

func TestUnknownMethod(t *testing.T) {
	s := newTestService(t)
	_, err := s.Call(context.Background(), "nope", nil)
	if code := ErrorCode(err); code != "unknown-method" {
		t.Fatalf("不认识的方法应为 unknown-method，实际 %s：%v", code, err)
	}
}

func TestRemovedMethods(t *testing.T) {
	s := newTestService(t)
	for _, method := range []string{"queue.status", "queue.add", "queue.run", "branches.verify", "branches.seed",
		"branches.instanceStart", "branches.instanceStop", "jobs.list", "jobs.get"} {
		if _, err := s.Call(context.Background(), method, nil); ErrorCode(err) != "unknown-method" {
			t.Errorf("已移除的 %s 应为 unknown-method，实际 %s：%v", method, ErrorCode(err), err)
		}
	}
}

func TestBadParams(t *testing.T) {
	s := newTestService(t)
	for _, raw := range []string{`{"space":"a","x":1}`, `{}`, `{"space":1}`} {
		_, err := s.Call(context.Background(), "spaces.status", json.RawMessage(raw))
		if code := ErrorCode(err); code != "bad-params" {
			t.Errorf("%s 应为 bad-params，实际 %s：%v", raw, code, err)
		}
	}
	_, err := s.Call(context.Background(), "spaces.status", json.RawMessage(`{}`))
	if !strings.Contains(err.Error(), "缺少参数 space") {
		t.Fatalf("缺必填参数时应说明缺哪个：%v", err)
	}
}

func TestUnregisterReturnsEmptyObject(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces/abc", http.StatusNoContent, "")
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	data, err := callJSON(t, s, "spaces.unregister", spaceParams{Space: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{}" {
		t.Fatalf("204 时应返回空对象，实际 %s", data)
	}
	got := f.last(t)
	if got.Method != http.MethodDelete || got.Path != "/v1/spaces/abc" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
}
