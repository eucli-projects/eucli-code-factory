// Package e2e 端到端测试：编译 eucli-rdd、eucli-rd、控制台后台与 Rust Git 视图子进程，
// 走完多分支开发空间与普通 Git 仓库登记、只读 Git 查询、旧数据自动迁移与桌面内置服务端闭环。
package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"eucli-repodesk/internal/infra/tomlfile"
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

func binaries(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "eucli-rd-e2e-")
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

const windowsSafeCargoTargetLimit = 100

func compile(bin string) error {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return err
	}
	var (
		wg      sync.WaitGroup
		goErr   error
		rustErr error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		cmd := exec.Command("go", "build", "-trimpath", "-o", bin, "./cmd/eucli-rdd", "./cmd/eucli-rd", "./cmd/eucli-repodesk-backend")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			goErr = fmt.Errorf("编译 Go 二进制失败：%w\n%s", err, out)
		}
	}()
	go func() {
		defer wg.Done()
		rustErr = compileGitView(root, bin)
	}()
	wg.Wait()
	if goErr != nil {
		return goErr
	}
	return rustErr
}

// resolveGitViewTargetDir 优先复用 crate 原生 target（命中云端 rust-cache），
// 仅在 Windows 深工作树路径超过安全长度时分流到按路径哈希稳定的短临时目录防 LNK1104。
func resolveGitViewTargetDir(crate string) string {
	if explicit := strings.TrimSpace(os.Getenv("EUCLI_GITVIEW_CARGO_TARGET_DIR")); explicit != "" {
		return explicit
	}
	if global := strings.TrimSpace(os.Getenv("CARGO_TARGET_DIR")); global != "" {
		return global
	}
	native := filepath.Join(crate, "target")
	if runtime.GOOS != "windows" || len(native) <= windowsSafeCargoTargetLimit {
		return native
	}
	sum := sha256.Sum256([]byte(crate))
	return filepath.Join(os.TempDir(), "eucli-rd-gitview-"+hex.EncodeToString(sum[:6]))
}

func compileGitView(root, bin string) error {
	crate := filepath.Join(root, "..", "eucli-rdd-gitview")
	target := resolveGitViewTargetDir(crate)
	cmd := exec.Command("cargo", "build", "--release", "--locked", "--target-dir", target)
	cmd.Dir = crate
	cmd.Env = append(os.Environ(), "CARGO_TARGET_DIR="+target)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("编译 eucli-rdd-gitview 失败：%w\n%s", err, out)
	}
	built, err := os.ReadFile(filepath.Join(target, "release", exe("eucli-rdd-gitview")))
	if err != nil {
		return fmt.Errorf("读取 eucli-rdd-gitview 产物失败：%w", err)
	}
	return os.WriteFile(filepath.Join(bin, exe("eucli-rdd-gitview")), built, 0o755)
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.autocrlf=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, out)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.autocrlf=false"}, args...)...)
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

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

type harness struct {
	t          *testing.T
	bin        string
	base       string
	data       string
	clientConf string
	env        []string
	server     *exec.Cmd
	logFile    *os.File
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	base := t.TempDir()
	bin := binaries(t)
	h := &harness{
		t:          t,
		bin:        bin,
		base:       base,
		data:       filepath.Join(base, "server"),
		clientConf: filepath.Join(base, "client.toml"),
		env:        append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")),
	}

	listen := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	setup := exec.Command(filepath.Join(bin, exe("eucli-rdd")), "setup", "--data", h.data, "--listen", listen)
	out, err := setup.Output()
	if err != nil {
		t.Fatalf("setup 失败：%v\n%s", err, out)
	}
	var setupResult map[string]string
	if err := json.Unmarshal(out, &setupResult); err != nil || setupResult["key"] == "" {
		t.Fatalf("setup 输出不对：%s", out)
	}
	h.startServer()
	t.Cleanup(h.stopServer)

	h.cli(base, "client", "set", "server", "http://"+listen)
	h.cli(base, "client", "set", "key", setupResult["key"])
	h.waitReady()
	return h
}

func (h *harness) startServer() {
	h.t.Helper()
	h.server = exec.Command(filepath.Join(h.bin, exe("eucli-rdd")), "serve", "--data", h.data)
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
		logData, _ := os.ReadFile(filepath.Join(h.base, "server.log"))
		h.t.Logf("服务器日志：\n%s", logData)
	}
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

