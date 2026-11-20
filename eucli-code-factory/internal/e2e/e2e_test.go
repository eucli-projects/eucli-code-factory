// Package e2e 端到端测试：编译 eucli-cfd 与 eucli-cf，用迷你仓库走完第一阶段主线。
package e2e

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// build 编译三个程序到 bin 目录。
func build(t *testing.T, bin string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	targets := map[string]string{
		"eucli-cfd":   "./cmd/eucli-cfd",
		"eucli-cf":    "./cmd/eucli-cf",
		"miniadapter": "./internal/e2e/testdata/miniadapter",
	}
	for name, pkg := range targets {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, exe(name)), pkg)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("编译 %s 失败：%v\n%s", name, err, out)
		}
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, out)
	}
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

// sourceRepo 建立迷你应用的源仓库，主分支名为 trunk。
func sourceRepo(t *testing.T, dir string) string {
	t.Helper()
	repo := filepath.Join(dir, "miniapp")
	writeFile(t, filepath.Join(repo, "README.md"), "mini app\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), ".cache/\n")
	var commands strings.Builder
	for _, c := range []string{"deps", "build", "start", "health", "stop", "test", "schema-version", "migrate"} {
		fmt.Fprintf(&commands, "%s = \"miniadapter %s\"\n", c, c)
	}
	writeFile(t, filepath.Join(repo, ".dev-tools", "adapter.toml"),
		"contract = 1\n\n[app]\nname = \"miniapp\"\nports = 1\n\n[commands]\n"+commands.String())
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
	clientConf string
	env        []string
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

func TestMainline(t *testing.T) {
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	base := t.TempDir()
	bin := filepath.Join(base, "bin")
	build(t, bin)

	h := &harness{t: t, bin: bin, clientConf: filepath.Join(base, "client.toml"),
		env: append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))}

	// 初始化并启动服务器。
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

	// 创建开发空间。
	src := sourceRepo(t, filepath.Join(base, "src"))
	spaces := filepath.Join(base, "spaces")
	if err := os.MkdirAll(spaces, 0o755); err != nil {
		t.Fatal(err)
	}
	j := h.job(spaces, "init", src)
	if j["state"] != "succeeded" {
		t.Fatalf("创建开发空间失败：%v", j)
	}
	root := j["result"].(map[string]any)["root"].(string)

	// 开分支。
	j = h.job(root, "branch", "new", "001-demo/hello")
	if j["state"] != "succeeded" {
		t.Fatalf("开分支失败：%v", j)
	}
	opened := j["result"].(map[string]any)
	if opened["depsStatus"] != "ok" || opened["suffix"] != "001-hello" {
		t.Fatalf("开分支结果不对：%v", opened)
	}
	worktree := opened["worktree"].(string)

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
