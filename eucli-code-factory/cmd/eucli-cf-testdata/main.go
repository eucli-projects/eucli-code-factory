// eucli-cf-testdata 在指定目录构造一份测试数据集，供手工验收与演示使用。
//
// 与端到端测试共用 internal/testdata 的同一份构造能力：测试拿它建仓库，
// 这里拿它直接在命令行生成一份可以打开看的数据集。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"eucli-code-factory/internal/testdata"
)

const usage = `用法：
  eucli-cf-testdata -out <目录> [-scenario <场景>] [-branches <数量>]
                    [-repo <仓库名>] [-main-branch <主分支名>] [-author <提交者>]

场景：
  basic      只有初始提交与分支，最小可用
  gitview    提交、合并、改名、删除、二进制、大文件、跨行改动都有（默认）
  adapter    带契约 4 的适配器，可验证端口分配与文件渲染
  conflict   制造一次真实的合并冲突
  manyfiles  一次提交改动 40 个文件

输出：标准输出一个 JSON 对象，含开发空间根目录、源码仓库路径与各分支。`

func main() {
	opts := testdata.Options{}
	var scenario string
	fs := flag.NewFlagSet("eucli-cf-testdata", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&opts.Root, "out", "", "输出目录（必填）")
	fs.StringVar(&scenario, "scenario", "gitview", "构造场景，见用法说明")
	fs.IntVar(&opts.BranchCount, "branches", 2, "额外开出的分支数")
	fs.StringVar(&opts.Repo, "repo", "miniapp", "仓库目录名")
	fs.StringVar(&opts.MainBranch, "main-branch", "main", "主分支名")
	fs.StringVar(&opts.Author, "author", "测试", "提交者名字")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "多余的参数：%s\n\n%s\n", strings.Join(fs.Args(), " "), usage)
		os.Exit(2)
	}
	if opts.Root == "" {
		fmt.Fprintf(os.Stderr, "必须用 -out 指定输出目录\n\n%s\n", usage)
		os.Exit(2)
	}

	result, err := testdata.Build(opts, scenario)
	if err != nil {
		fail(err)
	}
	printJSON(result)
}

func fail(err error) {
	printJSON(map[string]string{"status": "failed", "reason": err.Error()})
	os.Exit(1)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		os.Exit(1)
	}
}
