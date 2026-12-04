// Package e2e 端到端测试：编译 eucli-cfd、eucli-cf 与控制台后台，用迷你仓库走完开分支、端口、PR 与退役。
package e2e

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"eucli-code-factory/internal/infra/tomlfile"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binaryDir != "" {
		_ = os.RemoveAll(binaryDir)
	}
	os.Exit(code)
}

var (
	buildOnce sync.Once
	binaryDir string
	buildErr  error
)

// binaries 编译三个程序并缓存结果，整个测试包只编译一次，返回程序所在目录；目录在测试结束时删除。
func binaries(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "eucli-cf-e2e-")
		if err != nil {
			buildErr = fmt.Errorf("创建编译输出目录失败：%w", err)
			return
		}
		binaryDir = dir
		buildErr = compile(dir)
	})
	if buildErr != nil {
		t.Fatalf("编译端到端测试用的程序失败：%v", buildErr)
	}
	return binaryDir
}

// compile 编译三个程序到 bin 目录。
func compile(bin string) error {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return err
	}
	targets := map[string]string{
		"eucli-cfd":        "./cmd/eucli-cfd",
		"eucli-cf":         "./cmd/eucli-cf",
		"eucli-cf-console": "./cmd/eucli-cf-console",
	}
	for name, pkg := range targets {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, exe(name)), pkg)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("编译 %s 失败：%w\n%s", name, err, out)
		}
	}
	return compileGitView(root, bin)
}

// compileGitView 编译 Git 视图子进程（Rust），放到 eucli-cfd 同目录：服务器启动时按同目录定位它。
// 构建目录放在 bin 下，随 bin 一起删除，不在工作树里留下产物。
func compileGitView(root, bin string) error {
	crate := filepath.Join(root, "..", "eucli-cfd-gitview")
	target := filepath.Join(bin, "cargo-target")
	cmd := exec.Command("cargo", "build", "--release", "--locked", "--target-dir", target)
	cmd.Dir = crate
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("编译 eucli-cfd-gitview 失败：%w\n%s", err, out)
	}
	built, err := os.ReadFile(filepath.Join(target, "release", exe("eucli-cfd-gitview")))
	if err != nil {
		return fmt.Errorf("读取 eucli-cfd-gitview 产物失败：%w", err)
	}
	return os.WriteFile(filepath.Join(bin, exe("eucli-cfd-gitview")), built, 0o755)
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, out)
	}
}

// gitOut 在 dir 下执行 git 并返回去掉首尾空白后的标准输出。
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s 失败：%v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readText 读取文本文件并把 CRLF 统一为 LF，失败时终止测试。检出时的换行转换与本机 git 配置有关，比较内容时忽略它。
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// 迷你应用的适配器：由被跟踪的模板生成被忽略的 .env.local，并改写被跟踪的 app.conf 中的端口。
const (
	adapterTOML = `contract = 4

[[render]]
template = ".env.example"
target = ".env.local"

[[replace]]
file = "app.conf"
match = 'listen = \d+'
value = "listen = {{port.web}}"
`
	envTemplate = "API_PORT={{port.api}}\nAPP_ID=miniapp-{{instance}}\nBRANCH={{branch}}\n"
	appConf     = "name = miniapp\nlisten = 8080\n"
)

// adapterFiles 返回带适配器的迷你应用文件。
func adapterFiles() map[string]string {
	return map[string]string{
		".dev-tools/adapter.toml": adapterTOML,
		".env.example":            envTemplate,
		"app.conf":                appConf,
	}
}

// sourceRepo 建立迷你应用的源仓库，主分支名为 trunk；files 中的文件一并写入初始提交。
func sourceRepo(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	repo := filepath.Join(dir, "miniapp")
	writeFile(t, filepath.Join(repo, "README.md"), "mini app\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), ".env.local\n")
	for path, content := range files {
		writeFile(t, filepath.Join(repo, path), content)
	}
	gitRun(t, repo, "init", "-q", "-b", "trunk")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-q", "-m", "init")
	return repo
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type harness struct {
	t          *testing.T
	bin        string
	base       string
	data       string
	clientConf string
	env        []string
	ports      [2]int // 服务器分配端口的范围
	server     *exec.Cmd
	logFile    *os.File
}

// newHarness 编译程序、初始化并启动服务器，返回配置好的 harness。
// 服务器的端口范围换成一段本机空闲的端口块；服务器在测试结束时被结束，测试失败时打印服务器日志。
func newHarness(t *testing.T) *harness {
	t.Helper()
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	base := t.TempDir()
	bin := binaries(t)
	h := &harness{t: t, bin: bin, base: base, data: filepath.Join(base, "server"),
		clientConf: filepath.Join(base, "client.toml"),
		env:        append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))}

	listen := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	setup := exec.Command(filepath.Join(bin, exe("eucli-cfd")), "setup", "--data", h.data, "--listen", listen)
	out, err := setup.Output()
	if err != nil {
		t.Fatalf("setup 失败：%v\n%s", err, out)
	}
	var setupResult map[string]string
	if err := json.Unmarshal(out, &setupResult); err != nil || setupResult["key"] == "" {
		t.Fatalf("setup 输出不对：%s", out)
	}
	h.useFreePortRange()
	h.startServer()
	t.Cleanup(h.stopServer)

	h.cli(base, "client", "set", "server", "http://"+listen)
	h.cli(base, "client", "set", "key", setupResult["key"])
	h.waitReady()
	return h
}

