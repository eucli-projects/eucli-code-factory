// Package e2e 端到端测试：编译 eucli-cfd 与 eucli-cf，用迷你仓库走完主线与 PR 协作。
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

// binaries 编译四个程序并缓存结果，整个测试包只编译一次，返回程序所在目录；目录在测试结束时删除。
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

// compile 编译四个程序到 bin 目录。
func compile(bin string) error {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return err
	}
	targets := map[string]string{
		"eucli-cfd":        "./cmd/eucli-cfd",
		"eucli-cf":         "./cmd/eucli-cf",
		"eucli-cf-console": "./cmd/eucli-cf-console",
		"miniadapter":      "./internal/e2e/testdata/miniadapter",
	}
	for name, pkg := range targets {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, exe(name)), pkg)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("编译 %s 失败：%w\n%s", name, err, out)
		}
	}
	return nil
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

// readFile 读取文件内容，失败时终止测试。
func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return string(b)
}

// sourceRepo 建立迷你应用的源仓库，主分支名为 trunk；extra 中的文件一并写入初始提交。
func sourceRepo(t *testing.T, dir string, extra map[string]string) string {
	t.Helper()
	repo := filepath.Join(dir, "miniapp")
	writeFile(t, filepath.Join(repo, "README.md"), "mini app\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), ".cache/\n")
	var commands strings.Builder
	for _, c := range []string{"deps", "build", "start", "health", "stop", "seed", "test"} {
		fmt.Fprintf(&commands, "%s = \"miniadapter %s\"\n", c, c)
	}
	writeFile(t, filepath.Join(repo, ".dev-tools", "adapter.toml"),
		"contract = 3\n\n[app]\nname = \"miniapp\"\nports = 1\n\n[commands]\n"+commands.String())
	for path, content := range extra {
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
	clientConf string
	env        []string
}

// newHarness 编译程序、初始化并启动服务器，返回配置好的 harness。
// 服务器在测试结束时被结束；测试失败时打印服务器日志。
func newHarness(t *testing.T) *harness {
	t.Helper()
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	base := t.TempDir()
	bin := binaries(t)
	h := &harness{t: t, bin: bin, base: base, clientConf: filepath.Join(base, "client.toml"),
		env: append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))}

	data := filepath.Join(base, "server")
	listen := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	setup := exec.Command(filepath.Join(bin, exe("eucli-cfd")), "setup", "--data", data, "--listen", listen)
	out, err := setup.Output()
	if err != nil {
		t.Fatalf("setup 失败：%v\n%s", err, out)
	}
	var setupResult map[string]string
	if err := json.Unmarshal(out, &setupResult); err != nil || setupResult["key"] == "" {
		t.Fatalf("setup 输出不对：%s", out)
	}
	server := exec.Command(filepath.Join(bin, exe("eucli-cfd")), "serve", "--data", data)
	server.Env = h.env
	serverLog := filepath.Join(base, "server.log")
	logFile, err := os.Create(serverLog)
	if err != nil {
		t.Fatal(err)
	}
	server.Stderr = logFile
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		_ = logFile.Close()
		if t.Failed() {
			log, _ := os.ReadFile(serverLog)
			t.Logf("服务器日志：\n%s", log)
		}
	})

	h.cli(base, "client", "set", "server", "http://"+listen)
	h.cli(base, "client", "set", "key", setupResult["key"])
	ready := false
	for i := 0; i < 100 && !ready; i++ {
		code, _ := h.cliRaw(base, "ping")
		ready = code == 0
		if !ready {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !ready {
		_, p := h.cli(base, "ping")
		t.Fatalf("服务器没有就绪：%v", p)
	}
	return h
}

// newSpace 建立迷你应用的源仓库（extra 中的文件写入初始提交）并创建开发空间，返回开发空间根目录与源码仓库路径。
func (h *harness) newSpace(name string, extra map[string]string) (root, repo string) {
	h.t.Helper()
	src := sourceRepo(h.t, filepath.Join(h.base, name), extra)
	parent := filepath.Join(h.base, name, "spaces")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		h.t.Fatal(err)
	}
	j := h.job(parent, "init", src)
	if j["state"] != "succeeded" {
		h.t.Fatalf("创建开发空间失败：%v", j)
	}
	root = j["result"].(map[string]any)["root"].(string)
	h.useFreePortBlock(root)
	assertNoLegacyIntegrationDirs(h.t, root)
	return root, filepath.Join(root, filepath.Base(src))
}

