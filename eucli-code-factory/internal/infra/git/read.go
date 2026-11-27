package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// maxSymrefDepth 限制符号引用链的最大展开层数，防止循环引用死循环。
	maxSymrefDepth = 8
	// reftableSentinel 是 Git 使用 reftable 引用存储格式时写入 HEAD 的占位引用。
	reftableSentinel = "refs/heads/.invalid"
)

// Head 直接读取并解析 dir 的 .git 文件返回当前提交的完整提交号，不启动 git 进程。
// 支持主仓库与工作树（绝对/相对 gitdir）、符号引用链、松散引用、packed-refs 与分离头指针；
// 遇到不支持的引用存储格式（如 reftable）或损坏结构时直接报错，不回退调用 git。
func (c *Client) Head(ctx context.Context, dir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	gitDir, commonDir, err := resolveGitDir(dir)
	if err != nil {
		return "", err
	}
	if err := checkRefStorage(commonDir); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", fmt.Errorf("读取 %s 的 HEAD 失败：%w", dir, err)
	}
	val := strings.TrimSpace(string(raw))
	for depth := 0; depth < maxSymrefDepth; depth++ {
		if val == "" {
			return "", fmt.Errorf("%s 的 HEAD 内容为空", dir)
		}
		if ref, ok := cutSymref(val); ok {
			if err := validateRefName(dir, ref); err != nil {
				return "", err
			}
			next, err := readRef(dir, gitDir, commonDir, ref)
			if err != nil {
				return "", err
			}
			val = next
			continue
		}
		oid, ok := normalizeCommitHash(val)
		if !ok {
			return "", fmt.Errorf("%s 的 HEAD 内容不是有效的提交号或引用：%q", dir, val)
		}
		return oid, nil
	}
	return "", fmt.Errorf("%s 的符号引用层级超过 %d 层（可能存在循环引用）", dir, maxSymrefDepth)
}

// WorktreeBranches 直接读取并解析仓库的 .git 与 .git/worktrees 元数据，返回全部工作树（含主检出）：
// 路径 → 所在分支，分离头指针时分支为空。不启动 git 进程，遇到不支持或损坏的结构直接报错。
func (c *Client) WorktreeBranches(ctx context.Context, repo string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, commonDir, err := resolveGitDir(repo)
	if err != nil {
		return nil, err
	}
	if err := checkRefStorage(commonDir); err != nil {
		return nil, err
	}
	if filepath.Base(commonDir) != ".git" {
		return nil, fmt.Errorf("%s 不是受支持的非裸仓库结构（commonDir=%s）", repo, commonDir)
	}
	mainRoot := filepath.Clean(filepath.Dir(commonDir))
	mainBranch, err := parseHeadBranch(filepath.Join(commonDir, "HEAD"))
	if err != nil {
		return nil, fmt.Errorf("读取主工作树 %s 的 HEAD 失败：%w", mainRoot, err)
	}
	result := map[string]string{mainRoot: mainBranch}

	worktreesDir := filepath.Join(commonDir, "worktrees")
	entries, err := os.ReadDir(worktreesDir)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败：%w", worktreesDir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		adminDir := filepath.Join(worktreesDir, entry.Name())
		wtRoot, err := readWorktreeRoot(adminDir)
		if err != nil {
			return nil, err
		}
		branch, err := parseHeadBranch(filepath.Join(adminDir, "HEAD"))
		if err != nil {
			return nil, fmt.Errorf("读取工作树 %s（%s）的 HEAD 失败：%w", wtRoot, adminDir, err)
		}
		result[wtRoot] = branch
	}
	return result, nil
}

// resolveGitDir 解析工作目录对应的 gitDir（当前工作树元数据目录）与 commonDir（仓库共享元数据目录）。
func resolveGitDir(dir string) (gitDir, commonDir string, err error) {
	dotGit := filepath.Join(dir, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return "", "", fmt.Errorf("%s 不是有效的 Git 工作树：%w", dir, err)
	}
	if info.IsDir() {
		gitDir = filepath.Clean(dotGit)
	} else {
		raw, err := os.ReadFile(dotGit)
		if err != nil {
			return "", "", fmt.Errorf("读取 %s 失败：%w", dotGit, err)
		}
		line := strings.TrimSpace(string(raw))
		if !strings.HasPrefix(line, "gitdir:") {
			return "", "", fmt.Errorf("%s 内容不是有效的 gitdir 指针：%q", dotGit, line)
		}
		target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if target == "" {
			return "", "", fmt.Errorf("%s 中的 gitdir 路径为空", dotGit)
		}
		gitDir = resolveRelativePath(dir, target)
		st, err := os.Stat(gitDir)
		if err != nil || !st.IsDir() {
			return "", "", fmt.Errorf("%s 指向的 gitdir %s 不存在或不是目录", dotGit, gitDir)
		}
	}

	commonDir, err = readCommonDir(gitDir)
	if err != nil {
		return "", "", err
	}
	return gitDir, commonDir, nil
}

// readCommonDir 解析 gitDir 对应的共享元数据目录；不存在 commondir 文件时返回 gitDir 本身。
func readCommonDir(gitDir string) (string, error) {
	path := filepath.Join(gitDir, "commondir")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gitDir, nil
	}
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	target := strings.TrimSpace(string(raw))
	if target == "" {
		return "", fmt.Errorf("%s 内容为空", path)
	}
	commonDir := resolveRelativePath(gitDir, target)
	st, err := os.Stat(commonDir)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s 指向的共享目录 %s 不存在或不是目录", path, commonDir)
	}
	return commonDir, nil
}

