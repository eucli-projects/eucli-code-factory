// miniadapter 是端到端测试用的迷你应用及其适配器：按适配器契约（contract = 2）实现全部命令，
// 实例是一个监听 EUCLI_CF_PORT_BASE 的 HTTP 服务，/hello 返回实例身份后缀，/baseline 读写基线数据。
//
// schema 版本由源码决定：工作树根部的 schema.txt 是源码的版本；没有它时应用没有 schema，
// schema-version 与 migrate 返回 not-applicable。build 把源码版本带进构建产物，
// schema-version 报告构建产物的版本。
//
// 基线脚本由工作树根部可选的 seed-spec.txt 驱动：第一行为版本标识（如 v1），后续每行为 key=value。
// 没有 seed-spec.txt 时 seed-version 与 seed 返回 not-applicable。
// seed 命令通过运行中实例的 HTTP 接口（GET/POST /baseline）全量幂等校准全部键值。
//
// 数据根中用几个文件留下可检查的事实：
//
//	schema.txt          数据的版本；迁移时写成构建产物的版本
//	data-v<版本>.txt     迁移到某个版本时写入的产物
//	migrations.txt      依次应用的迁移步骤
//	origin.txt          这份数据谱系的起点：迁移空数据根时为 empty，来自种子时保留种子中的值
//	started-from.txt    本次启动时数据来源：seed（启动前数据根已有数据）或 empty
//	started-version.txt 本次启动前的数据版本；启动前没有数据时为 none
//	baseline.json       通过产品 HTTP 接口写入的基线数据键值表
//	seed-runs.txt       每次在本数据根运行 seed 命令时追加一行，用于检验是否执行了校准
//
// test 检查数据的版本等于应用的版本，若存在 seed-spec.txt 则经 /baseline 核对全部键值，
// 并要求启动信息与工作树根可选的 expect-start.txt 一致。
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

// 数据根、构建产物与工作树中使用的文件名。
const (
	schemaFile         = "schema.txt" // 源码的 schema 版本、构建产物的版本、数据的版本
	seedSpecFile       = "seed-spec.txt"
	baselineFile       = "baseline.json"
	seedRunsFile       = "seed-runs.txt"
	originFile         = "origin.txt"
	startedFromFile    = "started-from.txt"
	startedVersionFile = "started-version.txt"
	migrationsFile     = "migrations.txt"
	expectStartFile    = "expect-start.txt" // 工作树根部可选：期望的启动来源与版本
	noVersion          = "none"
	anyVersion         = "any"
)

