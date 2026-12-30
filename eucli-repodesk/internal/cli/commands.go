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
	"path/filepath"
	"runtime/debug"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// Version 是命令行客户端的版本，由打包工具在构建时注入 internal/cli.Version。
var Version = ""

func effectiveVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "0.0.0-dev（未注入版本，非发布构建）"
}

const usage = `用法：eucli-rd [--config 客户端配置文件] <命令>

客户端配置（只在本地）：
  client set server <地址>          如 http://127.0.0.1:9371
  client set key <Key>
  client show
连接：
  ping                              检查服务器连接、Key 与接口版本
仓库与目录登记（不修改磁盘目录，自动扫描子目录内 0 个、1 个或多个 Git 仓库）：
  space list                        列出已登记的本地目录与 Git 仓库
  space register <路径>             登记任意本地目录或 Git 仓库
  space unregister [--space ID]     取消登记（不删除磁盘文件）
  space icon set [--space ID] (--svg '<svg...>' | --file <SVG文件> | --stdin)
                                    设置已登记目录的自定义 SVG 图标
  space icon get [--space ID]       查看当前自定义 SVG 图标
  space icon clear [--space ID]     清除自定义图标，恢复默认占位
  status [--space ID]               查看已登记目录的状态与发现的全部仓库/分支
只读 Git 查询（不指定 --space/--repo 时由当前目录自动推断）：
  git targets [--space ID] [--repo 子仓库]
                                    列出可查看的目标（主工作树、关联工作树与本地分支）
  git log [--target <分支>] [--skip N] [--limit N] [--space ID] [--repo 子仓库]
                                    查看提交历史（拓扑序）
  git commit <提交号> [--space ID] [--repo 子仓库]
                                    查看单次提交详情与改动文件
  git status [--target <分支>] [--space ID] [--repo 子仓库]
                                    查看目标工作树的未提交改动（已暂存与未暂存）
  git file --side commit|staged|unstaged --path <相对路径> [--old-path <来源路径>] [--target <分支>] [--commit <提交号>] [--space ID] [--repo 子仓库]
                                    查看单个文件改动前后的内容
关于本程序：
  version                           输出本程序版本

所有命令均输出 JSON。退出码：0 成功；1 命令失败。`

const (
	exitOK     = 0
	exitFailed = 1
)

// Run 执行一条命令并返回退出码。
func Run(args []string, stdout io.Writer) int {
	return runWithStdin(args, os.Stdin, stdout)
}

func runWithStdin(args []string, stdin io.Reader, stdout io.Writer) int {
	r := &runner{in: stdin, out: stdout}
	code, err := r.run(args)
	if err != nil {
		r.print(map[string]string{"status": "failed", "reason": err.Error()})
		return exitFailed
	}
	return code
}

type runner struct {
	in         io.Reader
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
	global := flag.NewFlagSet("eucli-rd", flag.ContinueOnError)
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
	case "space":
		return exitOK, r.space(rest)
	case "status":
		return exitOK, r.status(rest)
	case "git":
		return exitOK, r.git(rest)
	case "version":
		r.print(map[string]string{"version": effectiveVersion()})
		return exitOK, nil
	case "help":
		_, err := fmt.Fprintln(r.out, usage)
		return exitOK, err
	default:
		return 0, fmt.Errorf("未知命令 %q\n%s", cmd, usage)
	}
}

// flags 解析子命令参数，并检查位置参数的个数范围。选项可以写在位置参数前后；首个 "--" 之后全部是位置参数。
func flags(name string, args []string, minArgs, maxArgs int, define func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if define != nil {
		define(fs)
	}
	var tail []string
	for i, arg := range args {
		if arg == "--" {
			args, tail = args[:i], args[i+1:]
			break
		}
	}
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%s：%w\n%s", name, err, usage)
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if len(rest) < len(args) {
			args = rest
			continue
		}
		pos, args = append(pos, rest[0]), rest[1:]
	}
	pos = append(pos, tail...)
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
		if err := rddclient.ValidateServer(args[2]); err != nil {
			return err
		}
		cfg.Server = args[2]
	case len(args) == 3 && args[0] == "set" && args[1] == "key":
		cfg.Key = args[2]
	case len(args) == 1 && args[0] == "show":
		r.print(map[string]string{"config": r.configPath, "server": cfg.Server, "key": rddclient.MaskKey(cfg.Key)})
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

