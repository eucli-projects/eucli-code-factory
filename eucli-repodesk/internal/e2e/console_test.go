package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/serviceprofile"
)

// TestConsoleBackendBuiltinAndExternalSwitch 验证控制台后台：
// 1. 首次零配置启动自动拉起同目录内置 eucli-rdd 并直连（无需手工填地址与 Key）；
// 2. 在内置服务器上完成普通仓库登记、状态查询与只读 Git 视图全套接口；
// 3. 切换到外部独立 eucli-rdd 服务器与切回内置服务器；
// 4. 错误归类（unauthorized / bad-params / server-error / unknown-method）。
func TestConsoleBackendBuiltinAndExternalSwitch(t *testing.T) {
	h := newHarness(t)
	wsRoot, _, _, _ := h.createMultiRepoWorkspace("external-ws")
	h.succeeded(h.base, "space", "register", wsRoot)
	plainRepo, plainWT := h.createOrdinaryRepo("builtin-repo")
	h.commitFile(plainWT, "hello.txt", "hello builtin\n")

	consoleData := t.TempDir()
	overrideListen := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	cmd := exec.Command(filepath.Join(h.bin, exe("eucli-repodesk-backend")))
	cmd.Env = append(append([]string{}, h.env...),
		"FW_APP_SESSION_TOKEN=e2e-token",
		"FW_APP_DATA_DIR="+consoleData,
		"EUCLI_REPODESK_BUILTIN_LISTEN="+overrideListen)
	consoleLog := filepath.Join(h.base, "console.log")
	logFile, err := os.Create(consoleLog)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = logFile
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = logFile.Close()
		if t.Failed() {
			data, _ := os.ReadFile(consoleLog)
			t.Logf("控制台后台日志：\n%s", data)
		}
	})

	readyCh := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err == nil {
			readyCh <- line
		}
		close(readyCh)
	}()
	var ready string
	select {
	case line, ok := <-readyCh:
		if !ok {
			t.Fatal("控制台后台没有输出就绪信息")
		}
		ready = line
	case <-time.After(10 * time.Second):
		t.Fatal("等待控制台后台的就绪信息超时")
	}
	var readyInfo struct {
		Type string `json:"type"`
		IPC  struct {
			URL string `json:"url"`
		} `json:"ipc"`
	}
	if err := json.Unmarshal([]byte(ready), &readyInfo); err != nil || readyInfo.IPC.URL == "" {
		t.Fatalf("就绪信息不对：%s", ready)
	}

	conn, resp, err := websocket.DefaultDialer.Dial(readyInfo.IPC.URL+"?token=e2e-token", nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("连接控制台后台失败：%v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	type consoleResponse struct {
		ID     string          `json:"id"`
		Type   string          `json:"type"`
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	seq := 0
	call := func(method string, params any) (json.RawMessage, string) {
		t.Helper()
		seq++
		id := strconv.Itoa(seq)
		if err := conn.WriteJSON(map[string]any{"id": id, "type": "request", "method": method, "params": params}); err != nil {
			t.Fatalf("发送 %s 失败：%v", method, err)
		}
		if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var resp consoleResponse
		if err := conn.ReadJSON(&resp); err != nil {
			t.Fatalf("读取 %s 的响应失败：%v", method, err)
		}
		if resp.OK {
			return resp.Result, ""
		}
		return nil, resp.Error.Code
	}

	// 1. 零配置默认直连内置 eucli-rdd。
	connRaw, code := call("connection.get", nil)
	if code != "" {
		t.Fatalf("默认 connection.get 失败：%s", code)
	}
	var connView struct {
		Mode             string `json:"mode"`
		Configured       bool   `json:"configured"`
		BuiltinAvailable bool   `json:"builtinAvailable"`
		Server           string `json:"server"`
		KeyMasked        string `json:"keyMasked"`
	}
	if err := json.Unmarshal(connRaw, &connView); err != nil {
		t.Fatal(err)
	}
	if connView.Mode != "builtin" || !connView.Configured || !connView.BuiltinAvailable ||
		connView.Server != "http://"+overrideListen || !strings.HasSuffix(connView.KeyMasked, "********") {
		t.Fatalf("显式覆写监听地址的内置连接状态不对（期望 %s）：%s", "http://"+overrideListen, connRaw)
	}
	profile, err := serviceprofile.Load(filepath.Join(consoleData, "server"))
	if err != nil || profile.Port != 9371 {
		t.Fatalf("首次自动初始化应在 service-profile.json 写入默认固定端口 9371：%+v, %v", profile, err)
	}

	pingRaw, code := call("server.ping", nil)
	if code != "" {
		t.Fatalf("内置服务器 ping 失败：%s", code)
	}
	var pingInfo api.Ping
	if err := json.Unmarshal(pingRaw, &pingInfo); err != nil || pingInfo.ApiVersion != api.APIVersion {
		t.Fatalf("接口版本应为 %s：%s", api.APIVersion, pingRaw)
	}

	// 2. 在内置服务器上登记普通仓库并走完 Git 视图。
	regRaw, code := call("spaces.register", map[string]string{"path": plainRepo})
	if code != "" {
		t.Fatalf("内置服务器登记仓库失败：%s", code)
	}
	var reg api.Registration
	if err := json.Unmarshal(regRaw, &reg); err != nil || reg.Kind == nil || *reg.Kind != api.Repo {
		t.Fatalf("登记结果不对：%s", regRaw)
	}

	targetsRaw, code := call("gitview.targets", map[string]any{"space": reg.Id})
	if code != "" {
		t.Fatalf("gitview.targets 失败：%s", code)
	}
	var targetList api.GitTargetList
	if err := json.Unmarshal(targetsRaw, &targetList); err != nil || len(targetList.Targets) != 3 {
		t.Fatalf("目标数应为 3：%s", targetsRaw)
	}
	var hotfixTarget api.GitTarget
	for _, item := range targetList.Targets {
		if item.Name == "hotfix/one" {
			hotfixTarget = item
		}
	}
	if hotfixTarget.Head == nil {
		t.Fatalf("应包含 hotfix/one 的 HEAD：%s", targetsRaw)
	}
	detailRaw, code := call("gitview.commit", map[string]any{"space": reg.Id, "commit": *hotfixTarget.Head})
	if code != "" {
		t.Fatalf("gitview.commit 失败：%s", code)
	}
	var detail api.GitCommitDetail
	if err := json.Unmarshal(detailRaw, &detail); err != nil || len(detail.Files) != 1 || detail.Files[0].Path != "hello.txt" {
		t.Fatalf("提交详情不对：%s", detailRaw)
	}
	if _, code := call("gitview.file", map[string]any{
		"space": reg.Id, "side": "unstaged", "target": "hotfix/one", "path": "../etc/passwd",
	}); code != "server-error" {
		t.Fatalf("越界路径应返回 server-error，实际 %q", code)
	}

	// 3. 切换到外部独立 eucli-rdd 服务器，验证看到的是外部服务器的已登记列表。
	extServer, extKey := h.connection()
	if _, code := call("connection.save", map[string]string{
		"mode": "external", "server": extServer, "key": extKey,
	}); code != "" {
		t.Fatalf("切换到外部服务器失败：%s", code)
	}
	extSpacesRaw, code := call("spaces.list", nil)
	if code != "" {
		t.Fatalf("外部服务器 spaces.list 失败：%s", code)
	}
	var extSpaces []api.Registration
	if err := json.Unmarshal(extSpacesRaw, &extSpaces); err != nil || len(extSpaces) != 1 ||
		!sameCanonicalPath(extSpaces[0].Root, wsRoot) {
		t.Fatalf("外部服务器应返回外部登记的 dev-space：%s", extSpacesRaw)
	}

	// 4. 切回内置服务器，验证内置服务器中登记的仓库完好保留。
	if _, code := call("connection.save", map[string]string{"mode": "builtin"}); code != "" {
		t.Fatalf("切回内置服务器失败：%s", code)
	}
	builtinSpacesRaw, code := call("spaces.list", nil)
	if code != "" {
		t.Fatalf("切回内置服务器后 spaces.list 失败：%s", code)
	}
	var builtinSpaces []api.Registration
	if err := json.Unmarshal(builtinSpacesRaw, &builtinSpaces); err != nil || len(builtinSpaces) != 1 ||
		!sameCanonicalPath(builtinSpaces[0].Root, plainRepo) {
		t.Fatalf("切回内置服务器应保留先前登记的仓库：%s", builtinSpacesRaw)
	}

	// 5. 错误归类校验。
	if _, code := call("branches.open", map[string]any{"space": reg.Id, "branch": "x"}); code != "unknown-method" {
		t.Fatalf("已移除方法应返回 unknown-method，实际 %q", code)
	}
	if _, code := call("connection.save", map[string]string{"mode": "external", "server": extServer, "key": "wrong"}); code != "" {
		t.Fatalf("保存错误 Key 失败：%s", code)
	}
	if _, code := call("spaces.list", nil); code != "unauthorized" {
		t.Fatalf("Key 错误应返回 unauthorized，实际 %q", code)
	}
}

func sameCanonicalPath(a, b string) bool {
	canon := func(p string) string {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Clean(resolved)
		}
		return filepath.Clean(p)
	}
	return strings.EqualFold(canon(a), canon(b))
}

