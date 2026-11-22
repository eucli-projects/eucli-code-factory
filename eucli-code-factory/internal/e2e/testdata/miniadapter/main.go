// miniadapter 是端到端测试用的迷你应用及其适配器：按适配器契约（contract = 3）实现 7 条命令，
// 实例是一个监听 EUCLI_CF_PORT_BASE 的 HTTP 服务，/hello 返回实例身份后缀，/baseline 读写基线数据。
//
// 基线数据由工作树根部可选的 seed-spec.txt 驱动（每行 key=value）；没有它时 seed 返回 not-applicable。
// seed 命令通过运行中实例的 HTTP 接口（GET/POST /baseline）全量幂等生成与校准全部键值。
// test 检查构建产物、/hello、组合问题（x.txt 与 y.txt 同时存在）以及 seed-spec.txt 中声明的全部基线键值。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	seedSpecFile = "seed-spec.txt"
	baselineFile = "baseline.json"
	buildFlag    = "app.txt"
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
		build()
	case "start":
		start()
	case "serve":
		serve()
	case "health":
		if _, err := get("/health"); err != nil {
			failed("未就绪：" + err.Error())
		}
		ok(nil)
	case "seed":
		items, applicable, err := readSeedSpec()
		must(err)
		if !applicable {
			emit(map[string]any{"status": "not-applicable"}, 0)
		}
		must(applySeed(items))
		ok(nil)
	case "test":
		if err := test(); err != nil {
			failed(err.Error())
		}
		ok(nil)
	case "stop":
		stop()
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

func dataRoot() string { return os.Getenv("EUCLI_CF_DATA_ROOT") }

func pidFile() string { return filepath.Join(dataRoot(), "pid") }

// build 正式构建：把工作树中可选的 greeting.txt 带进构建产物，方便测试未提交改动的即时生效。
func build() {
	buildDir := os.Getenv("EUCLI_CF_BUILD_DIR")
	content := "built"
	if b, err := os.ReadFile(filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), "greeting.txt")); err == nil {
		content = strings.TrimSpace(string(b))
	}
	must(os.MkdirAll(buildDir, 0o755))
	must(os.WriteFile(filepath.Join(buildDir, buildFlag), []byte(content), 0o644))
	ok(nil)
}

func start() {
	must(os.MkdirAll(dataRoot(), 0o755))
	self, err := os.Executable()
	must(err)
	cmd := exec.Command(self, "serve")
	must(cmd.Start())
	must(os.WriteFile(pidFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644))
	ok(map[string]int{"pid": cmd.Process.Pid})
}

func serve() {
	suffix := os.Getenv("EUCLI_CF_INSTANCE_SUFFIX")
	greeting := "built"
	if b, err := os.ReadFile(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), buildFlag)); err == nil {
		greeting = strings.TrimSpace(string(b))
	}
	var mu sync.Mutex
	basePath := filepath.Join(dataRoot(), baselineFile)
	load := func() map[string]string {
		m := map[string]string{}
		if b, err := os.ReadFile(basePath); err == nil {
			_ = json.Unmarshal(b, &m)
		}
		return m
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("/hello", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, suffix) })
	mux.HandleFunc("/greeting", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, greeting) })
	mux.HandleFunc("/baseline", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(load())
		case http.MethodPost:
			var req struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			m := load()
			m[req.Key] = req.Value
			b, _ := json.Marshal(m)
			if err := os.WriteFile(basePath, b, 0o644); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	_ = http.ListenAndServe("127.0.0.1:"+os.Getenv("EUCLI_CF_PORT_BASE"), mux)
}

func stop() {
	data, err := os.ReadFile(pidFile())
	if errors.Is(err, fs.ErrNotExist) {
		ok(nil)
	}
	must(err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	must(err)
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
	for i := 0; i < 50; i++ {
		if _, err := get("/health"); err != nil {
			_ = os.Remove(pidFile())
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
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s 返回 %d：%s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return string(body), err
}

func postJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: time.Second}
	resp, err := client.Post("http://127.0.0.1:"+os.Getenv("EUCLI_CF_PORT_BASE")+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("POST %s 返回 %d：%s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// readSeedSpec 读取工作树中的 seed-spec.txt（每行 key=value）。不存在时返回 applicable=false。
func readSeedSpec() (items map[string]string, applicable bool, err error) {
	path := filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), seedSpecFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	items = map[string]string{}
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, false, fmt.Errorf("%s 格式错误：%q", path, line)
		}
		items[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return items, true, nil
}

// applySeed 通过运行中实例的 /baseline 接口全量幂等生成与校准基线数据。
func applySeed(want map[string]string) error {
	body, err := get("/baseline")
	if err != nil {
		return err
	}
	cur := map[string]string{}
	if err := json.Unmarshal([]byte(body), &cur); err != nil {
		return fmt.Errorf("解析 /baseline 失败：%w", err)
	}
	for k, v := range want {
		if cur[k] == v {
			continue
		}
		if err := postJSON("/baseline", map[string]string{"key": k, "value": v}); err != nil {
			return err
		}
	}
	return nil
}

// test 对运行中的实例执行正式回归测试。
func test() error {
	if _, err := os.Stat(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), buildFlag)); err != nil {
		return errors.New("找不到构建产物")
	}
	body, err := get("/hello")
	if err != nil {
		return err
	}
	if want := os.Getenv("EUCLI_CF_INSTANCE_SUFFIX"); body != want {
		return fmt.Errorf("实例返回 %q，应为 %q", body, want)
	}
	if err := checkCombination(); err != nil {
		return err
	}
	return checkBaseline()
}

func checkBaseline() error {
	want, applicable, err := readSeedSpec()
	if err != nil || !applicable {
		return err
	}
	body, err := get("/baseline")
	if err != nil {
		return err
	}
	got := map[string]string{}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		return fmt.Errorf("解析 /baseline 失败：%w", err)
	}
	for k, v := range want {
		if got[k] != v {
			return fmt.Errorf("基线数据 %s 应为 %q，实际 %q", k, v, got[k])
		}
	}
	return nil
}

// checkCombination 模拟“组合问题”：两个特定文件同时存在时测试失败。
func checkCombination() error {
	x := filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), "x.txt")
	y := filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), "y.txt")
	_, xerr := os.Stat(x)
	_, yerr := os.Stat(y)
	if xerr == nil && yerr == nil {
		return fmt.Errorf("x.txt 与 y.txt 不能同时存在：组合问题")
	}
	return nil
}
