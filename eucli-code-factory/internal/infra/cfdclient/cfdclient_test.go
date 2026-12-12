package cfdclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"eucli-code-factory/internal/api"
)

func TestValidateServer(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:1", "https://h:2"} {
		if err := ValidateServer(ok); err != nil {
			t.Errorf("%s 应当通过：%v", ok, err)
		}
	}
	for _, bad := range []string{"127.0.0.1:1", "ftp://h", "http://"} {
		err := ValidateServer(bad)
		if err == nil {
			t.Errorf("%s 应当失败", bad)
		} else if want := "服务器地址 \"" + bad + "\" 不合法：应为 http://主机:端口"; err.Error() != want {
			t.Errorf("%s 的错误文案不对：%s", bad, err)
		}
	}
}

func TestMaskKey(t *testing.T) {
	cases := map[string]string{"": "", "abc": "***", "abcdef123456": "abcd********"}
	for key, want := range cases {
		if got := MaskKey(key); got != want {
			t.Errorf("MaskKey(%q) = %q，应为 %q", key, got, want)
		}
	}
	// 非 ASCII Key 曾按字节截取，会切在半个字符上产生非法 UTF-8。
	unicodeCases := map[string]string{
		"密钥":    "**",
		"密钥密钥":  "****",
		"密钥密钥密": "密钥密钥********",
		"🙂🙂🙂🙂🙂": "🙂🙂🙂🙂********",
	}
	for key, want := range unicodeCases {
		got := MaskKey(key)
		if got != want {
			t.Errorf("MaskKey(%q) = %q，应为 %q", key, got, want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("MaskKey(%q) = %q 不是合法 UTF-8", key, got)
		}
	}
}

func TestNewSetsHeaders(t *testing.T) {
	var gotAuth, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotVersion = r.Header.Get("Authorization"), r.Header.Get(api.VersionHeader)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1","apiVersion":"3","git":"git version 2.48.0"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "k", DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PingWithResponse(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer k" {
		t.Errorf("Authorization = %q，应为 %q", gotAuth, "Bearer k")
	}
	if gotVersion != api.APIVersion {
		t.Errorf("接口版本头 = %q，应为 %q", gotVersion, api.APIVersion)
	}
}

func TestNewRejectsBadArguments(t *testing.T) {
	cases := []struct {
		label   string
		server  string
		key     string
		timeout time.Duration
	}{
		{"地址不合法", "127.0.0.1:1", "k", DefaultTimeout},
		{"Key 为空", "http://127.0.0.1:1", "", DefaultTimeout},
		{"超时为 0", "http://127.0.0.1:1", "k", 0},
	}
	for _, c := range cases {
		if _, err := New(c.server, c.key, c.timeout); err == nil {
			t.Errorf("%s：应当报错", c.label)
		}
	}
}

func TestExpect(t *testing.T) {
	ok := &api.Ping{Version: "1"}
	got, err := Expect(http.StatusOK, nil, ok, nil)
	if err != nil || got != ok {
		t.Fatalf("ok 非空时应原样返回：%v，%v", got, err)
	}

	failure := &api.Error{Error: "Key 不正确"}
	_, err = Expect[api.Ping](http.StatusUnauthorized, nil, nil, failure)
	var serverErr *ServerError
	if !errors.As(err, &serverErr) || serverErr.Status != http.StatusUnauthorized || serverErr.Message != "Key 不正确" {
		t.Fatalf("服务器错误应转换为 *ServerError：%v", err)
	}

	_, err = Expect[string](http.StatusTeapot, []byte("  boom  "), nil, nil)
	if !errors.As(err, &serverErr) || serverErr.Status != http.StatusTeapot ||
		!strings.Contains(serverErr.Message, "418") || !strings.Contains(serverErr.Message, "boom") {
		t.Fatalf("意外响应应转换为 *ServerError 并说明状态码与正文：%v", err)
	}
}

func TestUnreachable(t *testing.T) {
	boom := errors.New("boom")
	err := Unreachable("http://x", boom)
	var unreachableErr *UnreachableError
	if !errors.As(err, &unreachableErr) {
		t.Fatalf("应当是 *UnreachableError：%v", err)
	}
	if !errors.Is(err, boom) {
		t.Errorf("应当能取出原始错误：%v", err)
	}
	if got, want := err.Error(), "无法连接服务器 http://x：boom；请确认 eucli-cfd serve 正在运行"; got != want {
		t.Errorf("错误文案 = %q，应为 %q", got, want)
	}
}

func TestNewConfiguresConnectionPool(t *testing.T) {
	hc := newHTTPClient(DefaultTimeout)
	tr, ok := hc.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("期望 *http.Transport，实际：%T", hc.Transport)
	}
	if tr.MaxIdleConnsPerHost < maxIdleConnsPerHost {
		t.Fatalf("MaxIdleConnsPerHost = %d，应不小于 %d", tr.MaxIdleConnsPerHost, maxIdleConnsPerHost)
	}

	// 验证多并发波次下能复用已建立的连接，而不是每波重新建连。
	var mu sync.Mutex
	addrs := map[string]struct{}{}
	gate := make(chan struct{})
	const concurrency = 12
	var inFirstWave int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		addrs[r.RemoteAddr] = struct{}{}
		inFirstWave++
		if inFirstWave == concurrency {
			close(gate)
		}
		mu.Unlock()
		<-gate
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1","apiVersion":"3","git":"git version 2.48.0"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "k", DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	runWave := func() {
		var wg sync.WaitGroup
		wg.Add(concurrency)
		for i := 0; i < concurrency; i++ {
			go func() {
				defer wg.Done()
				if _, err := c.PingWithResponse(context.Background()); err != nil {
					t.Errorf("Ping 失败：%v", err)
				}
			}()
		}
		wg.Wait()
	}
	runWave()
	afterFirst := len(addrs)
	runWave()
	if len(addrs) > afterFirst {
		t.Fatalf("第二波并发请求未复用连接池：第一波 %d 条连接，第二波后增至 %d 条", afterFirst, len(addrs))
	}
}
