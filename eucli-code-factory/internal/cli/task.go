package cli

import (
	"context"
	"flag"
	"fmt"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// task 处理管理区任务目录的轻量生命周期命令：顺延建号、列出与安全归档。
func (r *runner) task(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("task 需要子命令（new、list、archive）\n%s", usage)
	}
	var spaceID string
	spaceFlag := func(fs *flag.FlagSet) { fs.StringVar(&spaceID, "space", "", "开发空间 ID") }
	switch sub, rest := args[0], args[1:]; sub {
	case "new":
		pos, err := flags("task new", rest, 1, 1, spaceFlag)
		if err != nil {
			return err
		}
		return r.taskNew(spaceID, pos[0])
	case "list":
		var status string
		if _, err := flags("task list", rest, 0, 0, func(fs *flag.FlagSet) {
			spaceFlag(fs)
			fs.StringVar(&status, "status", "active", "按状态筛选：active、archived 或 all")
		}); err != nil {
			return err
		}
		return r.taskList(spaceID, status)
	case "archive":
		pos, err := flags("task archive", rest, 1, 1, spaceFlag)
		if err != nil {
			return err
		}
		return r.taskArchive(spaceID, pos[0])
	default:
		return fmt.Errorf("未知的 task 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) taskNew(spaceID, name string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.CreateTaskWithResponse(context.Background(), id, api.CreateTaskRequest{Name: name})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	created, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON201, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(created)
	return nil
}

func (r *runner) taskList(spaceID, status string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	params := &api.ListTasksParams{}
	if status != "" {
		s := api.ListTasksParamsStatus(status)
		params.Status = &s
	}
	resp, err := c.ListTasksWithResponse(context.Background(), id, params)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	list, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(list)
	return nil
}

func (r *runner) taskArchive(spaceID, taskName string) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return err
	}
	resp, err := c.ArchiveTaskWithResponse(context.Background(), id, api.ArchiveTaskRequest{Task: taskName})
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	archived, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(archived)
	return nil
}
