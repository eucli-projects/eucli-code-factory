package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// feedback 管理对开发体系本身的反馈记录。
func (r *runner) feedback(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("feedback 需要子命令（add、list、resolve、dismiss）\n%s", usage)
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "add":
		return r.feedbackAdd(rest)
	case "list":
		return r.feedbackList(rest)
	case "resolve":
		return r.feedbackUpdate(rest, api.UpdateFeedbackRequestStatusResolved, "feedback resolve")
	case "dismiss":
		return r.feedbackUpdate(rest, api.UpdateFeedbackRequestStatusDismissed, "feedback dismiss")
	default:
		return fmt.Errorf("未知的 feedback 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) feedbackAdd(args []string) error {
	var kind, title, detail, spaceID, branchName string
	if _, err := flags("feedback add", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&kind, "kind", "", "反馈分类：pain、bug、idea 或 doc")
		fs.StringVar(&title, "title", "", "简短标题")
		fs.StringVar(&detail, "detail", "", "详细说明：当时想做什么、卡在哪里、希望如何改进")
		fs.StringVar(&spaceID, "space", "", "可选，开发空间 ID")
		fs.StringVar(&branchName, "branch", "", "可选，分支名")
	}); err != nil {
		return err
	}
	if kind == "" {
		return fmt.Errorf("feedback add 缺少 --kind（应为 pain、bug、idea 或 doc）")
	}
	if title == "" {
		return fmt.Errorf("feedback add 缺少 --title")
	}
	if detail == "" {
		return fmt.Errorf("feedback add 缺少 --detail")
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	body := api.AddFeedbackRequest{
		Kind:   api.AddFeedbackRequestKind(kind),
		Title:  title,
		Detail: detail,
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		body.Cwd = &cwd
	}
	if spaceID != "" {
		body.Space = &spaceID
	}
	if branchName != "" {
		body.Branch = &branchName
	}
	resp, err := c.AddFeedbackWithResponse(context.Background(), body)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	entry, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON201, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(entry)
	return nil
}

func (r *runner) feedbackList(args []string) error {
	var status, kind string
	if _, err := flags("feedback list", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&status, "status", "open", "按状态筛选：open、resolved、dismissed 或 all")
		fs.StringVar(&kind, "kind", "", "按分类筛选：pain、bug、idea 或 doc")
	}); err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	params := &api.ListFeedbackParams{}
	if status != "" {
		s := api.ListFeedbackParamsStatus(status)
		params.Status = &s
	}
	if kind != "" {
		k := api.ListFeedbackParamsKind(kind)
		params.Kind = &k
	}
	resp, err := c.ListFeedbackWithResponse(context.Background(), params)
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

func (r *runner) feedbackUpdate(args []string, status api.UpdateFeedbackRequestStatus, name string) error {
	var note string
	pos, err := flags(name, args, 1, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&note, "note", "", "处理备注")
	})
	if err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	body := api.UpdateFeedbackRequest{Status: status}
	if note != "" {
		body.Note = &note
	}
	resp, err := c.UpdateFeedbackWithResponse(context.Background(), pos[0], body)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	entry, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(entry)
	return nil
}