func (r *runner) api() (*api.ClientWithResponses, ClientConfig, error) {
	cfg, err := loadConfig(r.configPath)
	if err != nil {
		return nil, cfg, err
	}
	if err := cfg.ready(r.configPath); err != nil {
		return nil, cfg, err
	}
	c, err := rddclient.New(cfg.Server, cfg.Key, rddclient.DefaultTimeout)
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
		return rddclient.Unreachable(cfg.Server, err)
	}
	ping, err := rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(map[string]any{"status": "ok", "server": cfg.Server, "info": ping})
	return nil
}

func printResult[T any](r *runner, status int, body []byte, ok *T, failure *api.Error) error {
	v, err := rddclient.Expect(status, body, ok, failure)
	if err != nil {
		return err
	}
	r.print(v)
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
			return rddclient.Unreachable(cfg.Server, err)
		}
		return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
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
			return rddclient.Unreachable(cfg.Server, err)
		}
		return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	case "unregister":
		var spaceID string
		if _, err := flags("space unregister", rest, 0, 0, func(fs *flag.FlagSet) {
			fs.StringVar(&spaceID, "space", "", "已登记仓库或开发空间 ID")
		}); err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.UnregisterSpaceWithResponse(ctx, id)
		if err != nil {
			return rddclient.Unreachable(cfg.Server, err)
		}
		if resp.StatusCode() != http.StatusNoContent {
			_, err := rddclient.Expect[struct{}](resp.StatusCode(), resp.Body, nil, resp.JSONDefault)
			return err
		}
		r.print(map[string]string{"status": "ok", "unregistered": id})
		return nil
	case "icon":
		return r.spaceIcon(ctx, c, cfg, rest)
	default:
		return fmt.Errorf("未知的 space 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) spaceIcon(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("space icon 需要子命令（set / get / clear）\n%s", usage)
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "set":
		var spaceID, inlineSVG, filePath string
		var useStdin bool
		if _, err := flags("space icon set", rest, 0, 0, func(fs *flag.FlagSet) {
			fs.StringVar(&spaceID, "space", "", "已登记仓库或开发空间 ID")
			fs.StringVar(&inlineSVG, "svg", "", "内联 SVG 代码字符串")
			fs.StringVar(&filePath, "file", "", "从本地 SVG 文件读取")
			fs.BoolVar(&useStdin, "stdin", false, "从标准输入读取 SVG 代码")
		}); err != nil {
			return err
		}
		svg, err := readIconSource(inlineSVG, filePath, useStdin, r.in)
		if err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.SetSpaceIconWithResponse(ctx, id, api.SetSpaceIconRequest{IconSvg: svg})
		if err != nil {
			return rddclient.Unreachable(cfg.Server, err)
		}
		return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	case "get":
		var spaceID string
		if _, err := flags("space icon get", rest, 0, 0, func(fs *flag.FlagSet) {
			fs.StringVar(&spaceID, "space", "", "已登记仓库或开发空间 ID")
		}); err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.ListSpacesWithResponse(ctx)
		if err != nil {
			return rddclient.Unreachable(cfg.Server, err)
		}
		list, err := rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
		if err != nil {
			return err
		}
		for _, item := range *list {
			if item.Id == id {
				svg := ""
				if item.IconSvg != nil {
					svg = *item.IconSvg
				}
				r.print(map[string]any{"id": item.Id, "root": item.Root, "hasIcon": svg != "", "iconSvg": svg})
				return nil
			}
		}
		return fmt.Errorf("仓库或开发空间 %s 未登记", id)
	case "clear":
		var spaceID string
		if _, err := flags("space icon clear", rest, 0, 0, func(fs *flag.FlagSet) {
			fs.StringVar(&spaceID, "space", "", "已登记仓库或开发空间 ID")
		}); err != nil {
			return err
		}
		id, err := r.locateSpace(c, cfg, spaceID)
		if err != nil {
			return err
		}
		resp, err := c.ClearSpaceIconWithResponse(ctx, id)
		if err != nil {
			return rddclient.Unreachable(cfg.Server, err)
		}
		return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	default:
		return fmt.Errorf("未知的 space icon 子命令 %q（应为 set / get / clear）\n%s", sub, usage)
	}
}

