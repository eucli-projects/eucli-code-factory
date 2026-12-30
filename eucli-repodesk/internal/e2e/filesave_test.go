package e2e

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"eucli-repodesk/internal/api"
)

// TestFileSaveAndConflictE2E 端到端覆盖：
// 1. 读取磁盘实时文本文件返回 contentHash；
// 2. 携带基线指纹保存成功并原子落盘；
// 3. 外部改动磁盘后以旧指纹保存返回 HTTP 409 + 磁盘最新内容与哈希；
// 4. 携带冲突返回的最新 diskHash 再次保存成功覆盖；
// 5. 未检出分支的 Git 快照与 .git 内部路径一律拒绝保存。
func TestFileSaveAndConflictE2E(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	wsRoot, _, wsWT, _ := h.createMultiRepoWorkspace("filesave")
	notePath := filepath.Join(wsWT, "notes", "edit-me.md")
	writeFile(t, notePath, "hello\nworld\n")

	regWS := h.succeeded(h.base, "space", "register", wsRoot)
	wsID, c := gitViewClient(t, h, regWS["id"].(string))

	wtTarget := "feat/demo"
	readResp, err := c.SpaceFileContentWithResponse(ctx, wsID, &api.SpaceFileContentParams{
		Scope:  api.Target,
		Target: &wtTarget,
		Path:   "notes/edit-me.md",
	})
	if err != nil || readResp.JSON200 == nil || readResp.JSON200.ContentHash == nil || *readResp.JSON200.ContentHash == "" {
		t.Fatalf("读取可编辑文件应返回 contentHash：%v %s", err, readResp.Body)
	}
	baseHash := *readResp.JSON200.ContentHash

	// 1. 正常保存。
	saveResp, err := c.SaveSpaceFileContentWithResponse(ctx, wsID, api.SaveFileRequest{
		Scope:        api.Target,
		Target:       &wtTarget,
		Path:         "notes/edit-me.md",
		Content:      "hello\nfirst-save\n",
		ExpectedHash: &baseHash,
	})
	if err != nil || saveResp.StatusCode() != http.StatusOK || saveResp.JSON200 == nil || saveResp.JSON200.Status != api.Saved || saveResp.JSON200.File == nil || saveResp.JSON200.File.ContentHash == nil {
		t.Fatalf("首次保存应成功：%v status=%d body=%s", err, saveResp.StatusCode(), saveResp.Body)
	}
	savedHash := *saveResp.JSON200.File.ContentHash
	if savedHash == baseHash {
		t.Fatal("保存成功后应返回新 contentHash")
	}
	raw, err := os.ReadFile(notePath)
	if err != nil || string(raw) != "hello\nfirst-save\n" {
		t.Fatalf("落盘内容不符：%q %v", string(raw), err)
	}

	// 2. 外部进程修改同一文件，客户端持旧哈希保存 -> 409 Conflict + 最新磁盘文本。
	writeFile(t, notePath, "hello\nexternal-change\n")
	conflictResp, err := c.SaveSpaceFileContentWithResponse(ctx, wsID, api.SaveFileRequest{
		Scope:        api.Target,
		Target:       &wtTarget,
		Path:         "notes/edit-me.md",
		Content:      "hello\nmy-local-draft\n",
		ExpectedHash: &savedHash,
	})
	if err != nil || conflictResp.StatusCode() != http.StatusConflict || conflictResp.JSON409 == nil {
		t.Fatalf("外部修改后应返回 409 冲突：%v status=%d body=%s", err, conflictResp.StatusCode(), conflictResp.Body)
	}
	cInfo := conflictResp.JSON409.Conflict
	if conflictResp.JSON409.Status != api.Conflict || cInfo == nil || cInfo.DiskState != api.DiskModified || cInfo.DiskContent == nil || *cInfo.DiskContent != "hello\nexternal-change\n" || cInfo.DiskHash == nil || *cInfo.DiskHash == "" {
		t.Fatalf("409 冲突体不符：%+v", conflictResp.JSON409)
	}

	// 3. 用户在冲突对比后选择「保留我的版本并覆盖」：携带最新 diskHash 写入成功。
	resolveResp, err := c.SaveSpaceFileContentWithResponse(ctx, wsID, api.SaveFileRequest{
		Scope:        api.Target,
		Target:       &wtTarget,
		Path:         "notes/edit-me.md",
		Content:      "hello\nmy-local-draft\n",
		ExpectedHash: cInfo.DiskHash,
	})
	if err != nil || resolveResp.StatusCode() != http.StatusOK || resolveResp.JSON200 == nil || resolveResp.JSON200.Status != api.Saved {
		t.Fatalf("冲突解决覆盖保存失败：%v status=%d body=%s", err, resolveResp.StatusCode(), resolveResp.Body)
	}
	raw, err = os.ReadFile(notePath)
	if err != nil || string(raw) != "hello\nmy-local-draft\n" {
		t.Fatalf("冲突覆盖后磁盘内容不对：%q %v", string(raw), err)
	}

	// 4. 未检出分支（Git 快照）与 .git 内部路径一律拒绝保存。
	uncheckedTarget := "release/v1"
	gitSnapResp, err := c.SaveSpaceFileContentWithResponse(ctx, wsID, api.SaveFileRequest{
		Scope:        api.Target,
		Target:       &uncheckedTarget,
		Path:         "README.md",
		Content:      "nope",
		ExpectedHash: cInfo.DiskHash,
	})
	if err != nil || gitSnapResp.StatusCode() != http.StatusBadRequest {
		t.Fatalf("未检出分支应拒绝保存，实际 %v status=%d", err, gitSnapResp.StatusCode())
	}
	gitMetaResp, err := c.SaveSpaceFileContentWithResponse(ctx, wsID, api.SaveFileRequest{
		Scope:        api.Space,
		Path:         "filesave/.git/HEAD",
		Content:      "ref: refs/heads/evil\n",
		ExpectedHash: cInfo.DiskHash,
	})
	if err != nil || gitMetaResp.StatusCode() != http.StatusBadRequest {
		t.Fatalf(".git 内部路径应拒绝保存，实际 %v status=%d", err, gitMetaResp.StatusCode())
	}
}