func (h *harness) startServer() {
	h.t.Helper()
	h.server = exec.Command(filepath.Join(h.bin, exe("eucli-cfd")), "serve", "--data", h.data)
	h.server.Env = h.env
	logFile, err := os.OpenFile(filepath.Join(h.base, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		h.t.Fatal(err)
	}
	h.logFile = logFile
	h.server.Stderr = logFile
	if err := h.server.Start(); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) stopServer() {
	if h.server == nil {
		return
	}
	_ = h.server.Process.Kill()
	_ = h.server.Wait()
	_ = h.logFile.Close()
	h.server = nil
	if h.t.Failed() {
		log, _ := os.ReadFile(filepath.Join(h.base, "server.log"))
		h.t.Logf("服务器日志：\n%s", log)
	}
}

// restartServer 重启服务器，用于让服务器重新读取改写过的数据。
func (h *harness) restartServer() {
	h.t.Helper()
	h.stopServer()
	h.startServer()
	h.waitReady()
}

func (h *harness) waitReady() {
	h.t.Helper()
	for i := 0; i < 100; i++ {
		if code, _ := h.cliRaw(h.base, "ping"); code == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_, p := h.cli(h.base, "ping")
	h.t.Fatalf("服务器没有就绪：%v", p)
}

// 端口块探测范围与规模：每个测试的服务器独占一段端口，避免并发运行的 e2e 互相争抢。
const (
	portBlockMin  = 31000
	portBlockMax  = 48000
	portBlockSize = 200
)

// useFreePortRange 把服务器配置的端口范围换成一段本机空闲的端口块。
func (h *harness) useFreePortRange() {
	h.t.Helper()
	from, ok := freePortBlock()
	if !ok {
		h.t.Fatalf("在 %d..%d 之间找不到空闲的端口块", portBlockMin, portBlockMax)
	}
	h.ports = [2]int{from, from + portBlockSize - 1}
	content := fmt.Sprintf("format = 2\n\n[ports]\nfrom = %d\nto = %d\n", h.ports[0], h.ports[1])
	writeFile(h.t, filepath.Join(h.data, "server.toml"), content)
}

// claimedPortBlocks 记录本进程已分配的端口块，避免同一进程内的多个服务器重叠。
var claimedPortBlocks = struct {
	sync.Mutex
	used map[int]bool
}{used: map[int]bool{}}

// freePortBlock 随机挑选一段整块都能在 127.0.0.1 上监听的端口块并登记占用；找不到时报告 false。
func freePortBlock() (int, bool) {
	claimedPortBlocks.Lock()
	defer claimedPortBlocks.Unlock()
	candidates := (portBlockMax-portBlockMin)/portBlockSize + 1
	offset := rand.IntN(candidates)
	for i := 0; i < candidates; i++ {
		from := portBlockMin + ((offset+i)%candidates)*portBlockSize
		if from+portBlockSize > portBlockMax || claimedPortBlocks.used[from] {
			continue
		}
		if listenableBlock(from, from+portBlockSize) {
			claimedPortBlocks.used[from] = true
			return from, true
		}
	}
	return 0, false
}

// listenableBlock 判断 [from, to) 内的端口能否逐个在 127.0.0.1 上监听。
func listenableBlock(from, to int) bool {
	var listeners []net.Listener
	defer func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}()
	for p := from; p < to; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			return false
		}
		listeners = append(listeners, l)
	}
	return true
}

