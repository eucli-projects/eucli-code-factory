package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func httpGetText(t *testing.T, url string) string {
	t.Helper()
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s 失败：%v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", url, err)
	}
	return strings.TrimSpace(string(body))
}

func httpPostJSON(t *testing.T, url string, payload any) {
	t.Helper()
	b, _ := json.Marshal(payload)
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s 失败：%v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s 返回 %d", url, resp.StatusCode)
	}
}

// TestDevLoopDataSeedAndDebugInstance 覆盖开发期送水送电：
// 1) 未提交改动时允许执行 data seed 与 instance start/stop，且不写入自测合格记录；
// 2) instance start --seed 启动后保持后台运行，可直接访问端口并读写数据，不带 --seed 重启时保留调试数据；
// 3) verify 与 branch retire 执行前自动停掉运行中的调试实例，不抢端口、不留僵尸进程。
func TestDevLoopDataSeedAndDebugInstance(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("devloop", map[string]string{
		"seed-spec.txt": "user=alice\n",
		"greeting.txt":  "v1\n",
	})

	name := "001-dev/debug"
	wt := h.openBranch(root, name)

	// 在工作树里制造未提交改动，验证开发期命令允许未提交改动并立即反映到运行结果。
	writeFile(t, filepath.Join(wt, "seed-spec.txt"), "user=alice-wip\nitem=book\n")
	writeFile(t, filepath.Join(wt, "greeting.txt"), "wip-v2\n")

	// 1) data seed：清空数据根、用当前分支脚本生成干净基线数据后停机。
	seeded := h.succeeded(wt, "data", "seed")
	if seeded["applicable"] != true || seeded["branch"] != name {
		t.Fatalf("data seed 应成功：%v", seeded)
	}
	dataRoot, _ := seeded["dataRoot"].(string)
	rawBase, err := os.ReadFile(filepath.Join(dataRoot, "baseline.json"))
	if err != nil || !strings.Contains(string(rawBase), `"user":"alice-wip"`) || !strings.Contains(string(rawBase), `"item":"book"`) {
		t.Fatalf("data seed 应按当前分支未提交脚本生成基线数据，实际：%q，err=%v", rawBase, err)
	}

	// 2) instance start --seed：保持后台运行，可直接通过端口访问。
	started := h.succeeded(wt, "instance", "start", "--seed")
	if started["applicable"] != true {
		t.Fatalf("instance start 应成功：%v", started)
	}
	port := int(started["portBase"].(float64))
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	if got := httpGetText(t, baseURL+"/hello"); got != "001-debug" {
		t.Fatalf("/hello 应返回实例后缀 001-debug，实际 %q", got)
	}
	if got := httpGetText(t, baseURL+"/greeting"); got != "wip-v2" {
		t.Fatalf("/greeting 应反映未提交改动 wip-v2，实际 %q", got)
	}
	if got := httpGetText(t, baseURL+"/baseline"); !strings.Contains(got, `"item":"book"`) {
		t.Fatalf("/baseline 应包含基线数据，实际 %q", got)
	}

	// 状态中应标明 debugRunning=true 且没有写入自测记录。
	_, st := h.cli(root, "status")
	br := st["branches"].([]any)[0].(map[string]any)
	if br["debugRunning"] != true || br["lastVerify"] != nil {
		t.Fatalf("调试实例启动后应标明 debugRunning=true 且不写自测记录：%v", br)
	}

	// 调试期间写入一条临时数据，再用不带 --seed 的 instance start 重启：应自动停旧实例并保留临时数据。
	httpPostJSON(t, baseURL+"/baseline", map[string]string{"key": "debug", "value": "kept"})
	writeFile(t, filepath.Join(wt, "greeting.txt"), "wip-v3\n")
	h.succeeded(wt, "instance", "start")
	if got := httpGetText(t, baseURL+"/greeting"); got != "wip-v3" {
		t.Fatalf("重启后应加载新构建 wip-v3，实际 %q", got)
	}
	if got := httpGetText(t, baseURL+"/baseline"); !strings.Contains(got, `"debug":"kept"`) {
		t.Fatalf("不带 --seed 重启应保留调试数据，实际 %q", got)
	}

	// 3) 提交代码后直接 verify（刻意不手动 stop）：服务器应先自动停掉调试实例再跑 verify，不抢端口。
	gitRun(t, wt, "add", "seed-spec.txt", "greeting.txt")
	gitRun(t, wt, "commit", "-q", "-m", "commit wip")
	h.verify(wt)

	// verify 结束后调试实例已停，再次 instance stop 应幂等返回 stopped=false。
	stopped := h.succeeded(wt, "instance", "stop")
	if stopped["stopped"] != false {
		t.Fatalf("已停机后再次 instance stop 应返回 stopped=false：%v", stopped)
	}

	// 4) 再次启动调试实例后直接 branch retire：应自动停机并顺利退役。
	h.succeeded(wt, "instance", "start")
	h.succeeded(root, "branch", "retire", name)
	if _, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get(baseURL + "/health"); err == nil {
		t.Fatalf("退役后后台调试实例应已被停止，不应继续监听 %s", baseURL)
	}
}

// TestBaselineScriptInVerifyAndPR 覆盖分支基线脚本（无中心化种子库）与 PR 协作：
// 分支演进基线脚本并自测，提交 PR 后由外部在源码仓库手动合入主分支，再标记 PR 为 merged 并退役分支；
// 全程不使用合并队列，且不创建中心化的 shared/seeds 目录。
func TestBaselineScriptInVerifyAndPR(t *testing.T) {
	h := newHarness(t, 0)
	root, src := h.newSpace("baseline", map[string]string{"seed-spec.txt": "user=alice\n"})

	name := "001-base/enrich"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "seed-spec.txt", "user=alice-v2\nitem=pen\n")
	h.verify(wt)
	created := prCommand[prView](t, h, wt, "pr", "create", "--title", "更新基线脚本", "--desc", "**基线脚本**新增 `item=pen`")
	if created.ID != "pr-001" || created.Status != "open" || created.Branch != name || !created.HeadMatchesPR {
		t.Fatalf("创建 PR 的结果不对：%+v", created)
	}

	// 外部的合并者在源码仓库手动合入分支：eucli-cfd 不参与任何自动合并。
	gitRun(t, src, "merge", "--no-ff", name, "-m", "manual merge")
	if got := strings.TrimSpace(readFile(t, filepath.Join(src, "seed-spec.txt"))); !strings.Contains(got, "item=pen") {
		t.Fatalf("main 应已包含更新后的基线脚本：%q", got)
	}

	merged := prCommand[prView](t, h, root, "pr", "merge", "pr-001", "--note", "已在源码仓库手动合并")
	if merged.Status != "merged" {
		t.Fatalf("标记合并后的 PR 状态不对：%+v", merged)
	}
	h.succeeded(root, "branch", "retire", name)
	retired := prCommand[prView](t, h, root, "pr", "show", "pr-001")
	if retired.Status != "merged" || retired.BranchExists {
		t.Fatalf("退役后历史 PR 应保留并标记分支不存在：%+v", retired)
	}

	// 确认共享区不再创建 seeds 目录。
	if _, err := os.Stat(filepath.Join(root, "shared", "seeds")); !os.IsNotExist(err) {
		t.Fatalf("取消中心化种子库后不应存在 shared/seeds 目录：%v", err)
	}
}
