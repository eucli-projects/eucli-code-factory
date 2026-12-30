package e2e

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

func gitViewClient(t *testing.T, h *harness, spaceID string) (api.SpaceID, *api.ClientWithResponses) {
	t.Helper()
	server, key := h.connection()
	c, err := rddclient.New(server, key, rddclient.DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	return spaceID, c
}

// TestGitView 覆盖 Git 视图：已检出工作树、未检出本地分支、提交图（含合并）、提交详情、
// 未提交改动、文件两侧内容、长轮询唤醒与越界/非法目标拒绝。
func TestGitView(t *testing.T) {
	h := newHarness(t)
	root, repo, wt, _ := h.createMultiRepoWorkspace("gitview")
	reg := h.succeeded(h.base, "space", "register", root)
	id, c := gitViewClient(t, h, reg["id"].(string))
	ctx := context.Background()

	const wtBranch = "feat/demo"
	const refOnlyBranch = "release/v1"

	// 目标：默认返回首个子仓库的目标（主工作树在前，随后是关联工作树与未检出的本地分支）。
	targets, err := c.GitViewTargetsWithResponse(ctx, id, nil)
	if err != nil || targets.JSON200 == nil {
		t.Fatalf("获取目标失败：%v %s", err, targets.Body)
	}
	list := targets.JSON200.Targets
	if len(list) != 3 || !list[0].Main || !list[0].CheckedOut || list[0].Name != "trunk" {
		t.Fatalf("主目标不对：%+v", list)
	}
	if list[1].Name != wtBranch || !list[1].CheckedOut || list[1].Worktree == nil {
		t.Fatalf("工作树目标不对：%+v", list[1])
	}
	if list[2].Name != refOnlyBranch || list[2].CheckedOut || list[2].Worktree != nil || list[2].Head == nil {
		t.Fatalf("未检出本地分支目标不对：%+v", list[2])
	}

	// 指定第二子仓库（management）可独立查看其目标与提交历史。
	mgmtRepo := "management"
	mgmtTargets, err := c.GitViewTargetsWithResponse(ctx, id, &api.GitViewTargetsParams{Repo: &mgmtRepo})
	if err != nil || mgmtTargets.JSON200 == nil || len(mgmtTargets.JSON200.Targets) != 1 || mgmtTargets.JSON200.Targets[0].Name != "main" {
		t.Fatalf("第二子仓库目标不对：%v %s", err, mgmtTargets.Body)
	}
	mgmtLog, err := c.GitViewLogWithResponse(ctx, id, &api.GitViewLogParams{Repo: &mgmtRepo})
	if err != nil || mgmtLog.JSON200 == nil || len(mgmtLog.JSON200.Commits) != 1 {
		t.Fatalf("第二子仓库提交图不对：%v %s", err, mgmtLog.Body)
	}

	// 在工作树提交、主分支提交并合并。
	h.commitFile(wt, "feat.txt", "a\nb\n")
	feat := h.head(wt)
	h.commitFile(repo, "main.txt", "m\n")
	gitRun(t, repo, "merge", "-q", "--no-ff", wtBranch, "-m", "合并 feat")
	merge := h.head(repo)

	log, err := c.GitViewLogWithResponse(ctx, id, &api.GitViewLogParams{})
	if err != nil || log.JSON200 == nil {
		t.Fatalf("获取提交图失败：%v %s", err, log.Body)
	}
	commits := log.JSON200.Commits
	if len(commits) != 4 || commits[0].Id != merge || len(commits[0].Parents) != 2 || log.JSON200.HasMore {
		t.Fatalf("提交图不对：%+v", log.JSON200)
	}

	// 指定未检出本地分支也可查看其提交历史。
	refOnly := refOnlyBranch
	refLog, err := c.GitViewLogWithResponse(ctx, id, &api.GitViewLogParams{Target: &refOnly})
	if err != nil || refLog.JSON200 == nil || len(refLog.JSON200.Commits) != 1 {
		t.Fatalf("未检出本地分支的提交图不对：%v %s", err, refLog.Body)
	}
	// 未检出本地分支查未提交改动应明确拒绝。
	if r, err := c.GitViewStatusWithResponse(ctx, id, &api.GitViewStatusParams{Target: refOnlyBranch}); err != nil ||
		r.JSONDefault == nil || !strings.Contains(r.JSONDefault.Error, "未检出到工作树") {
		t.Fatalf("未检出本地分支查状态应明确拒绝：%v %s", err, r.Body)
	}

	detail, err := c.GitViewCommitWithResponse(ctx, id, feat, nil)
	if err != nil || detail.JSON200 == nil {
		t.Fatalf("获取提交详情失败：%v %s", err, detail.Body)
	}
	if f := detail.JSON200.Files; len(f) != 1 || f[0].Path != "feat.txt" || f[0].Kind != api.Added ||
		f[0].Stats == nil || f[0].Stats.Added != 2 {
		t.Fatalf("提交详情不对：%+v", detail.JSON200)
	}

	// 长轮询与暂存/未暂存改动。
	v0 := changesVersion(t, c, id, wtBranch, 0)
	writeFile(t, filepath.Join(wt, "feat.txt"), "a\nB\n")
	gitRun(t, wt, "add", "feat.txt")
	writeFile(t, filepath.Join(wt, "feat.txt"), "a\nB\nc\n")
	writeFile(t, filepath.Join(wt, "new.txt"), "new\n")
	start := time.Now()
	v1 := changesVersion(t, c, id, wtBranch, v0)
	if v1 == v0 || time.Since(start) > 10*time.Second {
		t.Fatalf("文件变化后应及时收到新版本号：%d → %d（%s）", v0, v1, time.Since(start))
	}
	waitStatus(t, c, id, wtBranch, func(st *api.GitWorktreeStatus) bool { return len(st.Staged) == 1 && len(st.Unstaged) == 2 })

	file := func(p api.GitViewFileParams) api.GitFilePair {
		t.Helper()
		r, err := c.GitViewFileWithResponse(ctx, id, &p)
		if err != nil || r.JSON200 == nil {
			t.Fatalf("获取文件两侧失败：%v %s", err, r.Body)
		}
		return *r.JSON200
	}
	target, commit := wtBranch, feat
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

	// 越界路径与不存在目标拒绝。
	if r, err := c.GitViewFileWithResponse(ctx, id, &api.GitViewFileParams{Side: api.GitViewFileParamsSideUnstaged, Target: &target, Path: "../etc/passwd"}); err != nil ||
		r.JSONDefault == nil || !strings.Contains(r.JSONDefault.Error, "不合法") {
		t.Fatalf("越界路径应被拒绝：%v %s", err, r.Body)
	}
	if r, err := c.GitViewStatusWithResponse(ctx, id, &api.GitViewStatusParams{Target: "no-such-branch"}); err != nil ||
		r.JSONDefault == nil || !strings.Contains(r.JSONDefault.Error, "不存在") {
		t.Fatalf("不存在的目标应被拒绝：%v %s", err, r.Body)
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
