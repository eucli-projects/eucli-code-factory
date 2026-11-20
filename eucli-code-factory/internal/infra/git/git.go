// Package git 通过 git 命令行操作仓库。
package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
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
	full := args
	if dir != "" {
		full = append([]string{"-C", dir}, args...)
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

// Head 返回 dir 当前提交的完整提交号。
func (c *Client) Head(ctx context.Context, dir string) (string, error) {
	out, err := c.run(ctx, dir, "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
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

// Worktree 是 git 登记的一个工作树。
type Worktree struct {
	Path   string // 本机路径
	Branch string // 分离头指针时为空
}

// ListWorktrees 返回仓库登记的全部工作树，第一项是主检出。
func (c *Client) ListWorktrees(ctx context.Context, repo string) ([]Worktree, error) {
	out, err := c.run(ctx, repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var list []Worktree
	for _, field := range strings.Split(out, "\x00") {
		switch {
		case strings.HasPrefix(field, "worktree "):
			list = append(list, Worktree{Path: filepath.Clean(filepath.FromSlash(strings.TrimPrefix(field, "worktree ")))})
		case strings.HasPrefix(field, "branch ") && len(list) > 0:
			list[len(list)-1].Branch = strings.TrimPrefix(strings.TrimPrefix(field, "branch "), "refs/heads/")
		}
	}
	return list, nil
}

// Changes 返回工作树中未提交的改动（含未跟踪文件，不含被忽略的文件）。
func (c *Client) Changes(ctx context.Context, dir string) ([]string, error) {
	out, err := c.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var changes []string
	for _, e := range parseStatus(out) {
		changes = append(changes, e.code+" "+e.path)
	}
	return changes, nil
}

// IgnoredPaths 返回工作树中被 .gitignore 忽略、且实际存在的路径（以 / 分隔，目录带结尾 /）。
func (c *Client) IgnoredPaths(ctx context.Context, dir string) ([]string, error) {
	out, err := c.run(ctx, dir, "status", "--porcelain=v1", "-z", "--ignored=traditional", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range parseStatus(out) {
		if e.code == "!!" {
			paths = append(paths, e.path)
		}
	}
	return paths, nil
}

type statusEntry struct {
	code string
	path string
}

// parseStatus 解析 status --porcelain=v1 -z 的输出。改名与复制的记录后面跟着原路径，跳过。
func parseStatus(out string) []statusEntry {
	var entries []statusEntry
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		e := statusEntry{code: f[:2], path: f[3:]}
		entries = append(entries, e)
		if e.code[0] == 'R' || e.code[0] == 'C' {
			i++
		}
	}
	return entries
}
