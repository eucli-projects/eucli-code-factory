package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// pr 处理 PR 看板命令：创建、列出、查看、更新、合并、关闭与重新打开。
func (r *runner) pr(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("pr 需要子命令（create、list、show、update、merge、close、reopen）\n%s", usage)
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "create":
		return r.prCreate(rest)
	case "list":
		return r.prList(rest)
	case "show":
		return r.prShow(rest)
	case "update":
		return r.prUpdate(rest)
	case "merge":
		return r.prStatus(rest, "merge", api.UpdatePRRequestStatusMerged, true)
	case "close":
		return r.prStatus(rest, "close", api.UpdatePRRequestStatusClosed, true)
	case "reopen":
		return r.prStatus(rest, "reopen", api.UpdatePRRequestStatusOpen, false)
	default:
		return fmt.Errorf("未知的 pr 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) prCreate(args []string) error {
	var spaceID string
	var title, desc, descFile optString
	pos, err := flags("pr create", args, 0, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		fs.Var(&title, "title", "简短标题")
		fs.Var(&desc, "desc", "改动说明正文（支持 Markdown）")
		fs.Var(&descFile, "desc-file", "从 UTF-8 文件读取改动说明正文")
	})
	if err != nil {
		return err
	}
	if !title.set {
		return errors.New("pr create 缺少 --title")
	}
	description, specified, err := prDescription(desc, descFile)
	if err != nil {
		return err
	}
	if !specified {
		return errors.New("pr create 缺少 --desc 或 --desc-file")
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	id, name, err := r.locateBranch(c, cfg, spaceID, first(pos))
	if err != nil {
		return err
	}
	resp, err := c.CreatePRWithResponse(context.Background(), id, api.CreatePRRequest{
		Branch:      name,
		Title:       title.value,
		Description: description,
	})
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

func (r *runner) prList(args []string) error {
	var spaceID, status, branch string
	if _, err := flags("pr list", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		fs.StringVar(&status, "status", "open", "按状态筛选：open、merged、closed 或 all")
		fs.StringVar(&branch, "branch", "", "只看指定分支的 PR")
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
	params := &api.ListPRsParams{}
	if status != "" {
		s := api.ListPRsParamsStatus(status)
		params.Status = &s
	}
	if branch != "" {
		params.Branch = &branch
	}
	resp, err := c.ListPRsWithResponse(context.Background(), id, params)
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

func (r *runner) prShow(args []string) error {
	var spaceID string
	pos, err := flags("pr show", args, 0, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
	})
	if err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	space, prID, err := r.prTarget(c, cfg, spaceID, first(pos))
	if err != nil {
		return err
	}
	resp, err := c.GetPRWithResponse(context.Background(), space, prID)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	pr, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(pr)
	return nil
}

func (r *runner) prUpdate(args []string) error {
	var spaceID string
	var title, desc, descFile optString
	var sync bool
	pos, err := flags("pr update", args, 0, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		fs.Var(&title, "title", "新标题")
		fs.Var(&desc, "desc", "新改动说明正文（支持 Markdown）")
		fs.Var(&descFile, "desc-file", "从 UTF-8 文件读取新改动说明正文")
		fs.BoolVar(&sync, "sync", false, "校验当前分支 HEAD 已自测通过并刷新 PR 提交号")
	})
	if err != nil {
		return err
	}
	description, specified, err := prDescription(desc, descFile)
	if err != nil {
		return err
	}
	if !title.set && !specified && !sync {
		return errors.New("pr update 至少需要 --title、--desc/--desc-file 或 --sync 之一")
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	space, prID, err := r.prTarget(c, cfg, spaceID, first(pos))
	if err != nil {
		return err
	}
	body := api.UpdatePRRequest{Title: title.ptr()}
	if specified {
		body.Description = &description
	}
	if sync {
		v := true
		body.Sync = &v
	}
	return r.updatePR(c, cfg, space, prID, body)
}

// prStatus 把 PR 标记为 merged、closed 或 open；必须显式指定 <编号|分支>，防止在错误目录误操作状态。
func (r *runner) prStatus(args []string, name string, status api.UpdatePRRequestStatus, withNote bool) error {
	var spaceID, note string
	pos, err := flags("pr "+name, args, 1, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "开发空间 ID")
		if withNote {
			fs.StringVar(&note, "note", "", "处理备注")
		}
	})
	if err != nil {
		return err
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	space, prID, err := r.prTarget(c, cfg, spaceID, pos[0])
	if err != nil {
		return err
	}
	body := api.UpdatePRRequest{Status: &status}
	if note != "" {
		body.Note = &note
	}
	return r.updatePR(c, cfg, space, prID, body)
}

// updatePR 更新 PR 并打印更新后的结果。
func (r *runner) updatePR(c *api.ClientWithResponses, cfg ClientConfig, spaceID, prID string, body api.UpdatePRRequest) error {
	resp, err := c.UpdatePRWithResponse(context.Background(), spaceID, prID, body)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	updated, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	r.print(updated)
	return nil
}

// prTarget 定位开发空间，并把 <编号|分支> 解析为 PR 编号；选择器为空时取当前目录所在的分支。
func (r *runner) prTarget(c *api.ClientWithResponses, cfg ClientConfig, spaceID, selector string) (string, string, error) {
	if selector == "" {
		id, branch, err := r.locateBranch(c, cfg, spaceID, "")
		if err != nil {
			return "", "", err
		}
		prID, err := r.prIDBySelector(c, cfg, id, branch)
		return id, prID, err
	}
	id, err := r.locateSpace(c, cfg, spaceID)
	if err != nil {
		return "", "", err
	}
	prID, err := r.prIDBySelector(c, cfg, id, selector)
	return id, prID, err
}

// prIDBySelector 把 <编号|分支> 解析为 PR 编号：分支名含 "/" 时先按分支查列表（优先 open，否则取最新一条），
// 避免把分支名直接放进 URL 路径段。
func (r *runner) prIDBySelector(c *api.ClientWithResponses, cfg ClientConfig, spaceID, selector string) (string, error) {
	if !strings.Contains(selector, "/") {
		return selector, nil
	}
	all := api.ListPRsParamsStatusAll
	resp, err := c.ListPRsWithResponse(context.Background(), spaceID, &api.ListPRsParams{Status: &all, Branch: &selector})
	if err != nil {
		return "", cfdclient.Unreachable(cfg.Server, err)
	}
	list, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return "", err
	}
	for _, item := range list.Items {
		if item.Status == api.PullRequestStatusOpen {
			return item.Id, nil
		}
	}
	if len(list.Items) == 0 {
		return "", fmt.Errorf("找不到分支 %s 的 PR", selector)
	}
	return list.Items[0].Id, nil
}

// prDescription 读取 PR 描述：--desc 与 --desc-file 互斥，文件必须整篇按 UTF-8 解码。
func prDescription(desc, descFile optString) (string, bool, error) {
	if desc.set && descFile.set {
		return "", false, errors.New("--desc 与 --desc-file 不能同时指定")
	}
	if desc.set {
		return desc.value, true, nil
	}
	if !descFile.set {
		return "", false, nil
	}
	data, err := os.ReadFile(descFile.value)
	if err != nil {
		return "", false, fmt.Errorf("读取描述文件 %s 失败：%w", descFile.value, err)
	}
	if !utf8.Valid(data) {
		return "", false, fmt.Errorf("描述文件 %s 不是 UTF-8 编码", descFile.value)
	}
	return string(data), true, nil
}

// optString 记录字符串选项是否被显式指定，以区分「未传」与「传空值」。
type optString struct {
	value string
	set   bool
}

func (o *optString) String() string { return o.value }

func (o *optString) Set(v string) error {
	o.value, o.set = v, true
	return nil
}

// ptr 返回显式指定的值，未指定时为 nil。
func (o *optString) ptr() *string {
	if !o.set {
		return nil
	}
	return &o.value
}