// TestConsoleBackendBuiltinFixedPortAndCLIInterop 验证桌面内置侧车默认按服务画像固定端口监听：
// 1. 不设置 EUCLI_REPODESK_BUILTIN_LISTEN 时，内置 eucli-rdd 直接绑定 service-profile.json 里的固定端口；
// 2. 独立 eucli-rd 命令行可用该固定端口与 Key 直连桌面托管的侧车，双方实时共享同一份已登记列表；
// 3. 固定端口已被占用时快速失败报错，绝不静默回退到随机端口。
func TestConsoleBackendBuiltinFixedPortAndCLIInterop(t *testing.T) {
	if testing.Short() {
		t.Skip("端到端测试需要编译程序并运行真实的服务器")
	}
	base := t.TempDir()
	bin := binaries(t)
	env := append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := &harness{
		t:          t,
		bin:        bin,
		base:       base,
		clientConf: filepath.Join(base, "cli.toml"),
		env:        env,
	}

	consoleData := filepath.Join(base, "console-data")
	serverData := filepath.Join(consoleData, "server")
	fixedPort := freePort(t)
	fixedListen := fmt.Sprintf("127.0.0.1:%d", fixedPort)
	fixedServerURL := "http://" + fixedListen

	setup := exec.Command(filepath.Join(bin, exe("eucli-rdd")), "setup", "--data", serverData, "--listen", fixedListen)
	setupOut, err := setup.CombinedOutput()
	if err != nil {
		t.Fatalf("预初始化服务画像失败：%v\n%s", err, setupOut)
	}
	profile, err := serviceprofile.Load(serverData)
	if err != nil || profile.Port != fixedPort {
		t.Fatalf("服务画像端口应为 %d：%+v, %v", fixedPort, profile, err)
	}

	startBackend := func(logName string) (*websocket.Conn, func(string, any) (json.RawMessage, string), func()) {
		t.Helper()
		cmd := exec.Command(filepath.Join(bin, exe("eucli-repodesk-backend")))
		// 显式确保未设置 EUCLI_REPODESK_BUILTIN_LISTEN，验证默认正式行为。
		cleanEnv := make([]string, 0, len(env)+2)
		for _, kv := range env {
			if strings.HasPrefix(strings.ToUpper(kv), "EUCLI_REPODESK_BUILTIN_LISTEN=") {
				continue
			}
			cleanEnv = append(cleanEnv, kv)
		}
		cmd.Env = append(cleanEnv, "FW_APP_SESSION_TOKEN=fixed-token", "FW_APP_DATA_DIR="+consoleData)
		logPath := filepath.Join(base, logName)
		logFile, err := os.Create(logPath)
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stderr = logFile
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			_ = logFile.Close()
		}

		readyCh := make(chan string, 1)
		go func() {
			line, rerr := bufio.NewReader(stdout).ReadString('\n')
			if rerr == nil {
				readyCh <- line
			}
			close(readyCh)
		}()
		var ready string
		select {
		case line, ok := <-readyCh:
			if !ok {
				stop()
				t.Fatal("控制台后台没有输出就绪信息")
			}
			ready = line
		case <-time.After(10 * time.Second):
			stop()
			t.Fatal("等待控制台后台就绪信息超时")
		}
		var readyInfo struct {
			IPC struct {
				URL string `json:"url"`
			} `json:"ipc"`
		}
		if err := json.Unmarshal([]byte(ready), &readyInfo); err != nil || readyInfo.IPC.URL == "" {
			stop()
			t.Fatalf("就绪信息不对：%s", ready)
		}
		conn, resp, err := websocket.DefaultDialer.Dial(readyInfo.IPC.URL+"?token=fixed-token", nil)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err != nil {
			stop()
			t.Fatalf("连接控制台后台失败：%v", err)
		}
		type respMsg struct {
			OK     bool            `json:"ok"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		seq := 0
		call := func(method string, params any) (json.RawMessage, string) {
			t.Helper()
			seq++
			if err := conn.WriteJSON(map[string]any{"id": strconv.Itoa(seq), "type": "request", "method": method, "params": params}); err != nil {
				t.Fatalf("发送 %s 失败：%v", method, err)
			}
			if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
				t.Fatal(err)
			}
			var resp respMsg
			if err := conn.ReadJSON(&resp); err != nil {
				t.Fatalf("读取 %s 响应失败：%v", method, err)
			}
			if resp.OK {
				return resp.Result, ""
			}
			return nil, resp.Error.Code
		}
		return conn, call, func() {
			_ = conn.Close()
			stop()
		}
	}

	// 1. 默认启动：侧车直接绑定 service-profile.json 的固定端口。
	_, call, stop := startBackend("console-fixed.log")
	stopped := false
	stopOnce := func() {
		if stopped {
			return
		}
		stopped = true
		stop()
	}
	defer stopOnce()

	connRaw, code := call("connection.get", nil)
	if code != "" {
		t.Fatalf("connection.get 失败：%s", code)
	}
	var connView struct {
		Mode   string `json:"mode"`
		Server string `json:"server"`
	}
	if err := json.Unmarshal(connRaw, &connView); err != nil {
		t.Fatal(err)
	}
	if connView.Mode != "builtin" || connView.Server != fixedServerURL {
		t.Fatalf("内置侧车必须按 service-profile.json 固定端口监听（期望 %s），实际：%s", fixedServerURL, connRaw)
	}

	// 2. 独立 eucli-rd CLI 直连该固定端口并登记仓库，桌面端即时可见同一条记录，并验证目录修改时间与拖拽重排持久化。
	plainRepo, _ := h.createOrdinaryRepo("cli-shared")
	secondRepo, _ := h.createOrdinaryRepo("cli-second")
	h.succeeded(base, "client", "set", "server", fixedServerURL)
	h.succeeded(base, "client", "set", "key", profile.Key)
	h.succeeded(base, "ping")
	reg1 := h.succeeded(base, "space", "register", plainRepo)
	reg2 := h.succeeded(base, "space", "register", secondRepo)
	id1, id2 := reg1["id"].(string), reg2["id"].(string)

	spacesRaw, code := call("spaces.list", nil)
	if code != "" {
		t.Fatalf("spaces.list 失败：%s", code)
	}
	var spaces []api.Registration
	if err := json.Unmarshal(spacesRaw, &spaces); err != nil || len(spaces) != 2 || !sameCanonicalPath(spaces[0].Root, plainRepo) {
		t.Fatalf("桌面端应直接看到 eucli-rd 登记的两个仓库：%s", spacesRaw)
	}
	if spaces[0].ModifiedAt == nil || *spaces[0].ModifiedAt <= 0 {
		t.Fatalf("spaces.list 应附带已登记根目录修改时间：%s", spacesRaw)
	}

	reorderedRaw, code := call("spaces.reorder", map[string]any{"ids": []string{id2, id1}})
	if code != "" {
		t.Fatalf("spaces.reorder 失败：%s", code)
	}
	var reordered []api.Registration
	if err := json.Unmarshal(reorderedRaw, &reordered); err != nil || len(reordered) != 2 || reordered[0].Id != id2 || reordered[1].Id != id1 {
		t.Fatalf("spaces.reorder 返回顺序不对：%s", reorderedRaw)
	}
	cliCode, cliOut := h.cliRaw(base, "space", "list")
	if cliCode != 0 {
		t.Fatalf("eucli-rd space list 失败（退出码 %d）：%s", cliCode, cliOut)
	}
	var cliList []api.Registration
	if err := json.Unmarshal([]byte(cliOut), &cliList); err != nil || len(cliList) != 2 || cliList[0].Id != id2 || cliList[1].Id != id1 {
		t.Fatalf("eucli-rd space list 应实时看到重排后的服务端顺序：%s", cliOut)
	}

	// 2.5 验证自定义 SVG 图标在 CLI、服务端与桌面端之间的读写、校验与清除互通。
	svgA := `<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#1f5f4f"/></svg>`
	setOut := h.succeeded(base, "space", "icon", "set", "--space", id1, "--svg", svgA)
	setSVG, _ := setOut["iconSvg"].(string)
	if !strings.Contains(setSVG, `xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(setSVG, `<circle`) {
		t.Fatalf("eucli-rd space icon set 应返回规范化后的 SVG：%v", setOut)
	}
	getOut := h.succeeded(base, "space", "icon", "get", "--space", id1)
	if got, _ := getOut["iconSvg"].(string); got != setSVG {
		t.Fatalf("eucli-rd space icon get 返回不一致：got=%q want=%q", got, setSVG)
	}
	if badCode, _ := h.cliRaw(base, "space", "icon", "set", "--space", id1, "--svg", `<svg><script>alert(1)</script></svg>`); badCode == 0 {
		t.Fatalf("含 script 的恶意 SVG 必须被服务端拒绝")
	}

	statusRaw, code := call("spaces.status", map[string]any{"space": id1})
	if code != "" {
		t.Fatalf("spaces.status 失败：%s", code)
	}
	var statusView api.Status
	if err := json.Unmarshal(statusRaw, &statusView); err != nil || statusView.IconSvg == nil || *statusView.IconSvg != setSVG {
		t.Fatalf("桌面端 spaces.status 应实时看到 CLI 设置的 SVG 图标：%s", statusRaw)
	}

	svgB := `<svg viewBox="0 0 32 32"><rect width="32" height="32" rx="6" fill="#d08a2c"/></svg>`
	setConsoleRaw, code := call("spaces.setIcon", map[string]any{"space": id1, "iconSvg": svgB})
	if code != "" {
		t.Fatalf("spaces.setIcon 失败：%s", code)
	}
	var updatedReg api.Registration
	if err := json.Unmarshal(setConsoleRaw, &updatedReg); err != nil || updatedReg.IconSvg == nil || !strings.Contains(*updatedReg.IconSvg, `<rect`) {
		t.Fatalf("spaces.setIcon 返回的 Registration 应包含更新后的图标：%s", setConsoleRaw)
	}
	getAfterConsole := h.succeeded(base, "space", "icon", "get", "--space", id1)
	if got, _ := getAfterConsole["iconSvg"].(string); got != *updatedReg.IconSvg {
		t.Fatalf("CLI 应实时看到桌面端更新后的 SVG 图标：got=%q want=%q", got, *updatedReg.IconSvg)
	}

	if _, code := call("spaces.clearIcon", map[string]any{"space": id1}); code != "" {
		t.Fatalf("spaces.clearIcon 失败：%s", code)
	}
	h.succeeded(base, "space", "icon", "clear", "--space", id1)
	getCleared := h.succeeded(base, "space", "icon", "get", "--space", id1)
	if got, _ := getCleared["iconSvg"].(string); got != "" {
		t.Fatalf("清除后 iconSvg 应为空，实际：%q", got)
	}
	stopOnce()

	// 3. 固定端口被占用时快速失败，绝不静默回退到随机端口。
	conflictData := filepath.Join(base, "console-conflict-data")
	conflictServerData := filepath.Join(conflictData, "server")
	conflictPort := freePort(t)
	conflictListen := fmt.Sprintf("127.0.0.1:%d", conflictPort)
	conflictSetup := exec.Command(filepath.Join(bin, exe("eucli-rdd")), "setup", "--data", conflictServerData, "--listen", conflictListen)
	if out, err := conflictSetup.CombinedOutput(); err != nil {
		t.Fatalf("预初始化冲突场景服务画像失败：%v\n%s", err, out)
	}
	blocker, err := net.Listen("tcp", conflictListen)
	if err != nil {
		t.Fatalf("模拟占用端口 %s 失败：%v", conflictListen, err)
	}
	defer func() { _ = blocker.Close() }()

	consoleData = conflictData
	_, callConflict, stopConflict := startBackend("console-conflict.log")
	defer stopConflict()
	if raw, conflictCode := callConflict("connection.get", nil); conflictCode == "" {
		t.Fatalf("固定端口已被占用时应快速失败，不得静默回退随机端口：%s", raw)
	}
}
