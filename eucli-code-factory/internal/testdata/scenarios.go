package testdata

import "fmt"

// 本文件是各个构造场景。每个场景只描述「仓库里有什么」，
// 未提交改动不在这里造：那一步在开发空间里由 ApplyDirty 单独做。

// scenarios 是场景注册表：名字即命令行 -scenario 的取值。
var scenarios = map[string]Scenario{
	"basic":     basicScenario(),
	"gitview":   gitViewScenario(),
	"adapter":   adapterScenario(),
	"conflict":  conflictScenario(),
	"manyfiles": manyFilesScenario(),
	"full":      fullScenario(),
}

// ScenarioNames 返回可选场景名，供帮助信息与错误提示使用。
func ScenarioNames() []string {
	names := make([]string, 0, len(scenarios))
	for name := range scenarios {
		names = append(names, name)
	}
	return names
}

// basicScenario 是最小场景：只有初始提交与分支，适合快速试。
func basicScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"app/main.go": "package main\n\nfunc main() {}\n",
		},
	}
}

// gitViewScenario 覆盖提交层面的各种改动：改名、删除、二进制、大文件、跨行改动、多段提交说明。
func gitViewScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"app/main.go":         "package main\n\nfunc main() {\n\tprintln(\"v1\")\n}\n",
			"app/util.go":         "package main\n\nfunc add(a, b int) int {\n\treturn a + b\n}\n",
			"config/app.toml":     "name = \"miniapp\"\nport = 8080\n",
			"docs/guide.md":       "# 指南\n\n第一段。\n\n第二段。\n",
			"legacy/old-name.txt": "这个文件稍后会被改名\n",
			"to-remove.txt":       "这个文件稍后会被删除\n",
		},
		BinaryFiles:   []string{"assets/logo.bin"},
		LargeFileSize: 3 * 1024 * 1024,
		MainCommits: []Commit{
			{
				Message: "改 main.go 的输出并补一行说明\n\n这一行是提交正文，用来验证提交详情里正文的显示。",
				Files: map[string]string{
					"app/main.go": "package main\n\nfunc main() {\n\tprintln(\"v2\")\n\tprintln(\"新增一行\")\n}\n",
				},
			},
			{
				Message: "把 old-name.txt 改名到 new-name.txt",
				Files: map[string]string{
					"legacy/new-name.txt": "这个文件刚刚被改名\n",
				},
				Remove: []string{"legacy/old-name.txt"},
			},
			{
				Message: "删除 to-remove.txt",
				Remove:  []string{"to-remove.txt"},
			},
			{
				Message: "扩充指南：加两节",
				Files: map[string]string{
					"docs/guide.md": "# 指南\n\n第一段。\n\n第二段。\n\n## 第一节\n\n内容。\n\n## 第二节\n\n内容。\n",
				},
			},
		},
	}
}

// adapterScenario 带一份契约 4 的适配器：开分支时能验证端口分配与文件渲染。
func adapterScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"app/main.go":  "package main\n\nfunc main() {}\n",
			"app.conf":     "name = miniapp\nlisten = 8080\n",
			".env.example": "APP_ID=miniapp-{{instance}}\nBRANCH={{branch}}\nWEB_PORT={{port.web}}\n",
		},
		AdapterTOML: `contract = 4

[[render]]
template = ".env.example"
target = ".env.local"

[[replace]]
file = "app.conf"
match = 'listen = \d+'
value = "listen = {{port.web}}"
`,
	}
}

// conflictScenario 在主分支与一条分支上改同一行同一个位置，合并时会真的冲突。
func conflictScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"shared.txt": "第一行\n共同的内容\n",
		},
		MainCommits: []Commit{
			{
				Message: "主线改动 shared.txt",
				Files: map[string]string{
					"shared.txt": "第一行\n主线写的内容\n",
				},
			},
		},
		BranchCommits: [][]Commit{
			{{
				Message: "分支改动 shared.txt 的同一行",
				Files: map[string]string{
					"shared.txt": "第一行\n分支写的内容\n",
				},
			}},
		},
	}
}

