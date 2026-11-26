// Package guide 提供内嵌在 eucli-cfd 中的面向人与 AI 的体系指南文档。
package guide

import (
	"embed"
	"fmt"
	"strings"
)

//go:generate go run sync.go

//go:embed docs/*.md
var embedded embed.FS

// Meta 描述一篇指南的元数据。
type Meta struct {
	Name    string
	Title   string
	Summary string
	When    string
}

// Guide 是一篇完整的指南文档。
type Guide struct {
	Meta
	Content string
}

type entry struct {
	meta Meta
	file string
}

var catalog = []entry{
	{
		meta: Meta{
			Name:    "mindset",
			Title:   "体系心智与原理解析",
			Summary: "用通俗大白话讲透体系本质（What）与各项机制的设计初衷（Why）",
			When:    "首次进入开发空间，或对某条规矩背后的原因有疑问时",
		},
		file: "docs/mindset.md",
	},
	{
		meta: Meta{
			Name:    "usage",
			Title:   "AI 使用指南",
			Summary: "日常业务开发红线与角色边界、单元测试端口纪律、开发调试与交卷门禁、PR 协作工作流、急救表与反馈用法（How）",
			When:    "日常在开发空间内进行业务开发时必读",
		},
		file: "docs/usage.md",
	},
	{
		meta: Meta{
			Name:    "adapter",
			Title:   "仓库接入与适配器维护指南",
			Summary: "新仓库接入与老仓库维护 .dev-tools\\adapter.toml、7 条契约命令、两类端口边界与基线脚本的实操手册（How）",
			When:    "接入新仓库、维护 .dev-tools\\ 适配器或编写基线数据脚本时必读（与 perf 配套阅读）",
		},
		file: "docs/adapter.md",
	},
	{
		meta: Meta{
			Name:    "perf",
			Title:   "多分支效率与构建提速指南",
			Summary: "纯粹聚焦多分支并行提速：耗时定位、依赖共享缓存、编译缓存共享与成品隔离、verify 门禁轻重分层（How）",
			When:    "接入新仓库或维护 .dev-tools\\ 适配器时必读（与 adapter 配套）；老仓库排查开分支、构建或自测变慢时查阅",
		},
		file: "docs/perf.md",
	},
}

// List 返回所有可用指南的元数据目录。
func List() []Meta {
	out := make([]Meta, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, e.meta)
	}
	return out
}

// Names 返回所有可用指南的短名称列表。
func Names() []string {
	out := make([]string, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, e.meta.Name)
	}
	return out
}

// Get 按名称读取一篇指南全文。
func Get(name string) (Guide, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, e := range catalog {
		if e.meta.Name == key {
			raw, err := embedded.ReadFile(e.file)
			if err != nil {
				return Guide{}, fmt.Errorf("读取内嵌指南 %q 失败：%w", key, err)
			}
			return Guide{Meta: e.meta, Content: strings.ReplaceAll(string(raw), "\r\n", "\n")}, nil
		}
	}
	return Guide{}, fmt.Errorf("未找到指南 %q；可用指南：%s", name, strings.Join(Names(), "、"))
}
