package cli

import (
	"context"
	"flag"
	"fmt"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// git 处理只读 Git 视图查询子命令：targets、log、commit、status、file。
func (r *runner) git(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("git 需要子命令\n%s", usage)
	}
	c, cfg, err := r.api()
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch sub, rest := args[0], args[1:]; sub {
	case "targets":
		return r.gitTargets(ctx, c, cfg, rest)
	case "log":
		return r.gitLog(ctx, c, cfg, rest)
	case "commit":
		return r.gitCommit(ctx, c, cfg, rest)
	case "status":
		return r.gitStatus(ctx, c, cfg, rest)
	case "file":
		return r.gitFile(ctx, c, cfg, rest)
	default:
		return fmt.Errorf("未知的 git 子命令 %q\n%s", sub, usage)
	}
}

func (r *runner) gitTargets(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	var spaceID, repoID string
	if _, err := flags("git targets", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记目录 ID")
		fs.StringVar(&repoID, "repo", "", "子仓库标识（多仓库目录内按相对路径指定）")
	}); err != nil {
		return err
	}
	id, repo, err := r.locateSpaceRepo(c, cfg, spaceID, repoID)
	if err != nil {
		return err
	}
	params := &api.GitViewTargetsParams{}
	if repo != "" {
		params.Repo = &repo
	}
	resp, err := c.GitViewTargetsWithResponse(ctx, id, params)
	if err != nil {
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r *runner) gitLog(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	var spaceID, repoID, target string
	var skip, limit int
	if _, err := flags("git log", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记目录 ID")
		fs.StringVar(&repoID, "repo", "", "子仓库标识（多仓库目录内按相对路径指定）")
		fs.StringVar(&target, "target", "", "只看该分支/目标的历史；留空看全部")
		fs.IntVar(&skip, "skip", 0, "跳过的提交数")
		fs.IntVar(&limit, "limit", 0, "返回条数（1～500，默认 100）")
	}); err != nil {
		return err
	}
	id, repo, err := r.locateSpaceRepo(c, cfg, spaceID, repoID)
	if err != nil {
		return err
	}
	params := &api.GitViewLogParams{}
	if repo != "" {
		params.Repo = &repo
	}
	if target != "" {
		params.Target = &target
	}
	if skip != 0 {
		params.Skip = &skip
	}
	if limit != 0 {
		params.Limit = &limit
	}
	resp, err := c.GitViewLogWithResponse(ctx, id, params)
	if err != nil {
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r *runner) gitCommit(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	var spaceID, repoID string
	pos, err := flags("git commit", args, 1, 1, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记目录 ID")
		fs.StringVar(&repoID, "repo", "", "子仓库标识（多仓库目录内按相对路径指定）")
	})
	if err != nil {
		return err
	}
	id, repo, err := r.locateSpaceRepo(c, cfg, spaceID, repoID)
	if err != nil {
		return err
	}
	params := &api.GitViewCommitParams{}
	if repo != "" {
		params.Repo = &repo
	}
	resp, err := c.GitViewCommitWithResponse(ctx, id, pos[0], params)
	if err != nil {
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r *runner) gitStatus(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	var spaceID, repoID, target string
	if _, err := flags("git status", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记目录 ID")
		fs.StringVar(&repoID, "repo", "", "子仓库标识（多仓库目录内按相对路径指定）")
		fs.StringVar(&target, "target", "", "工作树对应的分支/目标名；留空由当前目录推断")
	}); err != nil {
		return err
	}
	id, repo, resolvedTarget, err := r.locateTarget(c, cfg, spaceID, repoID, target)
	if err != nil {
		return err
	}
	params := &api.GitViewStatusParams{Target: resolvedTarget}
	if repo != "" {
		params.Repo = &repo
	}
	resp, err := c.GitViewStatusWithResponse(ctx, id, params)
	if err != nil {
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r *runner) gitFile(ctx context.Context, c *api.ClientWithResponses, cfg ClientConfig, args []string) error {
	var spaceID, repoID, side, target, commit, filePath, oldPath string
	if _, err := flags("git file", args, 0, 0, func(fs *flag.FlagSet) {
		fs.StringVar(&spaceID, "space", "", "已登记目录 ID")
		fs.StringVar(&repoID, "repo", "", "子仓库标识（多仓库目录内按相对路径指定）")
		fs.StringVar(&side, "side", "", "改动范围：commit、staged 或 unstaged")
		fs.StringVar(&target, "target", "", "side 为 staged/unstaged 时的目标名")
		fs.StringVar(&commit, "commit", "", "side 为 commit 时的完整提交号")
		fs.StringVar(&filePath, "path", "", "以 / 分隔的仓库内相对路径")
		fs.StringVar(&oldPath, "old-path", "", "改名或复制的来源路径")
	}); err != nil {
		return err
	}
	if side == "" {
		return fmt.Errorf("git file 缺少参数 --side")
	}
	if filePath == "" {
		return fmt.Errorf("git file 缺少参数 --path")
	}
	var id, repo string
	var err error
	if side == "commit" {
		id, repo, err = r.locateSpaceRepo(c, cfg, spaceID, repoID)
	} else {
		id, repo, target, err = r.locateTarget(c, cfg, spaceID, repoID, target)
	}
	if err != nil {
		return err
	}
	params := &api.GitViewFileParams{
		Side: api.GitViewFileParamsSide(side),
		Path: filePath,
	}
	if repo != "" {
		params.Repo = &repo
	}
	if target != "" {
		params.Target = &target
	}
	if commit != "" {
		params.Commit = &commit
	}
	if oldPath != "" {
		params.OldPath = &oldPath
	}
	resp, err := c.GitViewFileWithResponse(ctx, id, params)
	if err != nil {
		return rddclient.Unreachable(cfg.Server, err)
	}
	return printResult(r, resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}