// manyFilesScenario 让一次提交改动大量文件，用来验证长文件列表与滚动。
func manyFilesScenario() Scenario {
	files := map[string]string{}
	for i := 1; i <= 40; i++ {
		files[fmt.Sprintf("many/file-%02d.txt", i)] = fmt.Sprintf("第 %02d 个文件\n初始内容\n", i)
	}
	changed := map[string]string{}
	for i := 1; i <= 40; i++ {
		changed[fmt.Sprintf("many/file-%02d.txt", i)] = fmt.Sprintf("第 %02d 个文件\n初始内容\n追加一行\n", i)
	}
	return Scenario{
		Files: files,
		MainCommits: []Commit{
			{Message: "一次改动 40 个文件", Files: changed},
		},
	}
}

// fullScenario 把能想到的情况都放进去：提交层面的各种改动，加上多条分支各自的提交。
// 未提交改动由 ApplyDirty 在开发空间里另造，两者合起来才是完整的可看状态。
func fullScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"app/main.go":              "package main\n\nfunc main() {\n\tprintln(\"第一版\")\n}\n",
			"app/handler.go":           "package main\n\nfunc handle() string {\n\treturn \"ok\"\n}\n",
			"app/legacy.go":            "package main\n\n// 这个文件稍后会被删除\n",
			"config/app.toml":          "name = \"miniapp\"\nport = 8080\n",
			"docs/intro.md":            "# 简介\n\n第一版的内容。\n",
			"docs/changelog.md":        "# 变更记录\n\n- 初始版本\n",
			"assets/logo.svg":          "<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>\n",
			"scripts/build.sh":         "#!/bin/sh\necho build\n",
			"old/path/legacy-name.txt": "稍后改名\n",
			"obsolete.txt":             "稍后删除\n",
			"no-newline.txt":           "这个文件末尾没有换行",
		},
		BinaryFiles:   []string{"assets/icon.bin", "assets/favicon.ico"},
		LargeFileSize: 3 * 1024 * 1024,
		MainCommits: []Commit{
			{
				Message: "实现第一个功能\n\n详细的实现说明：\n1. 加了 handler\n2. 调整了 main\n",
				Files: map[string]string{
					"app/main.go":    "package main\n\nfunc main() {\n\tprintln(\"第二版\")\n\tprintln(handle())\n}\n",
					"app/handler.go": "package main\n\nfunc handle() string {\n\treturn \"功能已实现\"\n}\n",
				},
			},
			{
				Message: "删除不再使用的文件",
				Remove:  []string{"app/legacy.go"},
			},
			{
				Message: "重命名归档文件",
				Files: map[string]string{
					"archive/renamed.txt": "改名之后的内容\n",
				},
				Remove: []string{"old/path/legacy-name.txt"},
			},
			{
				Message: "删除过时说明",
				Remove:  []string{"obsolete.txt"},
			},
			{
				Message: "修正文件末尾缺少换行",
				Files: map[string]string{
					"no-newline.txt": "这个文件末尾没有换行\n",
				},
			},
			{
				Message: "文档：简介与变更记录",
				Files: map[string]string{
					"docs/intro.md":     "# 简介\n\n第二版的内容，扩充了很多。\n\n## 小节\n\n更多说明。\n",
					"docs/changelog.md": "# 变更记录\n\n- 初始版本\n- 实现第一个功能\n- 整理文件\n",
				},
			},
		},
		BranchCommits: [][]Commit{
			{
				{
					Message: "分支一：加一个工具函数",
					Files: map[string]string{
						"app/util.go": "package main\n\nfunc twice(v int) int {\n\treturn v * 2\n}\n",
					},
				},
				{
					Message: "分支一：顺手补测试说明",
					Files: map[string]string{
						"app/util_test.go": "package main\n\n// 这里放测试\n",
					},
				},
			},
			{
				{
					Message: "分支二：改配置文件",
					Files: map[string]string{
						"config/app.toml": "name = \"miniapp\"\nport = 9090\ndebug = true\n",
					},
				},
			},
			{
				{
					Message: "分支三：只改文档",
					Files: map[string]string{
						"docs/intro.md": "# 简介\n\n分支三改过的版本。\n",
					},
				},
			},
		},
	}
}