// newSpace 建立迷你应用的源仓库（files 中的文件写入初始提交）并创建开发空间，返回开发空间根目录与源码仓库路径。
func (h *harness) newSpace(name string, files map[string]string) (root, repo string) {
	h.t.Helper()
	src := sourceRepo(h.t, filepath.Join(h.base, name), files)
	parent := filepath.Join(h.base, name, "spaces")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		h.t.Fatal(err)
	}
	reg := h.succeeded(parent, "init", src)
	root, _ = reg["root"].(string)
	if root == "" {
		h.t.Fatalf("创建开发空间的结果里没有根目录：%v", reg)
	}
	for _, p := range []string{"runtime", "shared"} {
		if _, err := os.Stat(filepath.Join(root, p)); !os.IsNotExist(err) {
			h.t.Fatalf("开发空间不应再生成 %s：%v", p, err)
		}
	}
	return root, filepath.Join(root, filepath.Base(src))
}

// cli 在 dir 下执行 eucli-cf，返回退出码与解析后的 JSON 输出。
func (h *harness) cli(dir string, args ...string) (int, map[string]any) {
	h.t.Helper()
	code, out := h.cliRaw(dir, args...)
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		h.t.Fatalf("eucli-cf %s 的输出不是 JSON 对象：%s", strings.Join(args, " "), out)
	}
	return code, v
}

func (h *harness) cliRaw(dir string, args ...string) (int, string) {
	h.t.Helper()
	cmd := exec.Command(filepath.Join(h.bin, exe("eucli-cf")), append([]string{"--config", h.clientConf}, args...)...)
	cmd.Dir = dir
	cmd.Env = h.env
	out, err := cmd.Output()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		h.t.Fatalf("运行 eucli-cf 失败：%v", err)
	}
	return code, string(out)
}

// succeeded 执行命令并要求成功，返回 JSON 结果。
func (h *harness) succeeded(dir string, args ...string) map[string]any {
	h.t.Helper()
	code, v := h.cli(dir, args...)
	if code != 0 {
		h.t.Fatalf("eucli-cf %s 应当成功：%v", strings.Join(args, " "), v)
	}
	return v
}

// failed 执行命令并要求失败，返回失败原因。
func (h *harness) failed(dir string, args ...string) string {
	h.t.Helper()
	code, v := h.cli(dir, args...)
	if code == 0 {
		h.t.Fatalf("eucli-cf %s 应当失败：%v", strings.Join(args, " "), v)
	}
	reason, _ := v["reason"].(string)
	if strings.TrimSpace(reason) == "" {
		h.t.Fatalf("命令失败时应给出原因：%v", v)
	}
	return reason
}

// connection 返回测试服务器的地址与 Key（读自 harness 的客户端配置文件）。
func (h *harness) connection() (server, key string) {
	h.t.Helper()
	var c struct {
		Server string `toml:"server"`
		Key    string `toml:"key"`
	}
	if err := tomlfile.Read(h.clientConf, &c); err != nil {
		h.t.Fatal(err)
	}
	return c.Server, c.Key
}

// openBranch 开分支并返回它的工作树路径。
func (h *harness) openBranch(root, name string) string {
	h.t.Helper()
	opened := h.succeeded(root, "branch", "new", name)
	worktree, _ := opened["worktree"].(string)
	if worktree == "" {
		h.t.Fatalf("开分支 %s 的结果里没有工作树：%v", name, opened)
	}
	return worktree
}

// commitFile 在工作树中写入并提交一个文件。
func (h *harness) commitFile(worktree, path, content string) {
	h.t.Helper()
	writeFile(h.t, filepath.Join(worktree, path), content)
	gitRun(h.t, worktree, "add", "--", path)
	gitRun(h.t, worktree, "commit", "-q", "-m", "添加 "+path)
}

// head 返回工作树当前的提交号。
func (h *harness) head(worktree string) string {
	h.t.Helper()
	return gitOut(h.t, worktree, "rev-parse", "HEAD")
}

// portsOf 把结果里的端口列表转成 端口名 → 端口。
func portsOf(t *testing.T, v any) map[string]int {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("端口列表格式不对：%v", v)
	}
	out := map[string]int{}
	for _, item := range list {
		m := item.(map[string]any)
		out[m["name"].(string)] = int(m["port"].(float64))
	}
	return out
}

