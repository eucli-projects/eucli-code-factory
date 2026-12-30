package git

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	space "eucli-repodesk/internal/space/domain"
)

// maxRepoScanDepth 限制目录树向下探测子仓库的最大层数，兼顾嵌套项目集合与扫描速度。
const maxRepoScanDepth = 3

// skipScanDirs 是扫描子仓库时跳过的常见构建/依赖缓存目录（避免遍历数万依赖文件）。
var skipScanDirs = map[string]struct{}{
	"node_modules":  {},
	"target":        {},
	"dist":          {},
	"build":         {},
	"out":           {},
	"vendor":        {},
	"venv":          {},
	"__pycache__":   {},
	"coverage":      {},
	".git":          {},
	".next":         {},
	".nuxt":         {},
	".turbo":        {},
	".cache":        {},
	".parcel-cache": {},
	".vite":         {},
	".venv":         {},
	".gradle":       {},
	".pytest_cache": {},
	".mypy_cache":   {},
	".ruff_cache":   {},
	".tox":          {},
}

// DiscoverRepos 纯粹基于 .git 元数据自动扫描 root 下的全部独立 Git 仓库，并按共享 .git commonDir 去重：
//   - root 本身是主仓库：返回唯一项（ID="."）
//   - root 本身是关联工作树：报错指引登记其主仓库或上层目录
//   - root 非仓库：向下有限深度扫描，关联工作树自动归并到同一主仓库，不依赖任何私有目录命名规范。
func (r Reader) DiscoverRepos(root string) ([]space.DiscoveredRepo, error) {
	cleanRoot := filepath.Clean(root)
	st, err := os.Stat(cleanRoot)
	if err != nil {
		return nil, fmt.Errorf("无法访问目录 %s：%w", cleanRoot, err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s 不是目录", cleanRoot)
	}

	dotGit := filepath.Join(cleanRoot, ".git")
	if info, err := os.Stat(dotGit); err == nil {
		if info.IsDir() {
			if err := validateMainRepo(cleanRoot); err != nil {
				return nil, err
			}
			return []space.DiscoveredRepo{
				{ID: ".", Name: filepath.Base(cleanRoot), Root: cleanRoot},
			}, nil
		}
		_, commonDir, gerr := resolveGitDir(cleanRoot)
		if gerr == nil && filepath.Base(commonDir) == ".git" {
			mainRoot := filepath.Clean(filepath.Dir(commonDir))
			return nil, fmt.Errorf("%s 是 Git 工作树目录，请登记其主仓库目录 %s 或上层目录", cleanRoot, mainRoot)
		}
		return nil, fmt.Errorf("%s 的 .git 不是有效的主仓库目录", cleanRoot)
	}

	seen := map[string]space.DiscoveredRepo{}
	normRoot := canonicalOrClean(cleanRoot)
	scanSubdirRepos(cleanRoot, normRoot, cleanRoot, 1, seen)

	repos := make([]space.DiscoveredRepo, 0, len(seen))
	for _, repo := range seen {
		repos = append(repos, repo)
	}
	sortDiscoveredRepos(repos)
	return repos, nil
}

func scanSubdirRepos(baseRoot, normBaseRoot, dir string, depth int, seen map[string]space.DiscoveredRepo) {
	if depth > maxRepoScanDepth {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if _, skip := skipScanDirs[name]; skip {
			continue
		}
		sub := filepath.Join(dir, name)
		if _, err := os.Stat(filepath.Join(sub, ".git")); err == nil {
			recordDiscoveredRepo(baseRoot, normBaseRoot, sub, seen)
			// 命中仓库或工作树后不再深入其内部，避免把子模块或嵌套测试夹具误识别为顶层独立仓库。
			continue
		}
		scanSubdirRepos(baseRoot, normBaseRoot, sub, depth+1, seen)
	}
}

func recordDiscoveredRepo(baseRoot, normBaseRoot, candidate string, seen map[string]space.DiscoveredRepo) {
	_, commonDir, err := resolveGitDir(candidate)
	if err != nil || filepath.Base(commonDir) != ".git" {
		return
	}
	mainRoot := filepath.Clean(filepath.Dir(commonDir))
	if err := validateMainRepo(mainRoot); err != nil {
		return
	}
	key := space.PathKey(canonicalOrClean(commonDir))
	if _, exists := seen[key]; exists {
		return
	}
	relID := repoRelativeID(baseRoot, normBaseRoot, mainRoot, candidate)
	seen[key] = space.DiscoveredRepo{
		ID:   relID,
		Name: relID,
		Root: mainRoot,
	}
}

// repoRelativeID 生成仓库在已登记目录内的稳定相对标识：
// 优先采用主工作树相对于 baseRoot 的路径；若主仓库位于 baseRoot 外部（目录内仅包含其工作树），退回使用命中的子路径。
func repoRelativeID(baseRoot, normBaseRoot, mainRoot, fallbackSub string) string {
	normMain := canonicalOrClean(mainRoot)
	if pathWithin(normBaseRoot, normMain) {
		if rel, err := filepath.Rel(normBaseRoot, normMain); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	if rel, err := filepath.Rel(baseRoot, fallbackSub); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.Base(mainRoot)
}

func sortDiscoveredRepos(repos []space.DiscoveredRepo) {
	sort.Slice(repos, func(i, j int) bool {
		di := strings.Count(repos[i].ID, "/")
		dj := strings.Count(repos[j].ID, "/")
		if di != dj {
			return di < dj
		}
		li, lj := strings.ToLower(repos[i].ID), strings.ToLower(repos[j].ID)
		if li != lj {
			return li < lj
		}
		return repos[i].ID < repos[j].ID
	})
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

func canonicalOrClean(p string) string {
	clean := filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(real)
	}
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