// 实例启动时数据来源的两种取值。
const (
	fromEmpty = "empty"
	fromSeed  = "seed"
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
	case "test":
		if err := test(); err != nil {
			failed(err.Error())
		}
		ok(nil)
	case "stop":
		stop()
	case "schema-version":
		version, applicable := productVersion()
		if !applicable {
			emit(map[string]any{"status": "not-applicable"}, 0)
		}
		ok(map[string]int{"version": version})
	case "migrate":
		version, applicable := productVersion()
		if !applicable {
			emit(map[string]any{"status": "not-applicable"}, 0)
		}
		must(migrateTo(version))
		ok(nil)
	case "seed-version":
		ver, _, applicable, err := readSeedSpec()
		must(err)
		if !applicable {
			emit(map[string]any{"status": "not-applicable"}, 0)
		}
		ok(map[string]string{"version": ver})
	case "seed":
		ver, items, applicable, err := readSeedSpec()
		must(err)
		if !applicable {
			emit(map[string]any{"status": "not-applicable"}, 0)
		}
		must(applySeed(ver, items))
		ok(nil)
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

// build 正式构建：写出构建产物，并把它对应的 schema 版本带进构建目录。
func build() {
	buildDir := os.Getenv("EUCLI_CF_BUILD_DIR")
	must(os.WriteFile(filepath.Join(buildDir, "app.txt"), []byte("built"), 0o644))
	if version, applicable := sourceVersion(); applicable {
		must(writeFile(filepath.Join(buildDir, schemaFile), strconv.Itoa(version)))
	}
	ok(nil)
}

// start 启动实例。数据根非空说明数据来自种子，否则从空数据开始；记下这两点后按协议把数据迁移到当前版本。
func start() {
	if version, applicable := productVersion(); applicable {
		from, previous := fromEmpty, noVersion
		if v, hasData := dataVersion(); hasData {
			from, previous = fromSeed, strconv.Itoa(v)
		}
		must(writeFile(filepath.Join(dataRoot(), startedFromFile), from))
		must(writeFile(filepath.Join(dataRoot(), startedVersionFile), previous))
		must(migrateTo(version))
	}
	self, err := os.Executable()
	must(err)
	cmd := exec.Command(self, "serve")
	must(cmd.Start())
	must(os.WriteFile(pidFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644))
	ok(map[string]int{"pid": cmd.Process.Pid})
}

func serve() {
	suffix := os.Getenv("EUCLI_CF_INSTANCE_SUFFIX")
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

// readSeedSpec 读取工作树中的 seed-spec.txt：第一行为版本，后续每行为 key=value。
func readSeedSpec() (ver string, items map[string]string, applicable bool, err error) {
	path := filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), seedSpecFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	items = map[string]string{}
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if ver == "" {
			ver = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return "", nil, false, fmt.Errorf("%s 格式错误：%q", path, line)
		}
		items[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if ver == "" {
		return "", nil, false, fmt.Errorf("%s 缺少版本行", path)
	}
	return ver, items, true, nil
}

// applySeed 通过运行中实例的 /baseline 接口全量幂等校准基线数据：已存在且一致的跳过，缺失或偏离的写入修正。
func applySeed(ver string, want map[string]string) error {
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
	return appendLine(filepath.Join(dataRoot(), seedRunsFile), ver)
}

// test 对运行中的实例执行实例测试。
func test() error {
	if _, err := os.Stat(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), "app.txt")); err != nil {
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
	if err := checkData(); err != nil {
		return err
	}
	return checkBaseline()
}

func checkBaseline() error {
	_, want, applicable, err := readSeedSpec()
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
// 单独添加任一文件时测试通过，两个一起才失败，用于覆盖合并队列的组合失败定位。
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

// checkData 检查实例数据：应用有 schema 时，数据版本必须等于应用的版本，启动信息必须与工作树的期望一致。
func checkData() error {
	version, applicable := productVersion()
	if !applicable {
		return nil
	}
	dir := dataRoot()
	data, hasData := dataVersion()
	if !hasData {
		return fmt.Errorf("数据根 %s 中没有 %s：实例没有迁移数据", dir, schemaFile)
	}
	if data != version {
		return fmt.Errorf("数据根的数据版本 %d 与应用版本 %d 不一致：请检查 schema-version 与 migrate 的实现", data, version)
	}
	from, err := readText(filepath.Join(dir, startedFromFile))
	if err != nil {
		return err
	}
	if from != fromEmpty && from != fromSeed {
		return fmt.Errorf("%s 中的实例数据来源 %q 不合法：应为 %s 或 %s", startedFromFile, from, fromEmpty, fromSeed)
	}
	previous, err := readText(filepath.Join(dir, startedVersionFile))
	if err != nil {
		return err
	}
	wantFrom, wantVersion, ok, err := expectStart()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if wantFrom != anyVersion && wantFrom != from {
		return fmt.Errorf("实例数据应来自 %s，实际来自 %s：请检查选用的种子", wantFrom, from)
	}
	if wantVersion != anyVersion && wantVersion != previous {
		return fmt.Errorf("实例数据启动时的版本应为 %s，实际为 %s：请检查选用的种子", wantVersion, previous)
	}
	return nil
}

// expectStart 读取工作树中登记的期望启动来源与版本；没有登记时 ok 为 false。
func expectStart() (from, version string, ok bool, err error) {
	text, err := readText(filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), expectStartFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	fields := strings.Fields(text)
	if len(fields) != 2 {
		return "", "", false, fmt.Errorf("%s 的内容应为“来源 版本”两个词，实际 %q", expectStartFile, text)
	}
	return fields[0], fields[1], true, nil
}

// readText 读取文件并去掉首尾空白；文件不存在时返回 fs.ErrNotExist。
func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// sourceVersion 返回工作树中源码的 schema 版本；没有 schema.txt 时应用没有 schema。
func sourceVersion() (version int, applicable bool) {
	version, applicable, err := readVersion(filepath.Join(os.Getenv("EUCLI_CF_WORKTREE"), schemaFile))
	must(err)
	return version, applicable
}

// productVersion 返回构建产物的 schema 版本；构建目录中没有 schema.txt 时应用没有 schema。
func productVersion() (version int, applicable bool) {
	version, applicable, err := readVersion(filepath.Join(os.Getenv("EUCLI_CF_BUILD_DIR"), schemaFile))
	must(err)
	return version, applicable
}

// dataVersion 返回数据根中数据的 schema 版本；还没有数据时 applicable 为 false。
func dataVersion() (version int, applicable bool) {
	version, applicable, err := readVersion(filepath.Join(dataRoot(), schemaFile))
	must(err)
	return version, applicable
}

// readVersion 读取文件中的非负整数版本；文件不存在时 applicable 为 false。
func readVersion(path string) (version int, applicable bool, err error) {
	text, err := readText(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	version, err = strconv.Atoi(text)
	if err != nil {
		return 0, false, fmt.Errorf("%s 中的版本 %q 不是整数：%w", path, text, err)
	}
	if version < 0 {
		return 0, false, fmt.Errorf("%s 中的版本 %d 不能为负", path, version)
	}
	return version, true, nil
}

// migrateTo 把数据根中的数据迁移到 target：逐个版本写入迁移产物与记录，数据比 target 新时失败。
// 空数据根迁移时记下这份数据的谱系起点为 empty；已经存在的数据（例如来自种子）保持原有记录。
func migrateTo(target int) error {
	dir := dataRoot()
	current, hasData := dataVersion()
	if hasData && current > target {
		return fmt.Errorf("数据根的数据版本 %d 高于应用的 schema 版本 %d：数据比应用新，请检查选用的种子与代码是否匹配",
			current, target)
	}
	if !hasData {
		if err := writeFile(filepath.Join(dir, originFile), fromEmpty); err != nil {
			return err
		}
	}
	for v := current + 1; v <= target; v++ {
		if err := writeFile(filepath.Join(dir, fmt.Sprintf("data-v%d.txt", v)), fmt.Sprintf("schema %d\n", v)); err != nil {
			return err
		}
		if err := appendLine(filepath.Join(dir, migrationsFile), fmt.Sprintf("migrate to %d", v)); err != nil {
			return err
		}
	}
	return writeFile(filepath.Join(dir, schemaFile), strconv.Itoa(target))
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

// appendLine 在文件末尾追加一行，文件不存在时创建。
func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("打开 %s 失败：%w", path, err)
	}
	defer f.Close()
	if _, err := fmt.Fprintln(f, line); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}
