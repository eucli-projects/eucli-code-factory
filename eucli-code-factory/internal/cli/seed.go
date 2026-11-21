package cli

import (
	"context"
	"flag"
	"fmt"
)

// seed 处理种子命令：查看种子列表、用 main 更新种子、从空数据根重铸种子。
func (r *runner) seed(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("seed 需要子命令\n%s", usage)
	}
	var spaceID string
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	switch sub, rest := args[0], args[1:]; sub {
	case "list":
		if _, err := flags("seed list", rest, 0, 0, spaceFlag); err != nil {
			return err
		}
		return r.listSeeds(spaceID)
	case "update":
		if _, err := flags("seed update", rest, 0, 0, spaceFlag); err != nil {
			return err
		}
		return r.updateSeeds(spaceID)
	case "rebuild":
		if _, err := flags("seed rebuild", rest, 0, 0, spaceFlag); err != nil {
			return err
		}
		return r.rebuildSeeds(spaceID)
	default:
		return fmt.Errorf("未知的 seed 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) listSeeds(spaceID string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.ListSeedsWithResponse(context.Background(), id)
	if err != nil {
		return unreachable(cfg.Server, err)
	}
	list, err := expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(list)
	return nil
}

func (r *runner) updateSeeds(spaceID string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.UpdateSeedsWithResponse(context.Background(), id)
	if err != nil {
		return unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}

func (r *runner) rebuildSeeds(spaceID string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.RebuildSeedsWithResponse(context.Background(), id)
	if err != nil {
		return unreachable(cfg.Server, err)
	}
	return r.printJob(resp.StatusCode(), resp.Body, resp.JSON202, resp.JSONDefault)
}
