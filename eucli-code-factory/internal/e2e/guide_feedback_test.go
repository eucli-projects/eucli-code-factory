package e2e

import (
	"strings"
	"testing"
)

// TestGuideAndFeedback 覆盖服务器内嵌指南获取（默认原始 Markdown 与 --json）以及体系反馈闭环（提交、自动带上下文、筛选、标记已处理/已忽略）。
func TestGuideAndFeedback(t *testing.T) {
	h := newHarness(t)
	root, _ := h.newSpace("guidefb", nil)
	branchName := "001-ux/trial"
	wt := h.openBranch(root, branchName)

	// 1. eucli-cf guide 默认输出 Markdown 目录
	code, raw := h.cliRaw(h.base, "guide")
	if code != 0 || !strings.HasPrefix(raw, "# 可用指南目录") || !strings.Contains(raw, "eucli-cf guide mindset") || !strings.Contains(raw, "eucli-cf guide usage") || !strings.Contains(raw, "eucli-cf guide adapter") || !strings.Contains(raw, "eucli-cf guide perf") {
		t.Fatalf("guide 默认目录输出异常（code=%d）：%s", code, raw)
	}

	// 2. eucli-cf guide <name> 直接输出原始 Markdown 原文
	for name, heading := range map[string]string{
		"mindset": "# 体系心智与原理解析",
		"usage":   "# AI 使用指南",
		"adapter": "# 仓库接入与适配器维护指南",
		"perf":    "# 多分支效率与构建提速指南",
	} {
		code, md := h.cliRaw(h.base, "guide", name)
		if code != 0 || !strings.HasPrefix(md, heading) {
			t.Fatalf("guide %s 原文异常（code=%d）：%.120q", name, code, md)
		}
	}

	// 3. --json 输出 JSON；不存在的指南返回失败并提示可用名称
	code, jGuide := h.cli(h.base, "guide", "show", "usage", "--json")
	if code != 0 || jGuide["name"] != "usage" || !strings.Contains(jGuide["content"].(string), "eucli-cf feedback add") {
		t.Fatalf("guide show --json 结果异常：%v", jGuide)
	}
	code, errResp := h.cli(h.base, "guide", "nonexistent")
	if code != 1 || !strings.Contains(errResp["reason"].(string), "mindset") {
		t.Fatalf("未知指南应失败并列出可用名称（code=%d）：%v", code, errResp)
	}

	// 4. 在分支工作树中提交反馈：服务器自动补全 spaceId、spaceRoot、branch、serverVersion
	code, fb1 := h.cli(wt, "feedback", "add",
		"--kind", "pain",
		"--title", "希望快速查看最近一次失败日志",
		"--detail", "在自测失败时想直接看到 stderr 末尾几行，减少翻目录步骤")
	if code != 0 {
		t.Fatalf("在工作树提交反馈失败：%v", fb1)
	}
	if fb1["id"] != "fb-0001" || fb1["status"] != "open" || fb1["branch"] != branchName || fb1["spaceId"] == nil || fb1["spaceId"] == "" {
		t.Fatalf("工作树内反馈自动上下文异常：%v", fb1)
	}

	// 5. 在开发空间外部提交反馈：同样成功，不要求存在空间/分支
	code, fb2 := h.cli(h.base, "feedback", "add",
		"--kind", "idea",
		"--title", "增加指南关键词检索",
		"--detail", "希望未来支持按关键词搜索指南条目")
	if code != 0 || fb2["id"] != "fb-0002" || fb2["spaceId"] != nil || fb2["branch"] != nil {
		t.Fatalf("空间外反馈结果异常（code=%d）：%v", code, fb2)
	}

	// 6. 列表筛选与状态流转（resolve / dismiss）
	code, listOpen := h.cli(h.base, "feedback", "list")
	if code != 0 || len(listOpen["items"].([]any)) != 2 {
		t.Fatalf("默认 open 列表应有 2 条：%v", listOpen)
	}
	code, listIdea := h.cli(h.base, "feedback", "list", "--kind", "idea")
	if code != 0 || len(listIdea["items"].([]any)) != 1 {
		t.Fatalf("按 idea 筛选应有 1 条：%v", listIdea)
	}

	code, resolved := h.cli(h.base, "feedback", "resolve", "fb-0001", "--note", "已纳入改进清单")
	if code != 0 || resolved["status"] != "resolved" || resolved["note"] != "已纳入改进清单" || resolved["resolvedAt"] == nil {
		t.Fatalf("resolve 失败：%v", resolved)
	}
	code, dismissed := h.cli(h.base, "feedback", "dismiss", "fb-0002", "--note", "当前文档已很精简")
	if code != 0 || dismissed["status"] != "dismissed" {
		t.Fatalf("dismiss 失败：%v", dismissed)
	}

	code, listAfter := h.cli(h.base, "feedback", "list")
	if code != 0 || len(listAfter["items"].([]any)) != 0 {
		t.Fatalf("全部处理后 open 列表应为空：%v", listAfter)
	}
	code, listAll := h.cli(h.base, "feedback", "list", "--status", "all")
	if code != 0 || len(listAll["items"].([]any)) != 2 {
		t.Fatalf("all 列表应包含全部 2 条：%v", listAll)
	}
}
