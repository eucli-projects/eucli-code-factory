package e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"eucli-repodesk/internal/api"
)

// TestConsoleBackendBuiltinAndExternalSwitch 验证控制台后台：
// 1. 首次零配置启动自动拉起同目录内置 eucli-rdd 并直连（无需手工填地址与 Key）；
// 2. 在内置服务器上完成普通仓库登记、状态查询与只读 Git 视图全套接口；
// 3. 切换到外部独立 eucli-rdd 服务器与切回内置服务器；
// 4. 错误归类（unauthorized / bad-params / server-error / unknown-method）。
func TestConsoleBackendBuiltinAndExternalSwitch(t *testing.T) {
	h := newHarness(t)
	wsRoot, _, _ := h.createDevSpace("external-ws")
	h.succeeded(h.base, "space", "register", wsRoot)
	plainRepo, plainWT := h.createOrdinaryRepo("builtin-repo")
	h.commitFile(plainWT, "hello.txt", "hello builtin\n")

	consoleData := t.TempDir()
	cmd := exec.Command(filepath.Join(h.bin, exe("eucli-repodesk-backend")))
	cmd.Env = append(append([]string{}, h.env...),
		"FW_APP_SESSION_TOKEN=e2e-token", "FW_APP_DATA_DIR="+consoleData)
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

	conn, _, err := websocket.DefaultDialer.Dial(readyInfo.IPC.URL+"?token=e2e-token", nil)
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
		!strings.HasPrefix(connView.Server, "http://127.0.0.1:") || !strings.HasSuffix(connView.KeyMasked, "********") {
		t.Fatalf("默认内置连接状态不对：%s", connRaw)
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
