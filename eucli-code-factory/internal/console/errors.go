package console

import (
	"errors"
	"fmt"
	"net/http"

	"eucli-code-factory/internal/infra/cfdclient"
)

// errNotConfigured 表示还没有保存服务器连接。
var errNotConfigured = errors.New("还没有配置服务器连接，请先在连接设置中填写地址与 Key")

// paramsError 表示界面传来的参数不正确。
type paramsError struct{ msg string }

func (e *paramsError) Error() string { return "参数不正确：" + e.msg }

// unknownMethodError 表示请求了不存在的方法。
type unknownMethodError struct{ method string }

func (e *unknownMethodError) Error() string { return fmt.Sprintf("不认识的方法：%s", e.method) }

// ErrorCode 把错误归类，供界面区分处理。
func ErrorCode(err error) string {
	var params *paramsError
	var unknown *unknownMethodError
	var unreachable *cfdclient.UnreachableError
	var server *cfdclient.ServerError
	switch {
	case errors.As(err, &params):
		return "bad-params"
	case errors.As(err, &unknown):
		return "unknown-method"
	case errors.Is(err, errNotConfigured):
		return "not-configured"
	case errors.As(err, &unreachable):
		return "unreachable"
	case errors.As(err, &server) && server.Status == http.StatusUnauthorized:
		return "unauthorized"
	case errors.As(err, &server):
		return "server-error"
	default:
		return "internal"
	}
}
