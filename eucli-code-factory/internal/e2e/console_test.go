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

	"eucli-code-factory/internal/api"
)

// TestConsoleBackend 覆盖控制台后台小进程：就绪行、令牌、连接保存、转交服务器与错误归类。
func TestConsoleBackend(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("console", nil)

	cmd := exec.Command(filepath.Join(h.bin, exe("eucli-cf-console")))
	cmd.Env = append(append([]string{}, h.env...),
		"FW_APP_SESSION_TOKEN=e2e-token", "FW_APP_DATA_DIR="+t.TempDir())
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

	// 读第一行就绪信息，最多等 10 秒。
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

	// consoleResponse 是控制台后台的响应帧。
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
	// call 发送一个请求并返回结果与错误码；成功时错误码为空。
	call := func(method string, params any) (json.RawMessage, string) {
		t.Helper()
		seq++
		id := strconv.Itoa(seq)
		if err := conn.WriteJSON(map[string]any{"id": id, "type": "request", "method": method, "params": params}); err != nil {
			t.Fatalf("发送 %s 失败：%v", method, err)
		}
		if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var resp consoleResponse
		if err := conn.ReadJSON(&resp); err != nil {
			t.Fatalf("读取 %s 的响应失败：%v", method, err)
		}
		if resp.ID != id || resp.Type != "response" {
			t.Fatalf("%s 的响应帧不对：%+v", method, resp)
		}
		if resp.OK {
			return resp.Result, ""
		}
		if resp.Error == nil || resp.Error.Code == "" || resp.Error.Message == "" {
			t.Fatalf("%s 失败时应带错误码与原因：%+v", method, resp)
		}
		return nil, resp.Error.Code
	}

	server, key := h.connection()
	if _, code := call("connection.save", map[string]string{"server": server, "key": key}); code != "" {
		t.Fatalf("保存连接失败：%s", code)
	}

	ping, code := call("server.ping", nil)
	if code != "" {
		t.Fatalf("ping 失败：%s", code)
	}
	var pingInfo api.Ping
	if err := json.Unmarshal(ping, &pingInfo); err != nil || pingInfo.ApiVersion != api.APIVersion {
		t.Fatalf("接口版本应为 %s：%s", api.APIVersion, ping)
	}

	spaces, code := call("spaces.list", nil)
	if code != "" {
		t.Fatalf("列出开发空间失败：%s", code)
	}
	var list []api.Registration
	if err := json.Unmarshal(spaces, &list); err != nil || len(list) != 1 {
		t.Fatalf("应恰好有一个开发空间：%s", spaces)
	}
	if !strings.EqualFold(filepath.Clean(list[0].Root), filepath.Clean(root)) {
		t.Fatalf("开发空间 %s 与 %s 应是同一目录", list[0].Root, root)
	}

	status, code := call("spaces.status", map[string]string{"space": list[0].Id})
	if code != "" {
		t.Fatalf("查询开发空间状态失败：%s", code)
	}
	var st api.Status
	if err := json.Unmarshal(status, &st); err != nil || st.MainBranch == "" {
		t.Fatalf("状态里应有 main 分支名：%s", status)
	}

	// 经控制台后台开分支与刷新端口。
	spaceID := list[0].Id
	opened, code := call("branches.open", map[string]any{"space": spaceID, "branch": "001-console/pr"})
	if code != "" {
		t.Fatalf("开分支失败：%s", code)
	}
	var openedBranch api.OpenedBranch
	if err := json.Unmarshal(opened, &openedBranch); err != nil || openedBranch.Instance != "001-pr" || openedBranch.Worktree == "" {
		t.Fatalf("开分支的结果不对：%s", opened)
	}
	wt := openedBranch.Worktree
	if _, code := call("branches.refreshPorts", map[string]any{"space": spaceID, "branch": "001-console/pr"}); code != "" {
		t.Fatalf("刷新端口失败：%s", code)
	}

	// PR 看板：在分支上提交，再通过控制台后台完成创建、列表、详情与状态流转。
	h.commitFile(wt, "console.txt", "console\n")
	commit := h.head(wt)

	created, code := call("prs.create", map[string]any{
		"space": spaceID, "branch": "001-console/pr", "title": "控制台创建", "description": "经 WebSocket 创建",
	})
	if code != "" {
		t.Fatalf("创建 PR 失败：%s", code)
	}
	var createdPR api.PullRequest
	if err := json.Unmarshal(created, &createdPR); err != nil || createdPR.Id != "pr-001" ||
		createdPR.Status != api.PullRequestStatusOpen || createdPR.Commit != commit {
		t.Fatalf("创建 PR 的结果不对：%s", created)
	}

	prList, code := call("prs.list", map[string]any{"space": spaceID, "status": "open"})
	if code != "" {
		t.Fatalf("列出 PR 失败：%s", code)
	}
	var prs api.PullRequestList
	if err := json.Unmarshal(prList, &prs); err != nil || len(prs.Items) != 1 || prs.Items[0].Id != "pr-001" {
		t.Fatalf("open 的 PR 应恰好一条：%s", prList)
	}

	detail, code := call("prs.get", map[string]any{"space": spaceID, "prId": "pr-001"})
	if code != "" {
		t.Fatalf("查询 PR 详情失败：%s", code)
	}
	var detailPR api.PullRequest
	if err := json.Unmarshal(detail, &detailPR); err != nil || detailPR.Id != "pr-001" ||
		detailPR.Branch != "001-console/pr" || !detailPR.HeadMatchesPR {
		t.Fatalf("PR 详情不对：%s", detail)
	}

	updated, code := call("prs.update", map[string]any{"space": spaceID, "prId": "pr-001", "status": "merged", "note": "ok"})
	if code != "" {
		t.Fatalf("更新 PR 状态失败：%s", code)
	}
	var updatedPR api.PullRequest
	if err := json.Unmarshal(updated, &updatedPR); err != nil || updatedPR.Status != api.PullRequestStatusMerged ||
		updatedPR.Note == nil || *updatedPR.Note != "ok" {
		t.Fatalf("更新 PR 状态的结果不对：%s", updated)
	}

	// Git 视图：界面经后台转交服务器，形状原样返回。
	targets, code := call("gitview.targets", map[string]any{"space": spaceID})
	if code != "" {
		t.Fatalf("获取 Git 视图目标失败：%s", code)
	}
	var targetList api.GitTargetList
	if err := json.Unmarshal(targets, &targetList); err != nil || len(targetList.Targets) < 2 ||
		!targetList.Targets[0].Main {
		t.Fatalf("Git 视图目标不对：%s", targets)
	}
	head := targetList.Targets[1].Head
	if head == nil {
		t.Fatalf("登记分支应带当前提交：%s", targets)
	}
	logPage, code := call("gitview.log", map[string]any{"space": spaceID, "limit": 5})
	if code != "" {
		t.Fatalf("获取提交历史失败：%s", code)
	}
	var logs api.GitLogPage
	if err := json.Unmarshal(logPage, &logs); err != nil || len(logs.Commits) == 0 {
		t.Fatalf("提交历史不对：%s", logPage)
	}
	detailJSON, code := call("gitview.commit", map[string]any{"space": spaceID, "commit": *head})
	if code != "" {
		t.Fatalf("获取提交详情失败：%s", code)
	}
	var commitDetail api.GitCommitDetail
	if err := json.Unmarshal(detailJSON, &commitDetail); err != nil || commitDetail.Id != *head || len(commitDetail.Files) == 0 {
		t.Fatalf("提交详情不对：%s", detailJSON)
	}
	statusJSON, code := call("gitview.status", map[string]any{"space": spaceID, "target": targetList.Targets[1].Name})
	if code != "" {
		t.Fatalf("获取工作区状态失败：%s", code)
	}
	var worktree api.GitWorktreeStatus
	if err := json.Unmarshal(statusJSON, &worktree); err != nil || worktree.Head == nil || *worktree.Head != *head {
		t.Fatalf("工作区状态不对：%s", statusJSON)
	}
	fileJSON, code := call("gitview.file", map[string]any{"space": spaceID, "side": "commit", "commit": *head,
		"path": commitDetail.Files[0].Path})
	if code != "" {
		t.Fatalf("获取文件两侧内容失败：%s", code)
	}
	var pair api.GitFilePair
	if err := json.Unmarshal(fileJSON, &pair); err != nil || pair.After.Kind == "" {
		t.Fatalf("文件两侧内容不对：%s", fileJSON)
	}
	changesJSON, code := call("gitview.changes", map[string]any{"space": spaceID,
		"target": targetList.Targets[1].Name, "since": 0})
	if code != "" {
		t.Fatalf("开始关注目标失败：%s", code)
	}
	var changes api.GitChanges
	if err := json.Unmarshal(changesJSON, &changes); err != nil || changes.Version == 0 {
		t.Fatalf("版本号不对：%s", changesJSON)
	}
	if _, code := call("gitview.status", map[string]any{"space": spaceID}); code != "bad-params" {
		t.Fatalf("缺少 target 时应返回 bad-params，实际 %q", code)
	}
	if _, code := call("gitview.file", map[string]any{"space": spaceID, "side": "unstaged", "target": targetList.Targets[1].Name,
		"path": "../etc/passwd"}); code != "server-error" {
		t.Fatalf("越界路径应被服务器拒绝，实际 %q", code)
	}

	if _, code := call("connection.save", map[string]string{"server": server, "key": "wrong"}); code != "" {
		t.Fatalf("保存错误的 Key 也应先成功写入：%s", code)
	}
	if _, code := call("spaces.list", nil); code != "unauthorized" {
		t.Fatalf("Key 错误时应返回 unauthorized，实际 %q", code)
	}
}