func readIconSource(inlineSVG, filePath string, useStdin bool, stdin io.Reader) (string, error) {
	sources := 0
	if inlineSVG != "" {
		sources++
	}
	if filePath != "" {
		sources++
	}
	if useStdin {
		sources++
	}
	if sources != 1 {
		return "", errors.New("space icon set 必须且只能指定 --svg、--file、--stdin 三者之一")
	}
	if inlineSVG != "" {
		return inlineSVG, nil
	}
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return "", fmt.Errorf("读取 SVG 文件 %s 失败：%w", filePath, err)
		}
		return string(data), nil
	}
	if stdin == nil {
		return "", errors.New("标准输入不可用")
	}
	data, err := io.ReadAll(io.LimitReader(stdin, 128*1024))
	if err != nil {
		return "", fmt.Errorf("读取标准输入失败：%w", err)
	}
	return string(data), nil
}

func (r *runner) locateSpace(c *api.ClientWithResponses, cfg ClientConfig, spaceID string) (string, error) {
	id, _, _, err := r.locate(c, cfg, spaceID, "", "", false)
	return id, err
}

func (r *runner) locateSpaceRepo(c *api.ClientWithResponses, cfg ClientConfig, spaceID, repoArg string) (string, string, error) {
	id, repo, _, err := r.locate(c, cfg, spaceID, repoArg, "", false)
	return id, repo, err
}

func (r *runner) locateTarget(c *api.ClientWithResponses, cfg ClientConfig, spaceID, repoArg, targetArg string) (string, string, string, error) {
	return r.locate(c, cfg, spaceID, repoArg, targetArg, true)
}

func (r *runner) locate(c *api.ClientWithResponses, cfg ClientConfig, spaceID, repoArg, targetArg string, needTarget bool) (string, string, string, error) {
	if spaceID != "" && (targetArg != "" || !needTarget) {
		return spaceID, repoArg, targetArg, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", "", "", err
	}
	resp, err := c.ResolveWithResponse(context.Background(), api.PathRequest{Path: dir})
	if err != nil {
		return "", "", "", rddclient.Unreachable(cfg.Server, err)
	}
	loc, err := rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return "", "", "", err
	}
	if spaceID == "" {
		spaceID = loc.Space.Id
	} else if spaceID != loc.Space.Id {
		return "", "", "", fmt.Errorf("当前目录属于已登记目录 %s，与 --space %s 不一致", loc.Space.Id, spaceID)
	}
	if repoArg == "" && loc.Repo != nil {
		repoArg = *loc.Repo
	}
	if targetArg == "" && needTarget {
		if loc.Branch == nil || *loc.Branch == "" {
			return "", "", "", fmt.Errorf("当前目录 %s 不在任何工作树中，请用 --target 指定目标", dir)
		}
		targetArg = *loc.Branch
	}
	return spaceID, repoArg, targetArg, nil
}

func (r *runner) status(args []string) error {
	var spaceID string
	if _, err := flags("status", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记仓库或开发空间 ID")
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
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}
