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

	"eucli-repodesk/internal/api"
)

type recorded struct {
	Method  string
	Path    string
	Query   url.Values
	Body    string
	Auth    string
	Version string
}

type fakeServer struct {
	mu       sync.Mutex
	requests []recorded
	mux      *http.ServeMux
	srv      *httptest.Server
}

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
		f.requests = append(f.requests, recorded{
			Method:  r.Method,
			Path:    r.URL.Path,
			Query:   r.URL.Query(),
			Body:    body.String(),
			Auth:    r.Header.Get("Authorization"),
			Version: r.Header.Get(api.VersionHeader),
		})
		f.mu.Unlock()
		f.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeServer) handle(path string, status int, body string) {
	f.mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if body != "" {
			_, _ = w.Write([]byte(body))
		}
	})
}

func (f *fakeServer) last(t *testing.T) recorded {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("假服务器没有收到任何请求")
	}
	return f.requests[len(f.requests)-1]
}

type fakeBuiltin struct {
	mu      sync.Mutex
	avail   bool
	conn    Connection
	started int
	stopped int
}

func (b *fakeBuiltin) Available() bool { return b.avail }

func (b *fakeBuiltin) EnsureRunning(context.Context) (Connection, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.started++
	return b.conn, nil
}

func (b *fakeBuiltin) Stop() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped++
	return nil
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml")), 5*time.Second)
}