// createMultiRepoWorkspace 构造含两个独立子仓库（主项目带关联工作树，另一独立仓库 management）的普通父目录。
func (h *harness) createMultiRepoWorkspace(name string) (root, repo, wt, mgmt string) {
	h.t.Helper()
	root = filepath.Join(h.base, name+"-workspace")
	repo = filepath.Join(root, name)
	mgmt = filepath.Join(root, "management")
	wt = filepath.Join(root, "worktrees", "feat-demo")
	for _, d := range []string{repo, mgmt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			h.t.Fatal(err)
		}
	}
	writeFile(h.t, filepath.Join(repo, "README.md"), "# "+name+"\n")
	gitRun(h.t, repo, "init", "-q", "-b", "trunk")
	gitRun(h.t, repo, "add", ".")
	gitRun(h.t, repo, "commit", "-q", "-m", "init")
	gitRun(h.t, repo, "worktree", "add", "-q", "-b", "feat/demo", wt, "trunk")
	gitRun(h.t, repo, "branch", "release/v1", "trunk")

	writeFile(h.t, filepath.Join(mgmt, "README.md"), "management\n")
	gitRun(h.t, mgmt, "init", "-q", "-b", "main")
	gitRun(h.t, mgmt, "add", ".")
	gitRun(h.t, mgmt, "commit", "-q", "-m", "mgmt init")
	return root, repo, wt, mgmt
}

// createOrdinaryRepo 构造一个普通本地 Git 仓库，带一条额外未检出本地分支与一个外部关联工作树。
func (h *harness) createOrdinaryRepo(name string) (repo, wt string) {
	h.t.Helper()
	repo = filepath.Join(h.base, name)
	wt = filepath.Join(h.base, name+"-wt")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		h.t.Fatal(err)
	}
	writeFile(h.t, filepath.Join(repo, "README.md"), "# "+name+"\n")
	gitRun(h.t, repo, "init", "-q", "-b", "main")
	gitRun(h.t, repo, "add", ".")
	gitRun(h.t, repo, "commit", "-q", "-m", "init")
	gitRun(h.t, repo, "worktree", "add", "-q", "-b", "hotfix/one", wt, "main")
	gitRun(h.t, repo, "branch", "docs/only", "main")
	return repo, wt
}

func (h *harness) cli(dir string, args ...string) (int, map[string]any) {
	h.t.Helper()
	code, out := h.cliRaw(dir, args...)
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		h.t.Fatalf("eucli-rd %s 的输出不是 JSON 对象：%s", strings.Join(args, " "), out)
	}
	return code, v
}

func (h *harness) cliRaw(dir string, args ...string) (int, string) {
	h.t.Helper()
	cmd := exec.Command(filepath.Join(h.bin, exe("eucli-rd")), append([]string{"--config", h.clientConf}, args...)...)
	cmd.Dir = dir
	cmd.Env = h.env
	out, err := cmd.Output()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		h.t.Fatalf("运行 eucli-rd 失败：%v", err)
	}
	return code, string(out)
}

func (h *harness) succeeded(dir string, args ...string) map[string]any {
	h.t.Helper()
	code, v := h.cli(dir, args...)
	if code != 0 {
		h.t.Fatalf("eucli-rd %s 应当成功：%v", strings.Join(args, " "), v)
	}
	return v
}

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

func (h *harness) commitFile(worktree, path, content string) {
	h.t.Helper()
	writeFile(h.t, filepath.Join(worktree, path), content)
	gitRun(h.t, worktree, "add", "--", path)
	gitRun(h.t, worktree, "commit", "-q", "-m", "添加 "+path)
}

func (h *harness) head(worktree string) string {
	h.t.Helper()
	return gitOut(h.t, worktree, "rev-parse", "HEAD")
}

