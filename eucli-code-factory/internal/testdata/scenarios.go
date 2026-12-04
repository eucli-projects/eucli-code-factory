package testdata

import "fmt"

// 本文件是各个构造场景：每个场景专注让某一类显示效果有内容可看。

// scenarios 是场景注册表：名字即命令行 -scenario 的取值。
var scenarios = map[string]Scenario{
	"basic":     basicScenario(),
	"gitview":   gitViewScenario(),
	"adapter":   adapterScenario(),
	"conflict":  conflictScenario(),
	"manyfiles": manyFilesScenario(),
}

// ScenarioNames 返回可选场景名，供帮助信息与错误提示使用。
func ScenarioNames() []string {
	names := make([]string, 0, len(scenarios))
	for name := range scenarios {
		names = append(names, name)
	}
	return names
}

// basicScenario 是最小场景：只有初始提交与分支，适合快速冒烟。
func basicScenario() Scenario {
	return Scenario{
		Files: map[string]string{
			"app/main.go": "package main\n\nfunc main() {}\n",
		},
	}
}

// gitViewScenario 让 Git 视图的各类显示都有内容：
// 多次提交、合并提交、改名、删除、二进制、大文件、跨行改动。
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

// conflictScenario 制造一次真实的合并冲突，用来验证冲突状态下的显示。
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
	}
}

// manyFilesScenario 让一次提交改动大量文件，用来验证长文件列表与滚动。
func manyFilesScenario() Scenario {
	files := map[string]string{}
	for i := 1; i <= 40; i++ {
		name := fmt.Sprintf("many/file-%02d.txt", i)
		files[name] = fmt.Sprintf("第 %02d 个文件\n初始内容\n", i)
	}
	changed := map[string]string{}
	for i := 1; i <= 40; i++ {
		name := fmt.Sprintf("many/file-%02d.txt", i)
		changed[name] = fmt.Sprintf("第 %02d 个文件\n初始内容\n追加一行\n", i)
	}
	return Scenario{
		Files: files,
		MainCommits: []Commit{
			{Message: "一次改动 40 个文件", Files: changed},
		},
	}
}
