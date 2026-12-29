// Package domain 定义 Git 视图的业务概念：可查看的目标、提交、文件改动与内容，以及查询参数的校验。
// 只做计算，不做 I/O。
package domain

import (
	"fmt"
	"strings"
)

// Target 是可查看的一个目标：主工作树、关联工作树或未检出的本地分支。
type Target struct {
	Name       string // 分支名或分离头指针目标名
	Worktree   string // 工作树路径；未检出时为空
	GitDir     string // 仓库共享的 .git 目录：提交、引用与各工作树的暂存区都在其中
	Main       bool   // 是否为主工作树
	CheckedOut bool   // 是否已检出到工作树
	Detached   bool   // 是否处于分离头指针状态
	Head       string // 当前提交；读取失败时为空，原因见 Problem
	Problem    string // 工作树缺失或读不到 HEAD 时的说明
}

// Commit 是提交图中的一个提交。
type Commit struct {
	ID      string
	Parents []string
	Author  string
	Email   string
	Time    int64 // 作者时间，Unix 秒
	Summary string
}

// LogPage 是一页提交（拓扑顺序，新的在前）。
type LogPage struct {
	Commits []Commit
	HasMore bool
}

// ChangeKind 是文件改动的种类。
type ChangeKind string

const (
	Added       ChangeKind = "added"
	Deleted     ChangeKind = "deleted"
	Modified    ChangeKind = "modified"
	Renamed     ChangeKind = "renamed"
	Copied      ChangeKind = "copied"
	TypeChanged ChangeKind = "typeChanged"
	Conflicted  ChangeKind = "conflicted"
)

// LineStats 是一个文件的增删行数。
type LineStats struct {
	Added   int
	Removed int
}

// FileChange 是一个文件的改动。
type FileChange struct {
	Path    string
	OldPath string // 改名或复制的来源；其他情况为空
	Kind    ChangeKind
	Stats   *LineStats // 任一侧是二进制或过大时为空
	Binary  bool
}

// CommitDetail 是一次提交的完整信息与它改动的文件（相对第一个父提交）。
type CommitDetail struct {
	ID      string
	Parents []string
	Author  string
	Email   string
	Time    int64
	Message string
	Files   []FileChange
}

// WorktreeStatus 是工作树的未提交改动。
type WorktreeStatus struct {
	Head     string // 尚无提交时为空
	Staged   []FileChange
	Unstaged []FileChange // 含未跟踪文件（种类为 added）
}

// ContentKind 是文件某一侧内容的种类。
type ContentKind string

const (
	Absent   ContentKind = "absent"
	Text     ContentKind = "text"
	Binary   ContentKind = "binary"
	TooLarge ContentKind = "tooLarge"
)

// Content 是文件某一侧的内容：只有 Text 带正文，Binary 与 TooLarge 只带大小。
type Content struct {
	Kind ContentKind
	Text string
	Size int64
}

// FilePair 是文件改动前、改动后的两份内容。
type FilePair struct {
	Before Content
	After  Content
}

// FileContent 是批量读取里的一个文件：成功时带两侧内容，失败时只带原因。
// 单个文件失败不影响同批其他文件。
type FileContent struct {
	Path   string
	Before Content
	After  Content
	Error  string
}

// FilesQuery 是一次取多个文件内容的参数：范围与单次相同，多一份文件清单。
type FilesQuery struct {
	Scope FileScope
	Items []FileItem
}

// FileScope 是「看哪一种改动」的范围参数，单个与批量共用。
type FileScope struct {
	Side   Side
	Target string // SideStaged 与 SideUnstaged 必填
	Commit string // SideCommit 必填
}

// Validate 校验范围参数。
func (s FileScope) Validate() error {
	switch s.Side {
	case SideCommit:
		if s.Commit == "" {
			return fmt.Errorf("查看提交中的文件时必须提供 commit")
		}
		if err := ValidateCommit(s.Commit); err != nil {
			return err
		}
		if s.Target != "" {
			return fmt.Errorf("查看提交中的文件时不接受 target")
		}
	case SideStaged, SideUnstaged:
		if s.Target == "" {
			return fmt.Errorf("查看%s的文件时必须提供 target", sideLabel(s.Side))
		}
		if s.Commit != "" {
			return fmt.Errorf("查看%s的文件时不接受 commit", sideLabel(s.Side))
		}
	default:
		return fmt.Errorf("side %q 不合法：应为 commit、staged 或 unstaged", s.Side)
	}
	return nil
}