// TestRegisterMultiRepoAndOrdinaryRepo 验证多仓库父目录自动扫描（按共同 .git 源去重工作树）、
// 普通本地 Git 仓库、全部工作树与本地分支读取、CLI 按子仓库查询与取消登记。
func TestRegisterMultiRepoAndOrdinaryRepo(t *testing.T) {
	h := newHarness(t)
	wsRoot, _, wsWT, wsMgmt := h.createMultiRepoWorkspace("demo")
	plainRepo, plainWT := h.createOrdinaryRepo("plain")

	// 1. 登记含多个独立子仓库的普通父目录。
	regWS := h.succeeded(h.base, "space", "register", wsRoot)
	if regWS["kind"] != "multi-repo" || regWS["repoCount"] != float64(2) {
		t.Fatalf("应自动发现 2 个独立仓库并归类为 multi-repo：%v", regWS)
	}

	// 2. 登记普通本地 Git 仓库。
	regPlain := h.succeeded(h.base, "space", "register", plainRepo)
	if regPlain["kind"] != "repo" || regPlain["repoCount"] != float64(1) {
		t.Fatalf("应识别为 repo：%v", regPlain)
	}

	// 3. 在工作树内直接运行 status 与 git 子命令（由服务端自动 resolve 所属目录与子仓库）。
	wsStatus := h.succeeded(wsWT, "status")
	if wsStatus["kind"] != "multi-repo" || wsStatus["mainBranch"] != "trunk" {
		t.Fatalf("multi-repo status 不对：%v", wsStatus)
	}
	wsRepos := wsStatus["repos"].([]any)
	if len(wsRepos) != 2 {
		t.Fatalf("multi-repo status 应包含 2 个子仓库：%v", wsRepos)
	}
	wsBranches := wsStatus["branches"].([]any)
	if len(wsBranches) != 3 {
		t.Fatalf("主子仓库应包含主工作树、关联工作树与未检出分支（共 3 项）：%v", wsBranches)
	}

	// 在第二子仓库目录中运行 git targets 应自动定位到 management 子仓库；也支持显式 --repo。
	mgmtTargetsAuto := h.succeeded(wsMgmt, "git", "targets")
	if list := mgmtTargetsAuto["targets"].([]any); len(list) != 1 || list[0].(map[string]any)["name"] != "main" {
		t.Fatalf("子仓库目录自动定位 git targets 不对：%v", mgmtTargetsAuto)
	}
	mgmtTargetsExplicit := h.succeeded(h.base, "git", "targets", "--space", regWS["id"].(string), "--repo", "management")
	if list := mgmtTargetsExplicit["targets"].([]any); len(list) != 1 || list[0].(map[string]any)["name"] != "main" {
		t.Fatalf("显式 --repo 查询 git targets 不对：%v", mgmtTargetsExplicit)
	}

	plainStatus := h.succeeded(plainWT, "status")
	if plainStatus["kind"] != "repo" || plainStatus["mainBranch"] != "main" {
		t.Fatalf("普通仓库 status 不对：%v", plainStatus)
	}
	plainBranches := plainStatus["branches"].([]any)
	if len(plainBranches) != 3 {
		t.Fatalf("普通仓库应包含主工作树、外部关联工作树与未检出本地分支（共 3 项）：%v", plainBranches)
	}

	// 4. CLI 只读 Git 查询。
	h.commitFile(plainWT, "hotfix.txt", "fix\n")
	writeFile(t, filepath.Join(plainWT, "hotfix.txt"), "fix-2\n")
	targets := h.succeeded(plainWT, "git", "targets")
	if len(targets["targets"].([]any)) != 3 {
		t.Fatalf("git targets 应有 3 个目标：%v", targets)
	}
	logRes := h.succeeded(plainWT, "git", "log", "--target", "hotfix/one", "--limit", "5")
	if len(logRes["commits"].([]any)) != 2 {
		t.Fatalf("git log 应有 2 条提交：%v", logRes)
	}
	gitSt := h.succeeded(plainWT, "git", "status")
	if len(gitSt["unstaged"].([]any)) != 1 {
		t.Fatalf("git status 应看到 1 个未暂存文件：%v", gitSt)
	}
	fileRes := h.succeeded(plainWT, "git", "file", "--side", "unstaged", "--path", "hotfix.txt")
	if fileRes["after"].(map[string]any)["text"] != "fix-2\n" {
		t.Fatalf("git file 内容不对：%v", fileRes)
	}

	// 5. 取消登记不删磁盘文件。
	h.succeeded(h.base, "space", "unregister", "--space", regWS["id"].(string))
	if _, err := os.Stat(wsRoot); err != nil {
		t.Fatalf("取消登记不应删除磁盘目录：%v", err)
	}
}

// TestMigrateLegacyServerData 验证 v2 服务器数据（含 [ports]、ports.json、feedback.json 及 spaces.json 废弃字段）
// 在服务器重启加载时自动备份并平滑迁移至 v3，原有登记仓库继续完整可用。
func TestMigrateLegacyServerData(t *testing.T) {
	h := newHarness(t)
	wsRoot, _, _, _ := h.createMultiRepoWorkspace("legacy")
	reg := h.succeeded(h.base, "space", "register", wsRoot)
	spaceID := reg["id"].(string)

	h.stopServer()
	writeFile(t, filepath.Join(h.data, "server.toml"), "format = 2\n\n[ports]\nfrom = 20000\nto = 29999\n")
	writeFile(t, filepath.Join(h.data, "ports.json"), `[{"port":20000,"space":"`+spaceID+`","branch":"001-a/b","name":"web"}]`)
	writeFile(t, filepath.Join(h.data, "feedback.json"), `{"next":1,"items":[{"id":"fb-001"}]}`)
	legacySpaces, _ := json.Marshal([]map[string]any{
		{"id": spaceID, "root": wsRoot, "ports": []any{}, "prs": []any{}, "feedback": "obsolete"},
	})
	writeFile(t, filepath.Join(h.data, "spaces.json"), string(legacySpaces))

	h.startServer()
	h.waitReady()

	st := h.succeeded(h.base, "status", "--space", spaceID)
	if st["id"] != spaceID || st["kind"] != "multi-repo" {
		t.Fatalf("迁移后既有登记目录应平滑可读：%v", st)
	}
	if raw := readText(t, filepath.Join(h.data, "server.toml")); !strings.Contains(raw, "format = 3") || strings.Contains(raw, "ports") {
		t.Fatalf("server.toml 应已迁移至 format = 3 且去掉 ports：%s", raw)
	}
	for _, obsolete := range []string{"ports.json", "feedback.json"} {
		if _, err := os.Stat(filepath.Join(h.data, obsolete)); !os.IsNotExist(err) {
			t.Fatalf("迁移后废弃文件 %s 应被移除", obsolete)
		}
		if _, err := os.Stat(filepath.Join(h.data, "backups", "v2-to-v3", obsolete)); err != nil {
			t.Fatalf("迁移前备份应包含 %s：%v", obsolete, err)
		}
	}
}
