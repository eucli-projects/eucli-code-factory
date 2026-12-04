// eucli-cf-testdata 构造一份用来查看与验证的 Git 数据。
//
// 两个动作分开做：
//   - 造源仓库：主分支有完整历史，另开若干分支各带自己的提交；
//   - 造未提交改动：在指定工作树里造出各类未提交改动。克隆不搬运未提交内容，
//     所以这一步必须落在开发空间的分支工作树上，不能落在源仓库里。
//
// 两者共用 internal/testdata 的同一份能力，与端到端测试用的是同一套代码。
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
  eucli-cf-testdata build   -out <目录> [-scenario <场景>] [-branches <数量>]
                            [-repo <仓库名>] [-main-branch <主分支名>] [-author <提交者>]
  eucli-cf-testdata dirty   -worktree <工作树> [-author <提交者>]
  eucli-cf-testdata verify  -worktree <工作树>

动作：
  build   造一个源仓库，结束时检出在主分支上
  dirty   在指定工作树里造出各类未提交改动（已暂存 / 未暂存 / 未跟踪）
  verify  用 git 核对指定工作树里的未提交改动并列出清单

场景：
  basic      只有初始提交与分支，最小可用
  gitview    改名、删除、二进制、大文件、跨行改动、多段提交说明
  adapter    带契约 4 的适配器，可验证端口分配与文件渲染
  conflict   主分支与分支改同一行，合并时会真的冲突
  manyfiles  一次提交改动 40 个文件
  huge       1500 个文件，含一次改 1200 个与一次改 300 个的提交（复现卡顿类问题）
  full       上面各类都放一些，另加多条分支各自的提交（默认）

输出：标准输出一个 JSON 对象。`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "缺少动作。\n\n%s\n", usage)
		os.Exit(2)
	}
	switch action := os.Args[1]; action {
	case "build":
		runBuild(os.Args[2:])
	case "dirty":
		runDirty(os.Args[2:])
	case "verify":
		runVerify(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Println(usage)
	default:
		fmt.Fprintf(os.Stderr, "未知动作 %q。\n\n%s\n", action, usage)
		os.Exit(2)
	}
}

// runBuild 造源仓库。
func runBuild(args []string) {
	opts := testdata.Options{}
	var scenario string
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&opts.Root, "out", "", "输出目录（必填）")
	fs.StringVar(&scenario, "scenario", "full", "构造场景，见用法说明")
	fs.IntVar(&opts.BranchCount, "branches", 2, "额外开出的分支数")
	fs.StringVar(&opts.Repo, "repo", "miniapp", "仓库目录名")
	fs.StringVar(&opts.MainBranch, "main-branch", "main", "主分支名")
	fs.StringVar(&opts.Author, "author", "测试", "提交者名字")
	parse(fs, args)
	if opts.Root == "" {
		fail(fmt.Errorf("必须用 -out 指定输出目录"))
	}
	result, err := testdata.Build(opts, scenario)
	if err != nil {
		fail(err)
	}
	printJSON(result)
}

// runDirty 在指定工作树里造未提交改动，造完立刻用 git 自行核对。
func runDirty(args []string) {
	opts := testdata.DirtyOptions{}
	fs := flag.NewFlagSet("dirty", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&opts.Worktree, "worktree", "", "要造改动的工作树（必填）")
	fs.StringVar(&opts.Author, "author", "测试", "提交者名字")
	parse(fs, args)
	if opts.Worktree == "" {
		fail(fmt.Errorf("必须用 -worktree 指定工作树"))
	}
	expected, err := testdata.ApplyDirty(opts)
	if err != nil {
		fail(err)
	}
	actual, err := testdata.VerifyDirty(opts.Worktree)
	if err != nil {
		fail(err)
	}
	if !sameFiles(expected.Staged, actual.Staged) || !sameFiles(expected.Unstaged, actual.Unstaged) {
		fail(fmt.Errorf("造出来的改动与预期不符：预期 %+v，实际 %+v", expected, actual))
	}
	printJSON(actual)
}

// runVerify 只核对，不改动。
func runVerify(args []string) {
	var worktree string
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&worktree, "worktree", "", "要核对的工作树（必填）")
	parse(fs, args)
	if worktree == "" {
		fail(fmt.Errorf("必须用 -worktree 指定工作树"))
	}
	actual, err := testdata.VerifyDirty(worktree)
	if err != nil {
		fail(err)
	}
	printJSON(actual)
}

func parse(fs *flag.FlagSet, args []string) {
	fs.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "多余的参数：%s\n\n%s\n", strings.Join(fs.Args(), " "), usage)
		os.Exit(2)
	}
}

// sameFiles 比较两个清单是否完全一致（顺序无关）。
func sameFiles(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	count := map[string]int{}
	for _, v := range a {
		count[v]++
	}
	for _, v := range b {
		count[v]--
		if count[v] < 0 {
			return false
		}
	}
	return true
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
