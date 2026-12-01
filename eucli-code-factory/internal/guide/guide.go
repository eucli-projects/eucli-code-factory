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
			Summary: "用通俗大白话讲清 CF 是什么、管什么、不管什么（What），以及为什么这样划界（Why）",
			When:    "首次接触开发空间，或想弄清 CF 的职责边界时",
		},
		file: "docs/mindset.md",
	},
	{
		meta: Meta{
			Name:    "usage",
			Title:   "AI 使用指南",
			Summary: "开分支、刷新端口、PR 看板、退役、管理区任务与体系反馈的日常用法，以及分支内开发完全自由的边界（How）",
			When:    "日常在开发空间内进行开发时必读",
		},
		file: "docs/usage.md",
	},
	{
		meta: Meta{
			Name:    "adapter",
			Title:   "仓库接入与适配器维护指南",
			Summary: "编写 .dev-tools/adapter.toml（契约 4）：render 生成文件、replace 改写一处、变量与端口名、预检与刷新（How）",
			When:    "接入新仓库，或修改开分支时的自动改写规则时必读",
		},
		file: "docs/adapter.md",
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