// TestMainline 覆盖主线：开分支时按适配器分配端口、生成与改写文件；多个分支端口互不相同；
// 有未提交改动也能直接退役，退役释放端口；所有端口都落在服务器配置的范围内。
func TestMainline(t *testing.T) {
	h := newHarness(t)
	root, repo := h.newSpace("mainline", adapterFiles())

	opened := h.succeeded(root, "branch", "new", "001-demo/hello")
	if opened["instance"] != "001-hello" || opened["commit"] != h.head(repo) {
		t.Fatalf("开分支结果不对：%v", opened)
	}
	worktree := opened["worktree"].(string)
	ports := portsOf(t, opened["ports"])
	if len(ports) != 2 || ports["web"] == ports["api"] {
		t.Fatalf("应为 web 与 api 各分配一个端口：%v", ports)
	}
	for name, p := range ports {
		if p < h.ports[0] || p > h.ports[1] {
			t.Fatalf("端口 %s=%d 应落在服务器配置的范围 %v 内", name, p, h.ports)
		}
	}
	wantEnv := fmt.Sprintf("API_PORT=%d\nAPP_ID=miniapp-001-hello\nBRANCH=001-demo/hello\n", ports["api"])
	if got := readText(t, filepath.Join(worktree, ".env.local")); got != wantEnv {
		t.Fatalf(".env.local = %q，应为 %q", got, wantEnv)
	}
	if got := readText(t, filepath.Join(worktree, "app.conf")); got != fmt.Sprintf("name = miniapp\nlisten = %d\n", ports["web"]) {
		t.Fatalf("app.conf = %q", got)
	}
	if got := readText(t, filepath.Join(repo, "app.conf")); got != appConf {
		t.Fatalf("main 是事实源，不应被改写：%q", got)
	}

	// 第二个分支拿到不同的端口。
	other := h.succeeded(root, "branch", "new", "002-demo/other")
	otherPorts := portsOf(t, other["ports"])
	for name := range ports {
		if otherPorts[name] == ports[name] {
			t.Fatalf("不同分支的端口应不同：%v 与 %v", ports, otherPorts)
		}
	}

	_, st := h.cli(worktree, "status")
	branches := st["branches"].([]any)
	first := branches[0].(map[string]any)
	if len(branches) != 2 || first["name"] != "001-demo/hello" || first["instance"] != "001-hello" ||
		fmt.Sprint(portsOf(t, first["ports"])) != fmt.Sprint(ports) {
		t.Fatalf("状态里应列出分支与端口：%v", st)
	}

	// 有未提交的改动也直接退役，并释放端口。
	writeFile(t, filepath.Join(worktree, "stray.txt"), "x")
	retired := h.succeeded(root, "branch", "retire", "001-demo/hello")
	if fmt.Sprint(portsOf(t, retired["releasedPorts"])) != fmt.Sprint(ports) {
		t.Fatalf("退役应释放分支的端口：%v", retired)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("退役后工作树应被删除：%v", err)
	}
	// 释放的端口可以再分配给新分支。
	again := portsOf(t, h.succeeded(root, "branch", "new", "003-demo/again")["ports"])
	if again["api"] != ports["api"] {
		t.Fatalf("释放的端口应能再分配：%v，原来 %v", again, ports)
	}
	h.succeeded(root, "branch", "retire", "002-demo/other")
	h.succeeded(root, "branch", "retire", "003-demo/again")
	_, st = h.cli(root, "status")
	if len(st["branches"].([]any)) != 0 || len(st["problems"].([]any)) != 0 {
		t.Fatalf("全部退役后应没有分支、没有问题：%v", st)
	}
}

// TestOpenPrecheckAndContract 覆盖开分支前的预检：改写目标匹配不到、旧契约适配器都直接报错，不留下任何东西。
func TestOpenPrecheckAndContract(t *testing.T) {
	h := newHarness(t)
	files := adapterFiles()
	files["app.conf"] = "name = miniapp\n"
	root, repo := h.newSpace("precheck", files)

	reason := h.failed(root, "branch", "new", "001-demo/bad")
	if !strings.Contains(reason, "app.conf") || !strings.Contains(reason, "恰好一处") {
		t.Fatalf("预检失败应说明哪个文件、为什么：%s", reason)
	}
	_, st := h.cli(root, "status")
	if len(st["branches"].([]any)) != 0 {
		t.Fatalf("预检失败不应登记分支：%v", st)
	}
	if _, err := os.Stat(filepath.Join(root, "worktrees", "001-demo", "bad")); !os.IsNotExist(err) {
		t.Fatalf("预检失败不应创建工作树：%v", err)
	}
	if out := gitOut(t, repo, "branch", "--list", "001-demo/bad"); out != "" {
		t.Fatalf("预检失败不应创建 git 分支：%q", out)
	}

	// 改成旧契约：直接提示按契约 4 重写。
	h.commitFile(repo, ".dev-tools/adapter.toml", "contract = 3\n\n[app]\nname = \"miniapp\"\nports = 1\n")
	if reason := h.failed(root, "branch", "new", "001-demo/old"); !strings.Contains(reason, "请按契约 4 重写") {
		t.Fatalf("旧契约应提示按契约 4 重写：%s", reason)
	}
}

