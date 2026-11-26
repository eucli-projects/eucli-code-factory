package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

const usage = `用法：eucli-cf [--config 客户端配置文件] <命令>

客户端配置（只在本地）：
  client set server <地址>          如 http://127.0.0.1:9371
  client set key <Key>
  client show
连接：
  ping
开发空间：
  init <仓库地址或本地路径>          在当前目录下创建开发空间（作业）
  space list
  space register <路径>
  space unregister [--space ID]
  status [--space ID]
管理区任务（仅建编号目录与安全归档，内容编写与提交完全自由）：
  task new <任务名> [--space ID]    在 management\tasks 下顺延三位编号创建任务目录
  task list [--status active|archived|all] [--space ID]
                                    列出管理区任务目录（默认仅看 active）
  task archive <任务> [--space ID]  归档已完结任务到 management\archive（有活跃分支时拦截）
分支与开发期送水送电（不指定时为当前目录所在的分支）：
  branch new <任务>/<主题>          开分支（作业）
  branch retire [<分支>]            退役分支（作业）
  exec [--branch 分支] -- <命令> [参数...]   以分支的环境变量在本地执行命令
  data seed [<分支>]                用当前分支的基线脚本生成干净基线数据（作业，允许未提交改动）
  instance start [--seed] [<分支>]  构建并启动分支后台调试实例（作业，允许未提交改动）
  instance stop [<分支>]            停止分支后台调试实例（作业）
交卷门禁与合并队列：
  verify [<分支>]                   提交干净后的单分支正式验货（作业）
  queue add [<分支>]                排队（不指定时为当前目录所在的分支），服务器随后自动执行一轮
  queue status [--space ID]         合并队列的状态：排队项、最近的轮次、各分支最近一次退回结果
  queue run [--space ID]            立即执行一轮（作业）；已有进行中的一轮时返回它
PR 看板（提交、查看与状态流转；不指定时为当前目录所在的分支）：
  pr create --title <标题> (--desc <正文> | --desc-file <路径>) [<分支>] [--space ID]
                                    为已自测通过的分支提交 PR（不触发合并）
  pr list [--status open|merged|closed|all] [--branch <分支>] [--space ID]
                                    列出 PR（默认仅看 open）
  pr show [<编号|分支>] [--space ID] 查看 PR 详情
  pr update [<编号|分支>] [--title <标题>] [--desc <正文> | --desc-file <路径>] [--sync] [--space ID]
                                    更新标题或描述，或用 --sync 刷新已自测的提交号
  pr merge <编号|分支> [--note <说明>] [--space ID]   人工合并完成后标记 PR 为 merged
  pr close <编号|分支> [--note <说明>] [--space ID]   放弃并标记 PR 为 closed
  pr reopen <编号|分支> [--space ID] 把 closed 的 PR 重新打开为 open
作业：
  wait <作业号> [--timeout 秒]       等待作业结束，单次最多 300 秒
指南与体系反馈：
  guide [list | <名称>] [--json]    从服务器获取指南原文（默认输出原始 Markdown；可用 mindset / usage / onboard）
  feedback add --kind pain|bug|idea|doc --title <标题> --detail <详情> [--space ID] [--branch 分支]
                                    记录对本开发体系本身的问题或改进建议
  feedback list [--status open|resolved|dismissed|all] [--kind pain|bug|idea|doc]
                                    查看体系反馈列表（默认仅看 open）
  feedback resolve <编号> [--note 说明]   标记反馈为已处理
  feedback dismiss <编号> [--note 说明]   标记反馈为暂不采纳

除 guide 默认输出原始 Markdown 外，其余命令均输出 JSON。退出码：0 成功；1 命令失败；2 作业失败。
作业命令立即返回作业号，用 wait 取得结果。`

// 退出码。
const (
	exitOK        = 0
	exitFailed    = 1
	exitJobFailed = 2
)

