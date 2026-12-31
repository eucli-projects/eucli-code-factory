// Package rddclient 连接 eucli-rdd：携带 Key 与接口版本发起请求，并把响应与连接失败转换为说明清楚的错误。命令行客户端与控制台后台共用。
package rddclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"eucli-repodesk/internal/api"
)

// DefaultTimeout 是单次请求的超时。所有操作同步执行，最慢的是创建开发空间时克隆源码仓库，上限按此留足。
const DefaultTimeout = 6 * time.Minute

// 本地高频并发轮询（如总览页多开发空间并发查询）需要足够大的单主机空闲连接池，
// 避免默认 MaxIdleConnsPerHost=2 导致每轮请求结束拆建连接、堆积大量 TIME_WAIT。
const (
	maxIdleConns        = 128
	maxIdleConnsPerHost = 64
	idleConnTimeout     = 90 * time.Second
)

func newHTTPClient(timeout time.Duration) *http.Client {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.MaxIdleConns = maxIdleConns
	transport.MaxIdleConnsPerHost = maxIdleConnsPerHost
	transport.IdleConnTimeout = idleConnTimeout
	return &http.Client{Timeout: timeout, Transport: transport}
}

// ValidateServer 校验服务器地址：必须是 http 或 https，且带主机。
func ValidateServer(server string) error {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("服务器地址 %q 不合法：应为 http://主机:端口", server)
	}
	return nil
}

// MaskKey 打码显示 Key：非合法 UTF-8 时全量打码（避免 U+FFFD 字节偶然回显原始前缀）；
// 合法 UTF-8 且不超过 4 个字符时全部打成 *；否则保留前 4 个字符，后接 8 个 *。
// 按 Unicode 码点截取，Key 含中文或 Emoji 时也不会截断在半个字符上。
func MaskKey(key string) string {
	if !utf8.ValidString(key) {
		n := len(key)
		if n > 8 {
			n = 8
		}
		return strings.Repeat("*", n)
	}
	runes := []rune(key)
	if len(runes) <= 4 {
		return strings.Repeat("*", len(runes))
	}
	return string(runes[:4]) + strings.Repeat("*", 8)
}

// New 创建调用服务器的客户端：每个请求携带 Authorization: Bearer <key> 与接口版本头。
func New(server, key string, timeout time.Duration) (*api.ClientWithResponses, error) {
	if err := ValidateServer(server); err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("Key 不能为空")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("请求超时 %s 不合法：必须大于 0", timeout)
	}
	return api.NewClientWithResponses(server,
		api.WithHTTPClient(newHTTPClient(timeout)),
		api.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+key)
			req.Header.Set(api.VersionHeader, api.APIVersion)
			return nil
		}))
}

// UnreachableError 表示连不上服务器。
type UnreachableError struct {
	Server string
	Err    error
}

// Error 说明连不上哪台服务器以及该怎么办。
func (e *UnreachableError) Error() string {
	return fmt.Sprintf("无法连接服务器 %s：%v；请确认 eucli-rdd serve 正在运行", e.Server, e.Err)
}

// Unwrap 返回原始错误。
func (e *UnreachableError) Unwrap() error { return e.Err }

// ServerError 表示服务器返回了错误响应（含意外响应）。
type ServerError struct {
	Status  int    // HTTP 状态码
	Message string // 给人看的原因
}

func (e *ServerError) Error() string { return e.Message }

// Unreachable 把连接失败包装为 *UnreachableError。
func Unreachable(server string, err error) error {
	return &UnreachableError{Server: server, Err: err}
}

// Expect 取出期望的响应；服务器返回错误时转换为 *ServerError。
func Expect[T any](status int, body []byte, ok *T, failure *api.Error) (*T, error) {
	if ok != nil {
		return ok, nil
	}
	if failure != nil {
		return nil, &ServerError{Status: status, Message: failure.Error}
	}
	return nil, &ServerError{Status: status,
		Message: fmt.Sprintf("服务器返回了意外的响应（%d）：%s", status, strings.TrimSpace(string(body)))}
}
