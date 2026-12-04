package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// gitViewClient 连接测试服务器，返回开发空间 ID 与客户端。
func gitViewClient(t *testing.T, h *harness, root string) (api.SpaceID, *api.ClientWithResponses) {
	t.Helper()
	server, key := h.connection()
	c, err := cfdclient.New(server, key, cfdclient.DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	loc := h.succeeded(root, "status")
	id, _ := loc["id"].(string)
	if id == "" {
		t.Fatalf("状态里没有开发空间 ID：%v", loc)
	}
	return id, c
}

// TestGitView 覆盖 Git 视图：目标清单、提交图（含合并）、提交详情、未提交改动、文件两侧内容与变化通知。
func TestGitView(t *testing.T) {
	h := newHarness(t)
	root, repo := h.newSpace("gitview", nil)
	const name = "001-gv/feat"
	wt := h.openBranch(root, name)
	id, c := gitViewClient(t, h, root)
	ctx := context.Background()

	// 目标：主分支在前，登记分支随后，各自带 HEAD。
	targets, err := c.GitViewTargetsWithResponse(ctx, id)
	if err != nil || targets.JSON200 == nil {
		t.Fatalf("获取目标失败：%v %s", err, targets.Body)
	}
	list := targets.JSON200.Targets
	if len(list) != 2 || !list[0].Main || list[0].Name != "trunk" || list[1].Name != name || list[1].Head == nil {
		t.Fatalf("目标清单不对：%+v", list)
	}

	// 分支上提交一次，主分支上提交一次并合并分支：提交图从全部目标出发，合并提交带两个父提交。
	h.commitFile(wt, "feat.txt", "a\nb\n")
	feat := h.head(wt)
	h.commitFile(repo, "main.txt", "m\n")
	gitRun(t, repo, "merge", "-q", "--no-ff", name, "-m", "合并 feat")
	merge := h.head(repo)

	log, err := c.GitViewLogWithResponse(ctx, id, &api.GitViewLogParams{})
	if err != nil || log.JSON200 == nil {
		t.Fatalf("获取提交图失败：%v %s", err, log.Body)
	}
	commits := log.JSON200.Commits
	if len(commits) != 4 || commits[0].Id != merge || len(commits[0].Parents) != 2 || log.JSON200.HasMore {
		t.Fatalf("提交图不对：%+v", log.JSON200)
	}
	only := name
	branchLog, err := c.GitViewLogWithResponse(ctx, id, &api.GitViewLogParams{Target: &only})
	if err != nil || branchLog.JSON200 == nil || len(branchLog.JSON200.Commits) != 2 || branchLog.JSON200.Commits[0].Id != feat {
		t.Fatalf("只看分支的提交图不对：%v %s", err, branchLog.Body)
	}

	detail, err := c.GitViewCommitWithResponse(ctx, id, feat)
	if err != nil || detail.JSON200 == nil {
		t.Fatalf("获取提交详情失败：%v %s", err, detail.Body)
	}
	if f := detail.JSON200.Files; len(f) != 1 || f[0].Path != "feat.txt" || f[0].Kind != api.Added ||
		f[0].Stats == nil || f[0].Stats.Added != 2 {
		t.Fatalf("提交详情不对：%+v", detail.JSON200)
	}

	// 开始关注分支，随后在分支上暂存一处、再改一处：变化通知唤醒长轮询，状态分出已暂存与未暂存。
	v0 := changesVersion(t, c, id, name, 0)
	writeFile(t, filepath.Join(wt, "feat.txt"), "a\nB\n")
	gitRun(t, wt, "add", "feat.txt")
	writeFile(t, filepath.Join(wt, "feat.txt"), "a\nB\nc\n")
	writeFile(t, filepath.Join(wt, "new.txt"), "new\n")
	start := time.Now()
	v1 := changesVersion(t, c, id, name, v0)
	if v1 == v0 || time.Since(start) > 10*time.Second {
		t.Fatalf("文件变化后应及时收到新版本号：%d → %d（%s）", v0, v1, time.Since(start))
	}
	waitStatus(t, c, id, name, func(st *api.GitWorktreeStatus) bool { return len(st.Staged) == 1 && len(st.Unstaged) == 2 })

	status, err := c.GitViewStatusWithResponse(ctx, id, &api.GitViewStatusParams{Target: name})
	if err != nil || status.JSON200 == nil {
		t.Fatalf("获取状态失败：%v %s", err, status.Body)
	}
	st := status.JSON200
	if st.Head == nil || *st.Head != feat || st.Staged[0].Path != "feat.txt" || st.Staged[0].Stats.Added != 1 ||
		st.Staged[0].Stats.Removed != 1 {
		t.Fatalf("已暂存改动不对：%+v", st)
	}

	// 文件两侧：已暂存是 HEAD → 暂存区，未暂存是暂存区 → 工作树，提交是父提交 → 提交。
	file := func(p api.GitViewFileParams) api.GitFilePair {
		t.Helper()
		r, err := c.GitViewFileWithResponse(ctx, id, &p)
		if err != nil || r.JSON200 == nil {
			t.Fatalf("获取文件两侧失败：%v %s", err, r.Body)
		}
		return *r.JSON200
	}
	target, commit := name, feat
	staged := file(api.GitViewFileParams{Side: api.GitViewFileParamsSideStaged, Target: &target, Path: "feat.txt"})
	if text(staged.Before) != "a\nb\n" || text(staged.After) != "a\nB\n" {
		t.Fatalf("已暂存的两侧不对：%+v", staged)
	}
	unstaged := file(api.GitViewFileParams{Side: api.GitViewFileParamsSideUnstaged, Target: &target, Path: "feat.txt"})
	if text(unstaged.Before) != "a\nB\n" || text(unstaged.After) != "a\nB\nc\n" {
		t.Fatalf("未暂存的两侧不对：%+v", unstaged)
	}
	added := file(api.GitViewFileParams{Side: api.GitViewFileParamsSideCommit, Commit: &commit, Path: "feat.txt"})
	if added.Before.Kind != api.Absent || text(added.After) != "a\nb\n" {
		t.Fatalf("提交中新增文件的两侧不对：%+v", added)
	}

	// 参数错误与越界路径直接拒绝。
	bad := "../etc/passwd"
	if r, err := c.GitViewFileWithResponse(ctx, id, &api.GitViewFileParams{Side: api.GitViewFileParamsSideUnstaged, Target: &target, Path: bad}); err != nil ||
		r.JSONDefault == nil || !strings.Contains(r.JSONDefault.Error, "不合法") {
		t.Fatalf("越界路径应被拒绝：%v %s", err, r.Body)
	}
	if r, err := c.GitViewStatusWithResponse(ctx, id, &api.GitViewStatusParams{Target: "001-gv/none"}); err != nil ||
		r.JSONDefault == nil || !strings.Contains(r.JSONDefault.Error, "不存在") {
		t.Fatalf("未登记的目标应被拒绝：%v %s", err, r.Body)
	}

	// 退役后分支不再是目标。
	h.succeeded(root, "branch", "retire", name)
	if r, err := c.GitViewTargetsWithResponse(ctx, id); err != nil || r.JSON200 == nil || len(r.JSON200.Targets) != 1 {
		t.Fatalf("退役后只剩主分支：%v %s", err, r.Body)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("退役后工作树应被删除：%v", err)
	}
}

func changesVersion(t *testing.T, c *api.ClientWithResponses, id api.SpaceID, target string, since int64) int64 {
	t.Helper()
	r, err := c.GitViewChangesWithResponse(context.Background(), id, &api.GitViewChangesParams{Target: target, Since: &since})
	if err != nil || r.JSON200 == nil {
		t.Fatalf("长轮询失败：%v %s", err, r.Body)
	}
	return r.JSON200.Version
}

// waitStatus 等到状态满足条件；变化通知可能先于全部文件写完到达，因此按版本号继续等。
func waitStatus(t *testing.T, c *api.ClientWithResponses, id api.SpaceID, target string, ok func(*api.GitWorktreeStatus) bool) {
	t.Helper()
	var since int64
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		r, err := c.GitViewStatusWithResponse(context.Background(), id, &api.GitViewStatusParams{Target: target})
		if err == nil && r.JSON200 != nil && ok(r.JSON200) {
			return
		}
		since = changesVersion(t, c, id, target, since)
	}
	t.Fatal("等待工作区状态超时")
}

func text(c api.GitContent) string {
	if c.Kind != api.Text || c.Text == nil {
		return "<" + string(c.Kind) + ">"
	}
	return strings.ReplaceAll(*c.Text, "\r\n", "\n")
}
