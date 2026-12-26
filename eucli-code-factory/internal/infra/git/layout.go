package git

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	space "eucli-code-factory/internal/space/domain"
)

const (
	devSpaceSuffix    = "-dev-space"
	devSpaceWorktrees = "worktrees"
	devSpaceManage    = "management"
)

// InspectLayout 纯粹从目录结构与 .git 元数据识别 root 属于哪种受支持形态，
// 返回形态（dev-space 或 repo）与主 Git 仓库目录。不读取也不创建任何 .eucli-dev-space/ 文件。
func (r Reader) InspectLayout(root string) (space.Kind, string, error) {
	cleanRoot := filepath.Clean(root)
	st, err := os.Stat(cleanRoot)
	if err != nil {
		return "", "", fmt.Errorf("无法访问目录 %s：%w", cleanRoot, err)
	}
	if !st.IsDir() {
		return "", "", fmt.Errorf("%s 不是目录", cleanRoot)
	}

	// 情况 1：目录本身就是普通 Git 仓库（.git 为目录）或工作树（.git 为文件）。
	dotGit := filepath.Join(cleanRoot, ".git")
	if info, err := os.Stat(dotGit); err == nil {
		if info.IsDir() {
			if err := validateMainRepo(cleanRoot); err != nil {
				return "", "", err
			}
			return space.KindRepo, cleanRoot, nil
		}
		_, commonDir, gerr := resolveGitDir(cleanRoot)
		if gerr == nil && filepath.Base(commonDir) == ".git" {
			mainRoot := filepath.Clean(filepath.Dir(commonDir))
			return "", "", fmt.Errorf("%s 是 Git 工作树目录，请登记其主仓库目录 %s 或上层 dev-space 目录", cleanRoot, mainRoot)
		}
		return "", "", fmt.Errorf("%s 的 .git 不是有效的主仓库目录", cleanRoot)
	}

	// 情况 2：检查是否为 xxx-dev-space 多分支目录结构。
	return inspectDevSpaceLayout(cleanRoot)
}

func inspectDevSpaceLayout(root string) (space.Kind, string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", "", fmt.Errorf("读取目录 %s 失败：%w", root, err)
	}

	var candidates []string
	hasWorktreesDir := false
	hasManagementDir := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if strings.EqualFold(name, devSpaceWorktrees) {
			hasWorktreesDir = true
			continue
		}
		if strings.EqualFold(name, devSpaceManage) {
			hasManagementDir = true
			continue
		}
		sub := filepath.Join(root, name)
		if isDir(filepath.Join(sub, ".git")) {
			candidates = append(candidates, sub)
		}
	}
	sort.Strings(candidates)

	if len(candidates) == 0 {
		return "", "", fmt.Errorf("%s 既不是 Git 仓库，也不包含可识别的主源码仓库目录", root)
	}

	baseName := filepath.Base(root)
	hasSuffix := strings.HasSuffix(strings.ToLower(baseName), devSpaceSuffix)

	chosen, err := pickDevSpaceRepo(root, baseName, hasSuffix, hasWorktreesDir, hasManagementDir, candidates)
	if err != nil {
		return "", "", err
	}
	if err := validateMainRepo(chosen); err != nil {
		return "", "", err
	}
	return space.KindDevSpace, chosen, nil
}

func pickDevSpaceRepo(
	root, baseName string,
	hasSuffix, hasWorktreesDir, hasManagementDir bool,
	candidates []string,
) (string, error) {
	if len(candidates) == 1 {
		repo := candidates[0]
		if hasSuffix || hasWorktreesDir || hasManagementDir || hasLinkedWorktreeUnder(repo, root) {
			return repo, nil
		}
		return "", fmt.Errorf(
			"%s 下找到 Git 仓库 %s，但当前目录不符合 dev-space 布局（缺少 -dev-space 后缀、worktrees/、management/ 或关联工作树）；如需直接登记该仓库，请使用路径 %s",
			root, filepath.Base(repo), repo,
		)
	}

	// 多个候选 Git 仓库时，优先按关联工作树归属消歧，其次按 <name>-dev-space 前缀消歧。
	var withWorktrees []string
	for _, cand := range candidates {
		if hasLinkedWorktreeUnder(cand, root) {
			withWorktrees = append(withWorktrees, cand)
		}
	}
	if len(withWorktrees) == 1 {
		return withWorktrees[0], nil
	}
	if hasSuffix {
		prefix := baseName[:len(baseName)-len(devSpaceSuffix)]
		var prefixMatches []string
		for _, cand := range candidates {
			if strings.EqualFold(filepath.Base(cand), prefix) {
				prefixMatches = append(prefixMatches, cand)
			}
		}
		if len(prefixMatches) == 1 {
			return prefixMatches[0], nil
		}
	}

	names := make([]string, len(candidates))
	for i, c := range candidates {
		names[i] = filepath.Base(c)
	}
	return "", fmt.Errorf("%s 下发现多个 Git 仓库（%s），无法确定唯一主源码仓库", root, strings.Join(names, "、"))
}

func validateMainRepo(repo string) error {
	_, commonDir, err := resolveGitDir(repo)
	if err != nil {
		return err
	}
	if err := checkRefStorage(commonDir); err != nil {
		return err
	}
	if filepath.Base(commonDir) != ".git" {
		return fmt.Errorf("%s 不是受支持的非裸仓库结构（commonDir=%s）", repo, commonDir)
	}
	if _, _, err := parseHeadBranch(filepath.Join(commonDir, "HEAD")); err != nil {
		return fmt.Errorf("读取主仓库 %s 的 HEAD 失败：%w", repo, err)
	}
	return nil
}

// hasLinkedWorktreeUnder 判断 repo 是否至少有一个位于 root 下的关联工作树。
func hasLinkedWorktreeUnder(repo, root string) bool {
	worktreesDir := filepath.Join(repo, ".git", "worktrees")
	entries, err := os.ReadDir(worktreesDir)
	if err != nil {
		return false
	}
	normRoot := canonicalOrClean(root)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		wtRoot, err := readWorktreeRoot(filepath.Join(worktreesDir, entry.Name()))
		if err != nil {
			continue
		}
		if pathWithin(normRoot, canonicalOrClean(wtRoot)) {
			return true
		}
	}
	return false
}

func canonicalOrClean(p string) string {
	clean := filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(real)
	}
	// 路径末端不存在时（例如已被删除的工作树），沿父级找到最近存在的目录解析符号链接与 Windows 8.3 短路径，再拼回后缀。
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{filepath.Clean(real)}, tail...)
			return filepath.Join(parts...)
		}
	}
}

func pathWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