// Run 执行一条命令并返回退出码。
func Run(args []string, stdout io.Writer) int {
	r := &runner{out: stdout}
	code, err := r.run(args)
	if err != nil {
		r.print(map[string]string{"status": "failed", "reason": err.Error()})
		return exitFailed
	}
	return code
}

type runner struct {
	out        io.Writer
	configPath string
}

func (r *runner) print(v any) {
	enc := json.NewEncoder(r.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (r *runner) run(args []string) (int, error) {
	global := flag.NewFlagSet("eucli-cf", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	global.StringVar(&r.configPath, "config", defaultConfigPath(), "客户端配置文件")
	if err := global.Parse(args); err != nil {
		return 0, fmt.Errorf("%w\n%s", err, usage)
	}
	rest := global.Args()
	if len(rest) == 0 {
		return 0, errors.New(usage)
	}
	cmd, rest := rest[0], rest[1:]
	switch cmd {
	case "client":
		return exitOK, r.client(rest)
	case "ping":
		return exitOK, r.ping(rest)
	case "init":
		return exitOK, r.initSpace(rest)
	case "space":
		return exitOK, r.space(rest)
	case "status":
		return exitOK, r.status(rest)
	case "task":
		return exitOK, r.task(rest)
	case "branch":
		return exitOK, r.branch(rest)
	case "verify":
		return exitOK, r.verify(rest)
	case "queue":
		return exitOK, r.queue(rest)
	case "pr":
		return exitOK, r.pr(rest)
	case "data":
		return exitOK, r.data(rest)
	case "instance":
		return exitOK, r.instance(rest)
	case "exec":
		return r.exec(rest)
	case "wait":
		return r.wait(rest)
	case "guide":
		return exitOK, r.guide(rest)
	case "feedback":
		return exitOK, r.feedback(rest)
	case "help":
		_, err := fmt.Fprintln(r.out, usage)
		return exitOK, err
	default:
		return 0, fmt.Errorf("未知命令 %q\n%s", cmd, usage)
	}
}

// flags 解析子命令参数，并检查位置参数的个数范围。选项可以写在位置参数前后；"--" 之后全部是位置参数。
func flags(name string, args []string, minArgs, maxArgs int, define func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if define != nil {
		define(fs)
	}
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%s：%w\n%s", name, err, usage)
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if i := len(args) - len(rest) - 1; i >= 0 && args[i] == "--" {
			pos = append(pos, rest...)
			break
		}
		pos, args = append(pos, rest[0]), rest[1:]
	}
	if len(pos) < minArgs || (maxArgs >= 0 && len(pos) > maxArgs) {
		return nil, fmt.Errorf("%s 的参数个数不对\n%s", name, usage)
	}
	return pos, nil
}

func (r *runner) client(args []string) error {
	cfg, err := loadConfig(r.configPath)
	if err != nil {
		return err
	}
	switch {
	case len(args) == 3 && args[0] == "set" && args[1] == "server":
		if err := cfdclient.ValidateServer(args[2]); err != nil {
			return err
		}
		cfg.Server = args[2]
	case len(args) == 3 && args[0] == "set" && args[1] == "key":
		cfg.Key = args[2]
	case len(args) == 1 && args[0] == "show":
		r.print(map[string]string{"config": r.configPath, "server": cfg.Server, "key": cfdclient.MaskKey(cfg.Key)})
		return nil
	default:
		return fmt.Errorf("client 的用法不对\n%s", usage)
	}
	if err := saveConfig(r.configPath, cfg); err != nil {
		return err
	}
	r.print(map[string]string{"status": "ok", "config": r.configPath})
	return nil
}

// api 读取配置并连接服务器。
func (r *runner) api() (*api.ClientWithResponses, ClientConfig, error) {
	cfg, err := loadConfig(r.configPath)
	if err != nil {
		return nil, cfg, err
	}
	if err := cfg.ready(r.configPath); err != nil {
		return nil, cfg, err
	}
	c, err := cfdclient.New(cfg.Server, cfg.Key, cfdclient.DefaultTimeout)
	return c, cfg, err
}

func (r *runner) ping(args []string) error {
	if _, err := flags("ping", args, 0, 0, nil); err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	resp, err := c.PingWithResponse(context.Background())
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	ping, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(map[string]any{"status": "ok", "server": cfg.Server, "info": ping})
	return nil
}

func (r *runner) initSpace(args []string) error {
	pos, err := flags("init", args, 1, 1, nil)
	if err != nil {
		return err
	}
	parent, err := os.Getwd()
	if err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	resp, err := c.InitSpaceWithResponse(context.Background(), api.InitRequest{Source: pos[0], Parent: parent})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}

func (r *runner) printJob(status int, body []byte, ok *api.Job, failure *api.Error) error {
	j, err := cfdclient.Expect(status, body, ok, failure)
	if err != nil {
		return err
	}
	r.print(j)
	return nil
}

func (r *runner) space(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("space 需要子命令\n%s", usage)
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch sub, rest := args[0], args[1:]; sub {
	case "list":
		if _, err := flags("space list", rest, 0, 0, nil); err != nil {
			return err
		}
		resp, err := c.ListSpacesWithResponse(ctx)
		if err != nil {
			return cfdclient.Unreachable(cfg.Server, err)
		}
		list, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
		if err != nil {
			return err
		}
		r.print(list)
	case "register":
		pos, err := flags("space register", rest, 1, 1, nil)
		if err != nil {
			return err
		}
		path, err := filepath.Abs(pos[0])
		if err != nil {
			return fmt.Errorf("无法取得 %s 的绝对路径：%w", pos[0], err)
		}
		resp, err := c.RegisterSpaceWithResponse(ctx, api.PathRequest{Path: path})
		if err != nil {
			return cfdclient.Unreachable(cfg.Server, err)
		}
		reg, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
		if err != nil {
			return err
		}
		r.print(reg)
	case "unregister":
		var spaceID string
		if _, err := flags("space unregister", rest, 0, 0, func(fs *flag.FlagSet) {
			fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		}); err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.UnregisterSpaceWithResponse(ctx, id)
		if err != nil {
			return cfdclient.Unreachable(cfg.Server, err)
		}
		if resp.StatusCode() != http.StatusNoContent {
			_, err := cfdclient.Expect[struct{}](resp.StatusCode(), resp.Body, nil, resp.JSONDefault)
			return err
		}
		r.print(map[string]string{"status": "ok", "unregistered": id})
	default:
		return fmt.Errorf("未知的 space 子命令 %q\n%s", sub, usage)
	}
	return nil
}

// locateSpace 确定开发空间：--space 优先，否则由当前目录推断。
func (r *runner) locateSpace(c *api.ClientWithResponses, cfg ClientConfig, spaceID string) (string, error) {
	id, _, err := r.locate(c, cfg, spaceID, "", false)
	return id, err
}

// locateBranch 确定开发空间与分支：参数优先，缺少的部分由当前目录推断。
func (r *runner) locateBranch(c *api.ClientWithResponses, cfg ClientConfig, spaceID, branchArg string) (string, string, error) {
	return r.locate(c, cfg, spaceID, branchArg, true)
}

// locate 按需要由当前目录推断开发空间与分支；needBranch 为真且未指定分支时，当前目录必须在分支工作树中。
func (r *runner) locate(c *api.ClientWithResponses, cfg ClientConfig, spaceID, branchArg string, needBranch bool) (string, string, error) {
	if spaceID != "" && (branchArg != "" || !needBranch) {
		return spaceID, branchArg, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	resp, err := c.ResolveWithResponse(context.Background(), api.PathRequest{Path: dir})
	if err != nil {
		return "", "", cfdclient.Unreachable(cfg.Server, err)
	}
	loc, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return "", "", err
	}
	if spaceID == "" {
		spaceID = loc.Space.Id
	} else if spaceID != loc.Space.Id {
		return "", "", fmt.Errorf("当前目录属于开发空间 %s，与 --space %s 不一致", loc.Space.Id, spaceID)
	}
	if branchArg == "" && needBranch {
		if loc.Branch == nil {
			return "", "", fmt.Errorf("当前目录 %s 不在分支工作树中，请指定分支", dir)
		}
		branchArg = *loc.Branch
	}
	return spaceID, branchArg, nil
}

func (r *runner) status(args []string) error {
	var spaceID string
	if _, err := flags("status", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
	}); err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.SpaceStatusWithResponse(context.Background(), id)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	st, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(st)
	return nil
}

func (r *runner) branch(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("branch 需要子命令\n%s", usage)
	}
	var spaceID string
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch sub, rest := args[0], args[1:]; sub {
	case "new":
		pos, err := flags("branch new", rest, 1, 1, spaceFlag)
		if err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.OpenBranchWithResponse(ctx, id, api.BranchRequest{Branch: pos[0]})
		if err != nil {
			return cfdclient.Unreachable(cfg.Server, err)
		}
		return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	case "retire":
		pos, err := flags("branch retire", rest, 0, 1, spaceFlag)
		if err != nil {
			return err
		}
		id, name, err := r.locateBranch(c, cfg, spaceID, first(pos))
		if err != nil {
			return err
		}
		resp, err := c.RetireBranchWithResponse(ctx, id, api.BranchRequest{Branch: name})
		if err != nil {
			return cfdclient.Unreachable(cfg.Server, err)
		}
		return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
	default:
		return fmt.Errorf("未知的 branch 子命令 %q\n%s", sub, usage)
	}
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func (r *runner) verify(args []string) error {
	var spaceID string
	pos, err := flags("verify", args, 0, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
	})
	if err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, first(pos))
	if err != nil {
		return err
	}
	resp, err := c.VerifyBranchWithResponse(context.Background(), id, api.BranchRequest{Branch: name})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}