// 端口块探测范围与规模：每个开发空间独占 step×slots 个端口的整块，
// 避免并发运行的 e2e 争抢默认端口 20020 那一块。
const (
	portBlockMin  = 31000
	portBlockMax  = 58000
	portBlockStep = 200
	slotStep      = 10
	slotCount     = 20
)

// spaceConfigTOML 是开发空间配置的本地映射，用于改写端口参数后写回。
type spaceConfigTOML struct {
	ID         string `toml:"id"`
	Repo       string `toml:"repo"`
	MainBranch string `toml:"main-branch"`
	Ports      struct {
		Base  int `toml:"base"`
		Step  int `toml:"step"`
		Slots int `toml:"slots"`
	} `toml:"ports"`
}

// useFreePortBlock 为开发空间换一段本机空闲的端口块。
func (h *harness) useFreePortBlock(root string) {
	h.t.Helper()
	path := filepath.Join(root, ".eucli-dev-space", "eucli-dev-space.toml")
	var cfg spaceConfigTOML
	if err := tomlfile.Read(path, &cfg); err != nil {
		h.t.Fatal(err)
	}
	base, ok := freePortBlock()
	if !ok {
		h.t.Fatalf("在 %d..%d 之间找不到空闲的端口块", portBlockMin, portBlockMax)
	}
	cfg.Ports.Base, cfg.Ports.Step, cfg.Ports.Slots = base, slotStep, slotCount
	data, err := tomlfile.Encode(cfg)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// assertNoLegacyIntegrationDirs 确认开发空间没有生成 integration 工作树与运行区。
func assertNoLegacyIntegrationDirs(t *testing.T, root string) {
	t.Helper()
	for _, p := range []string{filepath.Join(root, "worktrees", "integration"), filepath.Join(root, "runtime", "integration")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("开发空间不应生成 %s：%v", p, err)
		}
	}
}

// claimedPortBlocks 记录本进程已分配的端口块，避免同一进程内的多个开发空间重叠。
var claimedPortBlocks = struct {
	sync.Mutex
	used map[int]bool
}{used: map[int]bool{}}

