package cli

import (
	"context"
	"flag"
	"fmt"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// data 处理开发期基线数据命令：按当前分支脚本生成干净基线数据。
func (r *runner) data(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("data 需要子命令\n%s", usage)
	}
	var spaceID string
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	switch sub, rest := args[0], args[1:]; sub {
	case "seed":
		pos, err := flags("data seed", rest, 0, 1, spaceFlag)
		if err != nil {
			return err
		}
		return r.dataSeed(spaceID, first(pos))
	default:
		return fmt.Errorf("未知的 data 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) dataSeed(spaceID, branchArg string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, branchArg)
	if err != nil {
		return err
	}
	resp, err := c.SeedBranchDataWithResponse(context.Background(), id, api.BranchRequest{Branch: name})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}

// instance 处理开发期调试实例启停命令。
func (r *runner) instance(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("instance 需要子命令\n%s", usage)
	}
	var spaceID string
	var withSeed bool
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	switch sub, rest := args[0], args[1:]; sub {
	case "start":
		pos, err := flags("instance start", rest, 0, 1, func(fs *flag.FlagSet) {
			spaceFlag(fs)
			fs.BoolVar(&withSeed, "seed", false, "启动前清空数据根并在就绪后生成基线数据")
		})
		if err != nil {
			return err
		}
		return r.instanceStart(spaceID, first(pos), withSeed)
	case "stop":
		pos, err := flags("instance stop", rest, 0, 1, spaceFlag)
		if err != nil {
			return err
		}
		return r.instanceStop(spaceID, first(pos))
	default:
		return fmt.Errorf("未知的 instance 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) instanceStart(spaceID, branchArg string, withSeed bool) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, branchArg)
	if err != nil {
		return err
	}
	body := api.InstanceStartRequest{Branch: name}
	if withSeed {
		v := true
		body.Seed = &v
	}
	resp, err := c.StartBranchInstanceWithResponse(context.Background(), id, body)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}

func (r *runner) instanceStop(spaceID, branchArg string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, branchArg)
	if err != nil {
		return err
	}
	resp, err := c.StopBranchInstanceWithResponse(context.Background(), id, api.BranchRequest{Branch: name})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}
