// miniadapter 是端到端测试用的迷你应用及其适配器：按适配器契约实现全部命令，
// 实例是一个监听 EUCLI_CF_PORT_BASE 的 HTTP 服务，/hello 返回实例身份后缀。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		failed("缺少命令")
	}
	switch os.Args[1] {
	case "deps":
		must(os.MkdirAll(os.Getenv("EUCLI_CF_DEPS_DIR"), 0o755))
		ok(nil)
	case "build":
		must(os.WriteFile(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), "app.txt"), []byte("built"), 0o644))
		ok(nil)
	case "start":
		start()
	case "serve":
		serve()
	case "health":
		if _, err := get("/health"); err != nil {
			failed("未就绪：" + err.Error())
		}
		ok(nil)
	case "test":
		if _, err := os.Stat(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), "app.txt")); err != nil {
			failed("找不到构建产物")
		}
		body, err := get("/hello")
		if err != nil {
			failed(err.Error())
		}
		if want := os.Getenv("EUCLI_CF_INSTANCE_SUFFIX"); body != want {
			failed(fmt.Sprintf("实例返回 %q，应为 %q", body, want))
		}
		ok(nil)
	case "stop":
		stop()
	case "schema-version", "migrate":
		emit(map[string]any{"status": "not-applicable"}, 0)
	case "print-suffix":
		fmt.Print("suffix=" + os.Getenv("EUCLI_CF_INSTANCE_SUFFIX"))
	default:
		failed("未知命令 " + os.Args[1])
	}
}

func emit(v map[string]any, code int) {
	_ = json.NewEncoder(os.Stdout).Encode(v)
	os.Exit(code)
}

func ok(data any) {
	out := map[string]any{"status": "ok"}
	if data != nil {
		out["data"] = data
	}
	emit(out, 0)
}

func failed(reason string) { emit(map[string]any{"status": "failed", "reason": reason}, 1) }

func must(err error) {
	if err != nil {
		failed(err.Error())
	}
}

func pidFile() string { return filepath.Join(os.Getenv("EUCLI_CF_DATA_ROOT"), "pid") }

func start() {
	self, err := os.Executable()
	must(err)
	cmd := exec.Command(self, "serve")
	must(cmd.Start())
	must(os.WriteFile(pidFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644))
	ok(map[string]int{"pid": cmd.Process.Pid})
}

func serve() {
	suffix := os.Getenv("EUCLI_CF_INSTANCE_SUFFIX")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("/hello", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, suffix) })
	_ = http.ListenAndServe("127.0.0.1:"+os.Getenv("EUCLI_CF_PORT_BASE"), mux)
}

func stop() {
	data, err := os.ReadFile(pidFile())
	must(err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	must(err)
	p, err := os.FindProcess(pid)
	must(err)
	must(p.Kill())
	for i := 0; i < 50; i++ {
		if _, err := get("/health"); err != nil {
			ok(nil)
		}
		time.Sleep(100 * time.Millisecond)
	}
	failed("实例没有停止")
}

func get(path string) (string, error) {
	client := http.Client{Timeout: time.Second}
	resp, err := client.Get("http://127.0.0.1:" + os.Getenv("EUCLI_CF_PORT_BASE") + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}