// freePortBlock 随机挑选一段整块都能在 127.0.0.1 上监听的端口块并登记占用；找不到时报告 false。
func freePortBlock() (int, bool) {
	claimedPortBlocks.Lock()
	defer claimedPortBlocks.Unlock()
	candidates := (portBlockMax-portBlockMin)/portBlockStep + 1
	offset := rand.IntN(candidates)
	for i := 0; i < candidates; i++ {
		base := portBlockMin + ((offset+i)%candidates)*portBlockStep
		if base+slotStep*slotCount > portBlockMax || claimedPortBlocks.used[base] {
			continue
		}
		if listenableBlock(base, base+slotStep*slotCount) {
			claimedPortBlocks.used[base] = true
			return base, true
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

// job 提交作业类命令并等待结束，返回最终的作业。
func (h *harness) job(dir string, args ...string) map[string]any {
	h.t.Helper()
	code, j := h.cli(dir, args...)
	if code != 0 {
		h.t.Fatalf("eucli-cf %s 失败：%v", strings.Join(args, " "), j)
	}
	return h.waitJob(dir, j)
}

// succeeded 提交作业并要求成功，返回作业结果。
func (h *harness) succeeded(dir string, args ...string) map[string]any {
	h.t.Helper()
	j := h.job(dir, args...)
	if j["state"] != "succeeded" {
		h.t.Fatalf("eucli-cf %s 应当成功：%v", strings.Join(args, " "), j)
	}
	result, _ := j["result"].(map[string]any)
	return result
}

// failedJob 提交作业并要求失败，返回失败原因。
func (h *harness) failedJob(dir string, args ...string) string {
	h.t.Helper()
	j := h.job(dir, args...)
	if j["state"] != "failed" {
		h.t.Fatalf("eucli-cf %s 应当失败：%v", strings.Join(args, " "), j)
	}
	reason, _ := j["reason"].(string)
	if strings.TrimSpace(reason) == "" {
		h.t.Fatalf("作业失败时应给出原因：%v", j)
	}
	return reason
}

// failed 执行非作业类命令并要求失败，返回失败原因。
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

func (h *harness) waitJob(dir string, j map[string]any) map[string]any {
	h.t.Helper()
	id, _ := j["id"].(string)
	for i := 0; i < 10; i++ {
		_, j = h.cli(dir, "wait", id, "--timeout", "60")
		if state := j["state"]; state == "succeeded" || state == "failed" {
			return j
		}
	}
	h.t.Fatalf("作业 %s 没有结束：%v", id, j)
	return nil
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

// commitFile 在分支工作树中写入并提交一个文件。
func (h *harness) commitFile(worktree, path, content string) {
	h.t.Helper()
	writeFile(h.t, filepath.Join(worktree, path), content)
	gitRun(h.t, worktree, "add", "--", path)
	gitRun(h.t, worktree, "commit", "-q", "-m", "添加 "+path)
}

// verify 自测并要求通过，返回被自测的提交号。
func (h *harness) verify(worktree string) string {
	h.t.Helper()
	verified := h.succeeded(worktree, "verify")
	commit, _ := verified["commit"].(string)
	if commit == "" {
		h.t.Fatalf("自测结果里没有提交号：%v", verified)
	}
	return commit
}

func TestMainline(t *testing.T) {
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	h := newHarness(t)

	// 创建开发空间。
	root, _ := h.newSpace("mainline", nil)

	// 开分支。
	j := h.succeeded(root, "branch", "new", "001-demo/hello")
	if j["depsStatus"] != "ok" || j["suffix"] != "001-hello" {
		t.Fatalf("开分支结果不对：%v", j)
	}
	worktree := j["worktree"].(string)

	// 自测通过。
	j = h.job(worktree, "verify")
	if j["state"] != "succeeded" {
		t.Fatalf("自测应通过：%v", j)
	}
	commit := j["result"].(map[string]any)["commit"].(string)

	_, st := h.cli(worktree, "status")
	branches := st["branches"].([]any)
	last := branches[0].(map[string]any)["lastVerify"].(map[string]any)
	if len(branches) != 1 || last["result"] != "passed" || last["commit"] != commit {
		t.Fatalf("登记表中应有通过的自测记录：%v", st)
	}

	// 本地执行命令能取得分支的环境变量。
	if code, out := h.cliRaw(worktree, "exec", "--", exe("miniadapter"), "print-suffix"); code != 0 ||
		!strings.Contains(out, "suffix=001-hello") {
		t.Fatalf("exec 应注入分支的环境变量：退出码 %d，输出 %s", code, out)
	}

	// 有未提交的改动时拒绝自测。
	stray := filepath.Join(worktree, "stray.txt")
	writeFile(t, stray, "x")
	j = h.job(worktree, "verify")
	if j["state"] != "failed" || !strings.Contains(fmt.Sprint(j["reason"]), "未提交的改动") {
		t.Fatalf("有未提交的改动时应拒绝自测：%v", j)
	}
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}

	// 未登记的例外使自测失败。
	cache := filepath.Join(worktree, ".cache")
	writeFile(t, filepath.Join(cache, "x"), "x")
	j = h.job(worktree, "verify")
	if j["state"] != "failed" || !strings.Contains(fmt.Sprint(j["reason"]), ".cache") {
		t.Fatalf("未登记的例外应使自测失败：%v", j)
	}
	if code, _ := h.cli(worktree, "wait", j["id"].(string), "--timeout", "1"); code != 2 {
		t.Fatalf("作业失败时 wait 的退出码应为 2，实际 %d", code)
	}
	if err := os.RemoveAll(cache); err != nil {
		t.Fatal(err)
	}

	// 退役。
	j = h.job(root, "branch", "retire", "001-demo/hello")
	if j["state"] != "succeeded" {
		t.Fatalf("退役失败：%v", j)
	}
	_, st = h.cli(root, "status")
	if len(st["branches"].([]any)) != 0 || len(st["problems"].([]any)) != 0 {
		t.Fatalf("退役后应没有分支、没有问题：%v", st)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("退役后工作树应被删除：%v", err)
	}
}