// TestPortsRefresh 覆盖单分支端口刷新：被占用的端口换新、其余保留，并按适配器重新改写文件。
func TestPortsRefresh(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("refresh", adapterFiles())
	wt := h.openBranch(root, "001-demo/a")
	other := h.openBranch(root, "002-demo/b")
	_, st := h.cli(root, "status")
	before := portsOf(t, st["branches"].([]any)[0].(map[string]any)["ports"])
	otherBefore := portsOf(t, st["branches"].([]any)[1].(map[string]any)["ports"])

	// 别的程序占用了 web 端口。
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", before["web"]))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	refreshed := h.succeeded(wt, "ports", "refresh")
	after := portsOf(t, refreshed["ports"])
	if after["api"] != before["api"] || after["web"] == before["web"] {
		t.Fatalf("应只换掉被占用的 web：%v → %v", before, after)
	}
	changes := refreshed["changes"].([]any)
	if len(changes) != 1 || changes[0].(map[string]any)["name"] != "web" {
		t.Fatalf("变化应只有 web：%v", refreshed)
	}
	if got := readText(t, filepath.Join(wt, "app.conf")); got != fmt.Sprintf("name = miniapp\nlisten = %d\n", after["web"]) {
		t.Fatalf("刷新后应重新改写 app.conf：%q", got)
	}
	// 只作用于这一个分支。
	_, st = h.cli(root, "status")
	if fmt.Sprint(portsOf(t, st["branches"].([]any)[1].(map[string]any)["ports"])) != fmt.Sprint(otherBefore) {
		t.Fatalf("刷新不应影响其他分支：%v", st)
	}
	if got := readText(t, filepath.Join(other, "app.conf")); got != fmt.Sprintf("name = miniapp\nlisten = %d\n", otherBefore["web"]) {
		t.Fatalf("其他分支的文件不应被改写：%q", got)
	}
}

// TestMigrateLegacyData 覆盖 0.3.0 之前的数据：服务器配置与开发空间配置、登记表自动迁移；
// 老分支没有端口，跑一次 ports refresh 即按适配器补齐。
func TestMigrateLegacyData(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("legacy", adapterFiles())
	wt := h.openBranch(root, "001-demo/old")

	// 把数据改写回旧格式：模拟 0.2.x 的服务器与开发空间，老分支没有端口分配。
	h.stopServer()
	marker := filepath.Join(root, ".eucli-dev-space")
	var cfg struct {
		ID         string `toml:"id"`
		Repo       string `toml:"repo"`
		MainBranch string `toml:"main-branch"`
		Format     int    `toml:"format"`
	}
	if err := tomlfile.Read(filepath.Join(marker, "eucli-dev-space.toml"), &cfg); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(marker, "eucli-dev-space.toml"), fmt.Sprintf(
		"id = '%s'\nrepo = '%s'\nmain-branch = '%s'\n\n[ports]\nbase = 29000\nstep = 10\nslots = 100\n", cfg.ID, cfg.Repo, cfg.MainBranch))
	writeFile(t, filepath.Join(marker, "registry", "registry.json"), `{"ports":{"base":29000,"step":10,"slots":100},`+
		`"branches":[{"name":"001-demo/old","slot":1,"verifies":[],"debugRunning":true}]}`)
	writeFile(t, filepath.Join(h.data, "ports.json"), "[]\n")
	writeFile(t, filepath.Join(h.data, "server.toml"), "max-builds = 2\nround-delay = 30\n")
	h.startServer()
	h.waitReady()

	_, st := h.cli(root, "status")
	branches := st["branches"].([]any)
	if len(branches) != 1 || len(portsOf(t, branches[0].(map[string]any)["ports"])) != 0 || len(st["problems"].([]any)) != 0 {
		t.Fatalf("迁移后应保留老分支、没有端口、没有问题：%v", st)
	}
	if raw := readText(t, filepath.Join(marker, "eucli-dev-space.toml")); !strings.Contains(raw, "format = 2") || strings.Contains(raw, "base") {
		t.Fatalf("开发空间配置应已迁移：%s", raw)
	}
	if raw := readText(t, filepath.Join(h.data, "server.toml")); !strings.Contains(raw, "format = 2") || strings.Contains(raw, "max-builds") {
		t.Fatalf("服务器配置应已迁移：%s", raw)
	}

	refreshed := h.succeeded(wt, "ports", "refresh")
	if ports := portsOf(t, refreshed["ports"]); len(ports) != 2 {
		t.Fatalf("老分支刷新后应按适配器补齐端口：%v", refreshed)
	}
}
