// Package git 通过 git 命令行与只读文件解析操作仓库：低频写/检出/状态动作调用 git 命令行，
// 高频只读查询（Head、WorktreeBranches）直接读取并解析 .git 文件，不启动 git 进程。
package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"eucli-code-factory/internal/infra/process"
)

// Version 是 Git 版本号。
type Version struct {
	Major, Minor, Patch int
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Less 判断 v 是否低于 o。
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

// MinVersion 是协议要求的最低 Git 版本：相对路径工作树从 2.48 起支持。
var MinVersion = Version{2, 48, 0}

var versionPattern = regexp.MustCompile(`git version (\d+)\.(\d+)\.(\d+)`)

// Client 调用 git 命令行。
type Client struct {
	path    string
	version Version
	timeout time.Duration
}

// New 定位 git 并检查版本，不满足要求时直接报错。
func New(ctx context.Context) (*Client, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("找不到 git：%w", err)
	}
	c := &Client{path: path, timeout: 30 * time.Minute}
	out, err := c.run(ctx, "", "version")
	if err != nil {
		return nil, err
	}
	m := versionPattern.FindStringSubmatch(out)
	if m == nil {
		return nil, fmt.Errorf("无法识别 %s 报告的版本：%q", path, strings.TrimSpace(out))
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	c.version = Version{major, minor, patch}
	if c.version.Less(MinVersion) {
		return nil, fmt.Errorf("%s 的版本 %s 低于要求的 %s", path, c.version, MinVersion)
	}
	return c, nil
}

// Path 返回所用 git 的路径。
func (c *Client) Path() string { return c.path }

// Version 返回所用 git 的版本。
func (c *Client) Version() Version { return c.version }

// exitError 表示 git 以非 0 退出码结束。
type exitError struct {
	args   []string
	code   int
	stderr string
}

func (e *exitError) Error() string {
	return fmt.Sprintf("git %s 失败（退出码 %d）：%s", strings.Join(e.args, " "), e.code, e.stderr)
}

func (c *Client) run(ctx context.Context, dir string, args ...string) (string, error) {
	// core.longpaths：Windows 上工作树里的依赖目录（如 node_modules）路径常超过 260 字符，
	// 不开启时 git 增删工作树会中途失败；其他平台忽略该配置。
	full := append([]string{"-c", "core.longpaths=true"}, args...)
	if dir != "" {
		full = append([]string{"-C", dir}, full...)
	}
	res, err := process.Run(ctx, process.Spec{
		Program: c.path,
		Args:    full,
		Env:     []string{"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"},
		Timeout: c.timeout,
	})
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", &exitError{args: args, code: res.ExitCode, stderr: strings.TrimSpace(string(res.Stderr))}
	}
	return string(res.Stdout), nil
}

// Clone 克隆 source 到 dest。
func (c *Client) Clone(ctx context.Context, source, dest string) error {
	_, err := c.run(ctx, "", "clone", "--", source, dest)
	return err
}

// InitRepo 在 dir 初始化一个独立 Git 仓库，默认分支名为 branch。
func (c *Client) InitRepo(ctx context.Context, dir, branch string) error {
	_, err := c.run(ctx, dir, "init", "-q", "-b", branch)
	return err
}

// CurrentBranch 返回 dir 当前所在的分支；处于分离头指针状态时报错。
func (c *Client) CurrentBranch(ctx context.Context, dir string) (string, error) {
	out, err := c.run(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD")
	var ee *exitError
	if errors.As(err, &ee) && ee.code == 1 {
		return "", fmt.Errorf("%s 处于分离头指针状态，不在任何分支上", dir)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// SetConfig 设置仓库级配置。
func (c *Client) SetConfig(ctx context.Context, repo, key, value string) error {
	_, err := c.run(ctx, repo, "config", "--local", key, value)
	return err
}

// BranchExists 判断本地分支是否存在。
func (c *Client) BranchExists(ctx context.Context, repo, branch string) (bool, error) {
	_, err := c.run(ctx, repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	var ee *exitError
	if errors.As(err, &ee) && ee.code == 1 {
		return false, nil
	}
	return err == nil, err
}

// AddWorktree 从 startPoint 新建分支 branch，并在 path 创建它的工作树。
func (c *Client) AddWorktree(ctx context.Context, repo, path, branch, startPoint string) error {
	_, err := c.run(ctx, repo, "worktree", "add", "-b", branch, path, startPoint)
	return err
}

// RemoveWorktree 删除工作树，未提交的改动一并丢弃。
func (c *Client) RemoveWorktree(ctx context.Context, repo, path string) error {
	_, err := c.run(ctx, repo, "worktree", "remove", "--force", path)
	return err
}

// PruneWorktrees 清除已不存在的工作树的登记。
func (c *Client) PruneWorktrees(ctx context.Context, repo string) error {
	_, err := c.run(ctx, repo, "worktree", "prune")
	return err
}

// DeleteBranch 删除本地分支，不要求已合并。
func (c *Client) DeleteBranch(ctx context.Context, repo, branch string) error {
	_, err := c.run(ctx, repo, "branch", "-D", branch)
	return err
}

// ResolveCommit 把 ref 解析为完整提交号。
func (c *Client) ResolveCommit(ctx context.Context, repo, ref string) (string, error) {
	out, err := c.run(ctx, repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// ShowFile 读取提交 commit 中的文件 path（相对仓库根、以 / 分隔）；文件不存在时返回 false。
// path 指向目录或子模块等非普通文件时报错。
func (c *Client) ShowFile(ctx context.Context, repo, commit, path string) ([]byte, bool, error) {
	out, err := c.run(ctx, repo, "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return nil, false, err
	}
	entry := strings.TrimSuffix(out, "\x00")
	if entry == "" {
		return nil, false, nil
	}
	meta, name, ok := strings.Cut(entry, "\t")
	fields := strings.Fields(meta)
	if !ok || name != path || len(fields) != 3 {
		return nil, false, fmt.Errorf("无法解析 git ls-tree 对 %s 的输出：%q", path, entry)
	}
	if fields[1] != "blob" {
		return nil, false, fmt.Errorf("提交 %s 中的 %s 不是普通文件（%s）", commit, path, fields[1])
	}
	content, err := c.run(ctx, repo, "cat-file", "blob", fields[2])
	if err != nil {
		return nil, false, err
	}
	return []byte(content), true, nil
}
