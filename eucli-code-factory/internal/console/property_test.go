package console

import (
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"eucli-code-factory/internal/infra/cfdclient"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

func TestPropertyErrorCodeClassification(t *testing.T) {
	r := newPropertyRand()
	statuses := []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusInternalServerError, http.StatusTeapot}
	inner := errors.New("boom")
	for i := 0; i < 1000; i++ {
		var err error
		var want string
		switch r.Intn(8) {
		case 0:
			err = &paramsError{msg: fmt.Sprintf("参数 %d", i)}
			want = "bad-params"
		case 1:
			err = &unknownMethodError{method: fmt.Sprintf("m-%d", i)}
			want = "unknown-method"
		case 2:
			err = errNotConfigured
			want = "not-configured"
		case 3:
			err = cfdclient.Unreachable("http://127.0.0.1:1", inner)
			want = "unreachable"
		case 4, 5:
			status := statuses[r.Intn(len(statuses))]
			err = &cfdclient.ServerError{Status: status, Message: "服务器错误"}
			if status == http.StatusUnauthorized {
				want = "unauthorized"
			} else {
				want = "server-error"
			}
		case 6:
			err = errors.New("随便一个错误")
			want = "internal"
		default:
			err = nil
			want = "internal"
		}
		// 包一层再判断，确认 errors.As 能穿过包装。
		wrapped := err
		if err != nil && r.Intn(2) == 0 {
			wrapped = fmt.Errorf("外层说明：%w", err)
		}
		if got := ErrorCode(wrapped); got != want {
			t.Fatalf("ErrorCode(%v) = %q，应为 %q", wrapped, got, want)
		}
	}
}

func TestPropertyConnectionViewMasksKey(t *testing.T) {
	r := newPropertyRand()
	keys := []string{
		"", "k", "abcd", "abcde", "0123456789abcdef", "密钥密钥密钥", "🙂🙂🙂🙂🙂", strings.Repeat("k", 200),
	}
	servers := []string{"", "http://127.0.0.1:9371", " https://example.com "}
	for i := 0; i < 500; i++ {
		connection := Connection{
			Mode:   ModeExternal,
			Server: servers[r.Intn(len(servers))],
			Key:    keys[r.Intn(len(keys))],
		}
		view := connection.View()
		wantConfigured := connection.Server != "" && connection.Key != ""
		if view.Configured != wantConfigured {
			t.Fatalf("Configured = %v，应为 %v", view.Configured, wantConfigured)
		}
		if view.Server != connection.Server {
			t.Fatalf("Server = %q，应为 %q", view.Server, connection.Server)
		}
		if view.KeyMasked != cfdclient.MaskKey(connection.Key) {
			t.Fatalf("KeyMasked = %q，应为 %q", view.KeyMasked, cfdclient.MaskKey(connection.Key))
		}
		if !utf8.ValidString(view.KeyMasked) {
			t.Fatalf("打码 Key 不是合法 UTF-8：%q", view.KeyMasked)
		}
		if hasSensitiveSuffix(connection.Key) && view.KeyMasked == connection.Key {
			t.Fatalf("ConnectionView 原样回显了 Key：%q", view.KeyMasked)
		}
	}
}

// hasSensitiveSuffix 判断 Key 第 4 个字符之后是否还有非掩码字符；
// 只有这种 Key 完整出现在界面上才算泄露。
func hasSensitiveSuffix(key string) bool {
	runes := []rune(key)
	if len(runes) <= 4 {
		return false
	}
	for _, r := range runes[4:] {
		if r != '*' {
			return true
		}
	}
	return false
}