func (r *runner) wait(args []string) (int, error) {
	timeout := 300
	pos, err := flags("wait", args, 1, 1, func(fs *flag.FlagSet) {
		fs.IntVar(&timeout, "timeout", 300, "最多等待的秒数，1 到 300")
	})
	if err != nil {
		return 0, err
	}
	if timeout < 1 || timeout > 300 {
		return 0, fmt.Errorf("--timeout 应在 1 到 300 之间")
	}
	c, cfg, err := r.api()
	if err != nil {
		return 0, err
	}
	resp, err := c.GetJobWithResponse(context.Background(), pos[0], &api.GetJobParams{Wait: &timeout})
	if err != nil {
		return 0, cfdclient.Unreachable(cfg.Server, err)
	}
	j, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return 0, err
	}
	r.print(j)
	if j.State == api.JobStateFailed {
		return exitJobFailed, nil
	}
	return exitOK, nil
}

// exec 以分支的环境变量在本地执行命令，退出码与命令一致。
func (r *runner) exec(args []string) (int, error) {
	var spaceID, branchArg string
	pos, err := flags("exec", args, 1, -1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		fs.StringVar(&branchArg, "branch", "", "分支")
	})
	if err != nil {
		return 0, err
	}
	c, cfg, err := r.api()
	if err != nil {
		return 0, err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, branchArg)
	if err != nil {
		return 0, err
	}
	resp, err := c.BranchEnvWithResponse(context.Background(), id, api.BranchRequest{Branch: name})
	if err != nil {
		return 0, cfdclient.Unreachable(cfg.Server, err)
	}
	env, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(pos[0], pos[1:]...)
	cmd.Env = append(os.Environ(), env.Env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 0, fmt.Errorf("执行 %s 失败：%w", pos[0], err)
	}
	return exitOK, nil
}