// FileItem 是批量里的一个文件。
type FileItem struct {
	Path    string
	OldPath string
}

// MaxFilesPerBatch 是一批里最多取多少个文件：一次塞太多会让单次请求过长，起不到分摊的作用。
const MaxFilesPerBatch = 200

// Validate 校验批量参数：范围参数按单次规则校验，文件清单不能为空且不超过上限。
func (q FilesQuery) Validate() error {
	if err := q.Scope.Validate(); err != nil {
		return err
	}
	if len(q.Items) == 0 {
		return fmt.Errorf("文件清单不能为空")
	}
	if len(q.Items) > MaxFilesPerBatch {
		return fmt.Errorf("一次最多取 %d 个文件，实际 %d 个", MaxFilesPerBatch, len(q.Items))
	}
	for _, item := range q.Items {
		if err := ValidatePath(item.Path); err != nil {
			return err
		}
		if item.OldPath != "" {
			if err := ValidatePath(item.OldPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// Side 指定要看的是哪一种改动。
type Side string

const (
	SideCommit   Side = "commit"   // 某次提交：第一个父提交 → 该提交
	SideStaged   Side = "staged"   // 已暂存：HEAD → 暂存区
	SideUnstaged Side = "unstaged" // 未暂存：暂存区 → 工作树
)

// FileQuery 是读取单个文件两侧内容的参数：范围加上一个文件。
type FileQuery struct {
	Scope FileScope
	Path  string
	// OldPath 是改名或复制的来源；为空时两侧都取 Path。
	OldPath string
}

// Validate 校验参数组合与取值。
func (q FileQuery) Validate() error {
	if err := q.Scope.Validate(); err != nil {
		return err
	}
	if err := ValidatePath(q.Path); err != nil {
		return err
	}
	if q.OldPath != "" {
		return ValidatePath(q.OldPath)
	}
	return nil
}

func sideLabel(s Side) string {
	if s == SideStaged {
		return "已暂存改动"
	}
	return "未暂存改动"
}

// ValidatePath 校验仓库内的相对路径：以 / 分隔，不能为空、不能是绝对路径、不能含 . 或 .. 段。
func ValidatePath(p string) error {
	if p == "" {
		return fmt.Errorf("文件路径不能为空")
	}
	if strings.Contains(p, "\\") || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return fmt.Errorf("文件路径 %q 不合法：应为以 / 分隔的仓库内相对路径", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("文件路径 %q 不合法：含有空段、. 或 ..", p)
		}
	}
	return nil
}

// 一页提交数的范围与缺省值。
const (
	DefaultLogLimit = 100
	MaxLogLimit     = 500
)

// LogWindow 校验分页参数：limit 为 0 时取缺省值。
func LogWindow(skip, limit int) (int, int, error) {
	if skip < 0 {
		return 0, 0, fmt.Errorf("skip 不能为负数")
	}
	if limit == 0 {
		limit = DefaultLogLimit
	}
	if limit < 1 || limit > MaxLogLimit {
		return 0, 0, fmt.Errorf("limit 应在 1～%d 之间", MaxLogLimit)
	}
	return skip, limit, nil
}

// Tips 返回提交图的起点：指定目标时只取它的 HEAD，否则取全部能读到 HEAD 的目标（去重，保持顺序）。
func Tips(targets []Target, name string) ([]string, error) {
	if name != "" {
		t, err := Find(targets, name)
		if err != nil {
			return nil, err
		}
		if t.Head == "" {
			return nil, fmt.Errorf("目标 %s 当前不可查看：%s", t.Name, t.Problem)
		}
		return []string{t.Head}, nil
	}
	seen := map[string]bool{}
	var tips []string
	for _, t := range targets {
		if t.Head != "" && !seen[t.Head] {
			seen[t.Head] = true
			tips = append(tips, t.Head)
		}
	}
	if len(tips) == 0 {
		return nil, fmt.Errorf("没有可查看的目标：所有工作树都读不到 HEAD")
	}
	return tips, nil
}

// Find 按名称查找目标。
func Find(targets []Target, name string) (Target, error) {
	for _, t := range targets {
		if t.Name == name {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("目标 %q 不存在：只能查看该仓库的本地分支与工作树", name)
}

// Main 返回主分支目标。目标清单总是包含主分支。
func Main(targets []Target) (Target, error) {
	for _, t := range targets {
		if t.Main {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("目标清单中缺少主分支")
}