func saveConn(t *testing.T, s *Service, server, key string) {
	t.Helper()
	params, err := json.Marshal(saveParams{Mode: string(ModeExternal), Server: server, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Call(context.Background(), "connection.save", params); err != nil {
		t.Fatalf("保存连接失败：%v", err)
	}
}

func sameJSON(t *testing.T, got json.RawMessage, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("结果不是 JSON：%s", got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	gotData, _ := json.Marshal(a)
	wantData, _ := json.Marshal(b)
	return string(gotData) == string(wantData)
}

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

func TestNotConfiguredWhenNoBuiltin(t *testing.T) {
	s := newTestService(t)
	_, err := s.Call(context.Background(), "spaces.list", nil)
	if code := ErrorCode(err); code != "not-configured" {
		t.Fatalf("无内置服务器且未配置时应为 not-configured，实际 %s：%v", code, err)
	}
}

func TestBuiltinModeAutoStartsAndSwitchesToExternalAndBack(t *testing.T) {
	builtinSrv := newFakeServer(t)
	builtinSrv.handle("/v1/ping", http.StatusOK, `{"version":"0.5.1","apiVersion":"6"}`)
	externalSrv := newFakeServer(t)
	externalSrv.handle("/v1/ping", http.StatusOK, `{"version":"9.9.9","apiVersion":"6"}`)

	fb := &fakeBuiltin{
		avail: true,
		conn:  Connection{Mode: ModeBuiltin, Server: builtinSrv.srv.URL, Key: "builtinkey123456"},
	}
	s := NewServiceWithBuiltin(NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml")), 5*time.Second, fb)

	// 无配置文件时默认直连内置服务器。
	viewRaw, err := callJSON(t, s, "connection.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var view ConnectionView
	if err := json.Unmarshal(viewRaw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Mode != ModeBuiltin || !view.Configured || !view.BuiltinAvailable || view.Server != builtinSrv.srv.URL || view.KeyMasked != "buil********" {
		t.Fatalf("内置模式默认视图不对：%+v", view)
	}
	pingRaw, err := callJSON(t, s, "server.ping", nil)
	if err != nil || !strings.Contains(string(pingRaw), `"0.5.1"`) {
		t.Fatalf("内置模式 ping 失败：%s, %v", pingRaw, err)
	}

	// 切换到外部服务器：应停止内置服务器并转发至外部服务器。
	extViewRaw, err := callJSON(t, s, "connection.save", saveParams{
		Mode:   string(ModeExternal),
		Server: externalSrv.srv.URL,
		Key:    "externalkey98765",
	})
	if err != nil {
		t.Fatal(err)
	}
	if fb.stopped != 1 {
		t.Fatalf("切到外部模式应停止内置服务器，stopped=%d", fb.stopped)
	}
	var extView ConnectionView
	if err := json.Unmarshal(extViewRaw, &extView); err != nil {
		t.Fatal(err)
	}
	if extView.Mode != ModeExternal || !extView.Configured || extView.Server != externalSrv.srv.URL || extView.KeyMasked != "exte********" {
		t.Fatalf("外部模式视图不对：%+v", extView)
	}
	extPingRaw, err := callJSON(t, s, "server.ping", nil)
	if err != nil || !strings.Contains(string(extPingRaw), `"9.9.9"`) {
		t.Fatalf("外部模式 ping 失败：%s, %v", extPingRaw, err)
	}

	// 切回内置服务器：保留已保存的外部地址/打码 Key，并重新连回内置服务器。
	backRaw, err := callJSON(t, s, "connection.save", saveParams{Mode: string(ModeBuiltin)})
	if err != nil {
		t.Fatal(err)
	}
	var backView ConnectionView
	if err := json.Unmarshal(backRaw, &backView); err != nil {
		t.Fatal(err)
	}
	if backView.Mode != ModeBuiltin || backView.Server != builtinSrv.srv.URL || backView.ExternalServer != externalSrv.srv.URL {
		t.Fatalf("切回内置模式视图不对：%+v", backView)
	}
}

func TestSaveConnectionRejectsBadInputs(t *testing.T) {
	s := newTestService(t)
	if _, err := callJSON(t, s, "connection.save", saveParams{Server: "127.0.0.1:1", Key: "k"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("地址不合法应为 bad-params：%v", err)
	}
	if _, err := callJSON(t, s, "connection.save", saveParams{Server: "http://127.0.0.1:47100"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("首次保存外部连接缺少 Key 应为 bad-params：%v", err)
	}
	if _, err := callJSON(t, s, "connection.save", saveParams{Mode: "builtin"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("无内置服务器时切到 builtin 应为 bad-params：%v", err)
	}
	if _, err := callJSON(t, s, "connection.save", saveParams{Mode: "weird"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("未知 mode 应为 bad-params：%v", err)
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
}

func TestSpaceStatusForwardsRequest(t *testing.T) {
	f := newFakeServer(t)
	const body = `{"id":"abc","root":"E:/s/abc","kind":"multi-repo","repos":[],"repoRoot":"E:/s/abc/app","mainBranch":"main","branches":[],"problems":[]}`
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

func TestErrorMappingsAndRemovedLegacyMethods(t *testing.T) {
	f := newFakeServer(t)
	f.handle("/v1/spaces", http.StatusUnauthorized, `{"error":"Key 不正确"}`)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "k")

	if _, err := s.Call(context.Background(), "spaces.list", nil); ErrorCode(err) != "unauthorized" {
		t.Fatalf("401 应为 unauthorized：%v", err)
	}

	f.srv.Close()
	if _, err := s.Call(context.Background(), "spaces.list", nil); ErrorCode(err) != "unreachable" {
		t.Fatalf("连接失败应为 unreachable：%v", err)
	}

	removed := []string{
		"spaces.init", "branches.open", "branches.retire", "branches.refreshPorts",
		"prs.list", "prs.create", "prs.get", "prs.update",
		"tasks.list", "tasks.create", "tasks.archive",
		"guides.list", "guides.get",
		"feedback.list", "feedback.update",
		"queue.status",
	}
	for _, method := range removed {
		if _, err := s.Call(context.Background(), method, nil); ErrorCode(err) != "unknown-method" {
			t.Errorf("已移除的 %s 应为 unknown-method，实际 %s：%v", method, ErrorCode(err), err)
		}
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
}

func TestSpacesReorderForwardsRequestAndRejectsEmpty(t *testing.T) {
	f := newFakeServer(t)
	const body = `[{"id":"0000000000000002","root":"E:/s/b","kind":"repo","repoCount":1,"modifiedAt":1700000002000},{"id":"0000000000000001","root":"E:/s/a","kind":"multi-repo","repoCount":2,"modifiedAt":1700000001000}]`
	f.handle("/v1/spaces/order", http.StatusOK, body)
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "abcdef123456")

	if _, err := callJSON(t, s, "spaces.reorder", reorderParams{}); ErrorCode(err) != "bad-params" {
		t.Fatalf("空 ids 应返回 bad-params：%v", err)
	}

	data, err := callJSON(t, s, "spaces.reorder", reorderParams{IDs: []string{"0000000000000002", "0000000000000001"}})
	if err != nil {
		t.Fatal(err)
	}
	got := f.last(t)
	if got.Method != http.MethodPut || got.Path != "/v1/spaces/order" {
		t.Fatalf("请求不对：%s %s", got.Method, got.Path)
	}
	if !strings.Contains(got.Body, `"0000000000000002"`) {
		t.Fatalf("请求体应包含目标顺序：%s", got.Body)
	}
	if !sameJSON(t, data, body) {
		t.Fatalf("结果应原样返回重排列表：%s", data)
	}
}

func TestSpacesSetAndClearIconForwardRequests(t *testing.T) {
	f := newFakeServer(t)
	const setBody = `{"id":"abc","root":"E:/s/a","kind":"repo","iconSvg":"<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"}`
	const clearBody = `{"id":"abc","root":"E:/s/a","kind":"repo"}`
	f.mux.HandleFunc("/v1/spaces/abc/icon", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			_, _ = w.Write([]byte(setBody))
			return
		}
		_, _ = w.Write([]byte(clearBody))
	})
	s := newTestService(t)
	saveConn(t, s, f.srv.URL, "abcdef123456")

	if _, err := callJSON(t, s, "spaces.setIcon", setIconParams{Space: "abc"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("空 iconSvg 应返回 bad-params：%v", err)
	}

	gotSet, err := callJSON(t, s, "spaces.setIcon", setIconParams{Space: "abc", IconSVG: "<svg></svg>"})
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.last(t); rec.Method != http.MethodPut || rec.Path != "/v1/spaces/abc/icon" {
		t.Fatalf("setIcon 请求不对：%s %s", rec.Method, rec.Path)
	}
	if !sameJSON(t, gotSet, setBody) {
		t.Fatalf("setIcon 响应不对：%s", gotSet)
	}

	gotClear, err := callJSON(t, s, "spaces.clearIcon", spaceParams{Space: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.last(t); rec.Method != http.MethodDelete || rec.Path != "/v1/spaces/abc/icon" {
		t.Fatalf("clearIcon 请求不对：%s %s", rec.Method, rec.Path)
	}
	if !sameJSON(t, gotClear, clearBody) {
		t.Fatalf("clearIcon 响应不对：%s", gotClear)
	}
}
