package domain

import (
	"fmt"
	"path/filepath"
	"sort"
)

// WorktreeInfo 是从 .git 元数据与磁盘读取到的一个工作树快照。
type WorktreeInfo struct {
	Path     string // 工作树根目录
	Main     bool   // 是否为主工作树
	Branch   string // 所在分支名；分离头指针时为空
	Detached bool   // 是否处于分离头指针状态
	Head     string // 当前提交号；读取失败或尚无提交时为空
	Exists   bool   // 工作树目录当前是否存在于磁盘
	Problem  string // 读取 HEAD 失败等额外原因
}

// BranchTarget 是一个可查看的分支或工作树目标。
type BranchTarget struct {
	Name       string // 分支名，或分离头指针目标名
	Worktree   string // 工作树路径；未检出时为空
	GitDir     string // 仓库共享的 .git 目录
	Main       bool   // 是否为主工作树
	CheckedOut bool   // 是否已检出到工作树
	Detached   bool   // 是否处于分离头指针状态
	Head       string // 当前提交号；不可读时为空
	Problem    string // 不可查看的原因（工作树缺失或读不到 HEAD）
}

// RepoStatus 是已登记目录内单个独立 Git 仓库的只读状态。
type RepoStatus struct {
	ID         string
	Name       string
	Root       string
	MainBranch string
	MainCommit string
	Branches   []BranchTarget
	Problems   []string
}

// Status 是已登记目录或 Git 仓库的只读状态（支持 0 个、1 个或多个独立仓库）。
type Status struct {
	ID         string
	Root       string
	Kind       Kind
	IconSVG    string
	Repos      []RepoStatus
	RepoRoot   string
	MainBranch string
	MainCommit string
	Branches   []BranchTarget
	Problems   []string
}

// BuildTargets 把从仓库读到的全部工作树与本地分支合并为统一、确定顺序的目标列表：
// 1. 主工作树在最前；
// 2. 其余已检出工作树按名称（同名称再按路径）排列；
// 3. 未检出到任何工作树的本地分支按名称排列。
func BuildTargets(gitDir string, worktrees []WorktreeInfo, localBranches map[string]string) (
	mainBranch, mainCommit string, targets []BranchTarget, problems []string,
) {
	usedNames := map[string]bool{}
	checkedOutBranches := map[string]bool{}

	var mainWT *WorktreeInfo
	var linked []WorktreeInfo
	for i := range worktrees {
		w := worktrees[i]
		if w.Main && mainWT == nil {
			copyW := w
			mainWT = &copyW
		} else {
			linked = append(linked, w)
		}
	}

	makeWorktreeTarget := func(w WorktreeInfo) BranchTarget {
		name := w.Branch
		if w.Detached || name == "" {
			name = detachedLabel(w.Head, w.Path, usedNames)
		} else {
			usedNames[name] = true
			checkedOutBranches[name] = true
		}
		problem := w.Problem
		head := w.Head
		if !w.Exists {
			problem = fmt.Sprintf("工作树 %s 不存在", w.Path)
			head = ""
		}
		if problem != "" {
			problems = append(problems, problem)
		}
		return BranchTarget{
			Name:       name,
			Worktree:   w.Path,
			GitDir:     gitDir,
			Main:       w.Main,
			CheckedOut: true,
			Detached:   w.Detached || w.Branch == "",
			Head:       head,
			Problem:    problem,
		}
	}

	targets = make([]BranchTarget, 0, len(worktrees)+len(localBranches))
	if mainWT != nil {
		mt := makeWorktreeTarget(*mainWT)
		mainBranch = mt.Name
		mainCommit = mt.Head
		targets = append(targets, mt)
	}

	// 先按确定性顺序对关联工作树排序，保证分离头指针去重命名也完全确定。
	sort.Slice(linked, func(i, j int) bool {
		if linked[i].Branch != linked[j].Branch {
			return linked[i].Branch < linked[j].Branch
		}
		return PathKey(linked[i].Path) < PathKey(linked[j].Path)
	})
	linkedTargets := make([]BranchTarget, 0, len(linked))
	for _, w := range linked {
		linkedTargets = append(linkedTargets, makeWorktreeTarget(w))
	}
	sort.Slice(linkedTargets, func(i, j int) bool {
		if linkedTargets[i].Name != linkedTargets[j].Name {
			return linkedTargets[i].Name < linkedTargets[j].Name
		}
		return PathKey(linkedTargets[i].Worktree) < PathKey(linkedTargets[j].Worktree)
	})
	targets = append(targets, linkedTargets...)

	// 补齐未检出到任何工作树的本地分支。
	extra := make([]string, 0, len(localBranches))
	for name := range localBranches {
		if !checkedOutBranches[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		targets = append(targets, BranchTarget{
			Name:       name,
			GitDir:     gitDir,
			Main:       false,
			CheckedOut: false,
			Head:       localBranches[name],
		})
	}

	sort.Strings(problems)
	if problems == nil {
		problems = []string{}
	}
	return mainBranch, mainCommit, targets, problems
}

// detachedLabel 为分离头指针工作树生成稳定且不与已有目标冲突的展示名。
func detachedLabel(head, wtPath string, used map[string]bool) string {
	base := "detached"
	if len(head) >= 7 {
		base = "detached@" + head[:7]
	} else if head != "" {
		base = "detached@" + head
	}
	if !used[base] {
		used[base] = true
		return base
	}
	dir := filepath.Base(filepath.Clean(wtPath))
	if dir != "" && dir != "." && dir != string(filepath.Separator) {
		cand := fmt.Sprintf("%s (%s)", base, dir)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s#%d", base, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}
