package cli

import (
	"context"
	"flag"
	"fmt"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// queue 处理合并队列命令：排队、查看状态、立即执行一轮。
func (r *runner) queue(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("queue 需要子命令\n%s", usage)
	}
	var spaceID string
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	switch sub, rest := args[0], args[1:]; sub {
	case "add":
		pos, err := flags("queue add", rest, 0, 1, spaceFlag)
		if err != nil {
			return err
		}
		return r.enqueue(spaceID, first(pos))
	case "status":
		if _, err := flags("queue status", rest, 0, 0, spaceFlag); err != nil {
			return err
		}
		return r.queueStatus(spaceID)
	case "run":
		if _, err := flags("queue run", rest, 0, 0, spaceFlag); err != nil {
			return err
		}
		return r.runRound(spaceID)
	default:
		return fmt.Errorf("未知的 queue 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) enqueue(spaceID, branchArg string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, branchArg)
	if err != nil {
		return err
	}
	resp, err := c.EnqueueBranchWithResponse(context.Background(), id, api.BranchRequest{Branch: name})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	q, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(q)
	return nil
}

func (r *runner) queueStatus(spaceID string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.QueueStatusWithResponse(context.Background(), id)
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

func (r *runner) runRound(spaceID string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.RunRoundWithResponse(context.Background(), id)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}
