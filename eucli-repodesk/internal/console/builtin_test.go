package console

import (
	"reflect"
	"testing"
)

func TestBuiltinServeArgsDefaultUsesServiceProfilePort(t *testing.T) {
	got := builtinServeArgs("/data/server", "")
	want := []string{"serve", "--data", "/data/server", "--watch-stdin"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("默认内置启动参数不应强行覆盖监听端口：got=%v want=%v", got, want)
	}
}

func TestBuiltinServeArgsWithExplicitOverride(t *testing.T) {
	got := builtinServeArgs("/data/server", "127.0.0.1:19371")
	want := []string{"serve", "--data", "/data/server", "--listen", "127.0.0.1:19371", "--watch-stdin"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("显式覆写监听地址时应透传 --listen：got=%v want=%v", got, want)
	}
}

func TestBuiltinServeArgsTrimsWhitespace(t *testing.T) {
	if got := builtinServeArgs("/data/server", "   \t "); !reflect.DeepEqual(got, []string{"serve", "--data", "/data/server", "--watch-stdin"}) {
		t.Fatalf("纯空白覆写应视为未指定：got=%v", got)
	}
	if got := builtinServeArgs("/data/server", "  127.0.0.1:19372  "); !reflect.DeepEqual(got, []string{"serve", "--data", "/data/server", "--listen", "127.0.0.1:19372", "--watch-stdin"}) {
		t.Fatalf("带首尾空白的显式地址应去空白后透传：got=%v", got)
	}
}
