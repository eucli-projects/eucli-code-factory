package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"eucli-code-factory/internal/infra/cfdclient"
)

// guide 从服务器获取内嵌指南文档；默认直接输出原始 Markdown 文本，--json 时输出 JSON。
func (r *runner) guide(args []string) error {
	var asJSON bool
	pos, err := flags("guide", args, 0, 2, func(fs *flag.FlagSet) {
		fs.BoolVar(&asJSON, "json", false, "以 JSON 格式输出")
	})
	if err != nil {
		return err
	}
	switch len(pos) {
	case 0:
		return r.guideList(asJSON)
	case 1:
		if pos[0] == "list" {
			return r.guideList(asJSON)
		}
		return r.guideShow(pos[0], asJSON)
	case 2:
		if pos[0] != "show" {
			return fmt.Errorf("未知的 guide 子命令 %q\n%s", pos[0], usage)
		}
		return r.guideShow(pos[1], asJSON)
	default:
		return fmt.Errorf("guide 参数过多\n%s", usage)
	}
}

func (r *runner) guideList(asJSON bool) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	resp, err := c.ListGuidesWithResponse(context.Background())
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	list, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	if asJSON {
		r.print(list)
		return nil
	}
	var b strings.Builder
	b.WriteString("# 可用指南目录\n\n")
	for _, g := range list.Guides {
		fmt.Fprintf(&b, "- **`%s`**（%s）：%s\n  - 建议时机：%s\n  - 获取全文：`eucli-cf guide %s`\n",
			g.Name, g.Title, g.Summary, g.When, g.Name)
	}
	_, err = fmt.Fprint(r.out, b.String())
	return err
}

func (r *runner) guideShow(name string, asJSON bool) error {
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	resp, err := c.GetGuideWithResponse(context.Background(), name)
	if err != nil {
		return cfdclient.Unreachable(cfg.Server, err)
	}
	g, err := cfdclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	if err != nil {
		return err
	}
	if asJSON {
		r.print(g)
		return nil
	}
	content := g.Content
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	_, err = fmt.Fprint(r.out, content)
	return err
}