// readWorktreeRoot 读取 .git/worktrees/<name>/gitdir 并推导该工作树的根目录路径。
func readWorktreeRoot(adminDir string) (string, error) {
	gitdirFile := filepath.Join(adminDir, "gitdir")
	raw, err := os.ReadFile(gitdirFile)
	if err != nil {
		return "", fmt.Errorf("读取工作树指针 %s 失败：%w", gitdirFile, err)
	}
	target := strings.TrimSpace(string(raw))
	if target == "" {
		return "", fmt.Errorf("工作树指针 %s 内容为空", gitdirFile)
	}
	dotGitPath := resolveRelativePath(adminDir, target)
	if filepath.Base(dotGitPath) != ".git" {
		return "", fmt.Errorf("工作树指针 %s 指向 %q，未以 .git 结尾", gitdirFile, dotGitPath)
	}
	return filepath.Clean(filepath.Dir(dotGitPath)), nil
}

// checkRefStorage 检查仓库是否使用了暂不支持的引用存储格式（如 reftable）。
func checkRefStorage(commonDir string) error {
	if _, err := os.Stat(filepath.Join(commonDir, "reftable")); err == nil {
		return fmt.Errorf("%s 使用了暂不支持的 reftable 引用存储格式", commonDir)
	}
	return nil
}

// parseHeadBranch 解析 HEAD 文件内容：指向分支时返回去掉 refs/heads/ 前缀的分支名，分离头指针时返回空串。
func parseHeadBranch(headPath string) (string, error) {
	raw, err := os.ReadFile(headPath)
	if err != nil {
		return "", err
	}
	val := strings.TrimSpace(string(raw))
	if val == "" {
		return "", fmt.Errorf("HEAD 内容为空")
	}
	if ref, ok := cutSymref(val); ok {
		if ref == reftableSentinel {
			return "", fmt.Errorf("仓库使用了暂不支持的 reftable 引用存储格式")
		}
		if ref == "" {
			return "", fmt.Errorf("HEAD 中的引用名为空")
		}
		return strings.TrimPrefix(ref, "refs/heads/"), nil
	}
	if _, ok := normalizeCommitHash(val); ok {
		return "", nil
	}
	return "", fmt.Errorf("HEAD 内容不是有效的提交号或引用：%q", val)
}

// readRef 读取引用值（可能是提交号或下一层符号引用）：优先查松散文件，共享引用再查 packed-refs。
func readRef(dir, gitDir, commonDir, ref string) (string, error) {
	perWorktree := isPerWorktreeRef(ref)
	base := commonDir
	if perWorktree {
		base = gitDir
	}
	loosePath := filepath.Join(base, filepath.FromSlash(ref))
	raw, err := os.ReadFile(loosePath)
	if err == nil {
		return strings.TrimSpace(string(raw)), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("读取引用文件 %s 失败：%w", loosePath, err)
	}
	if !perWorktree {
		oid, found, perr := lookupPackedRef(filepath.Join(commonDir, "packed-refs"), ref)
		if perr != nil {
			return "", perr
		}
		if found {
			return oid, nil
		}
	}
	return "", fmt.Errorf("%s 中无法解析引用 %q（分支可能尚未有提交）", dir, ref)
}

// lookupPackedRef 在 packed-refs 中精确查找 ref 对应的提交号。
func lookupPackedRef(path, ref string) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		oid, name, ok := strings.Cut(line, " ")
		if !ok || name != ref {
			continue
		}
		norm, valid := normalizeCommitHash(oid)
		if !valid {
			return "", false, fmt.Errorf("%s 中引用 %q 对应的提交号无效：%q", path, ref, oid)
		}
		return norm, true, nil
	}
	return "", false, nil
}

// isPerWorktreeRef 按 Git 规则判断引用是否存放在各工作树独立的 gitDir 中。
func isPerWorktreeRef(ref string) bool {
	if !strings.Contains(ref, "/") {
		return true
	}
	return strings.HasPrefix(ref, "refs/bisect/") ||
		strings.HasPrefix(ref, "refs/worktree/") ||
		strings.HasPrefix(ref, "refs/rewritten/")
}

func cutSymref(val string) (string, bool) {
	if !strings.HasPrefix(val, "ref:") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(val, "ref:")), true
}

func validateRefName(dir, ref string) error {
	if ref == reftableSentinel {
		return fmt.Errorf("%s 使用了暂不支持的 reftable 引用存储格式", dir)
	}
	if ref == "" || strings.HasPrefix(ref, "/") || strings.Contains(ref, "\\") {
		return fmt.Errorf("%s 中的引用名不合法：%q", dir, ref)
	}
	for _, seg := range strings.Split(ref, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%s 中的引用名不合法：%q", dir, ref)
		}
	}
	return nil
}

func resolveRelativePath(baseDir, raw string) string {
	p := filepath.FromSlash(raw)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}

func normalizeCommitHash(val string) (string, bool) {
	if len(val) != 40 && len(val) != 64 {
		return "", false
	}
	for i := 0; i < len(val); i++ {
		ch := val[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return "", false
		}
	}
	return strings.ToLower(val), true
}
