package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"eucli-code-factory/internal/api"
)

// httpTimeout 要大于服务器单次等待作业的上限。
const httpTimeout = 6 * time.Minute

func connect(cfg ClientConfig) (*api.ClientWithResponses, error) {
	return api.NewClientWithResponses(cfg.Server,
		api.WithHTTPClient(&http.Client{Timeout: httpTimeout}),
		api.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+cfg.Key)
			req.Header.Set(api.VersionHeader, api.APIVersion)
			return nil
		}))
}

// unreachable 把连接失败说明清楚。
func unreachable(server string, err error) error {
	return fmt.Errorf("无法连接服务器 %s：%w；请确认 eucli-cfd serve 正在运行", server, err)
}

// expect 取出期望的响应；服务器返回错误时转换为错误。
func expect[T any](status int, body []byte, ok *T, failure *api.Error) (*T, error) {
	if ok != nil {
		return ok, nil
	}
	if failure != nil {
		return nil, errors.New(failure.Error)
	}
	return nil, fmt.Errorf("服务器返回了意外的响应（%d）：%s", status, strings.TrimSpace(string(body)))
}
