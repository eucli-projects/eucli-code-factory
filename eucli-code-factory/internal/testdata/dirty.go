package testdata

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DirtyOptions 是造未提交改动的输入。
type DirtyOptions struct {
	// Worktree 是要造改动的工作树路径（开发空间里的某条分支）。
	Worktree string
	// Author 是提交者名字，默认为「测试」。
	Author string
}

// DirtySummary 是造出来的未提交改动清单，用来核对界面显示。
type DirtySummary struct {
	Staged   []string `json:"staged"`   // 已暂存一侧应出现的文件
	Unstaged []string `json:"unstaged"` // 未暂存一侧应出现的文件（含未跟踪）
}

// ApplyDirty 在给定工作树里造出各类未提交改动，覆盖 git 能出现的全部状态：
//
//	已暂存一侧：新增、修改、删除、二进制
//	未暂存一侧：新增（未跟踪）、修改、删除、暂存后又改
//
// 不制造冲突：冲突会让后续所有操作都被挡住，需要时用 conflict 场景单独看。
func ApplyDirty(opts DirtyOptions) (DirtySummary, error) {
	if opts.Worktree == "" {
		return DirtySummary{}, fmt.Errorf("必须指定工作树")
	}
	if opts.Author == "" {
		opts.Author = "测试"
	}
	g := &git{dir: opts.Worktree, author: opts.Author}
	if _, err := os.Stat(filepath.Join(opts.Worktree, ".git")); err != nil {
		return DirtySummary{}, fmt.Errorf("%s 不是 git 工作树：%w", opts.Worktree, err)
	}
	// 先让 git 把索引与工作区的状态刷两遍：刚检出的工作树在第一次扫描时
	// 会因为换行转换尚未落定而把整棵树都报成已修改，那些不是这个函数造的改动。
	// 第一遍顺带把结果写回索引，第二遍才是稳定值。
	for i := 0; i < 2; i++ {
		if err := g.run("status", "--porcelain"); err != nil {
			return DirtySummary{}, err
		}
	}

	// 先准备一批已提交的文件，后面才能演示「修改」与「删除」。
	base := map[string]string{
		"dirty/modify-staged.txt":    "这一行会被暂存\n",
		"dirty/modify-unstaged.txt":  "这一行不会暂存\n",
		"dirty/delete-staged.txt":    "这个文件会被暂存删除\n",
		"dirty/delete-unstaged.txt":  "这个文件会改一半\n",
		"dirty/staged-then-edit.txt": "初始内容\n",
	}
	for path, content := range base {
		if err := g.writeFile(path, content); err != nil {
			return DirtySummary{}, err
		}
	}
	if err := g.writeBinary("dirty/binary-new.bin"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("add", "dirty"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("commit", "-q", "-m", "准备未提交改动用的基线文件"); err != nil {
		return DirtySummary{}, err
	}

	summary := DirtySummary{}

	// 已暂存：修改
	if err := g.writeFile("dirty/modify-staged.txt", "这一行会被暂存\n新增的第二行\n"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("add", "dirty/modify-staged.txt"); err != nil {
		return DirtySummary{}, err
	}
	summary.Staged = append(summary.Staged, "dirty/modify-staged.txt")

	// 已暂存：新增
	if err := g.writeFile("dirty/added-staged.txt", "全新的文件，已暂存\n"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("add", "dirty/added-staged.txt"); err != nil {
		return DirtySummary{}, err
	}
	summary.Staged = append(summary.Staged, "dirty/added-staged.txt")

	// 已暂存：删除
	if err := g.run("rm", "-q", "--cached", "dirty/delete-staged.txt"); err != nil {
		return DirtySummary{}, err
	}
	if err := os.Remove(filepath.Join(opts.Worktree, "dirty", "delete-staged.txt")); err != nil {
		return DirtySummary{}, err
	}
	summary.Staged = append(summary.Staged, "dirty/delete-staged.txt")

	// 已暂存：二进制新增
	if err := g.writeBinary("dirty/binary-staged.bin"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("add", "dirty/binary-staged.bin"); err != nil {
		return DirtySummary{}, err
	}
	summary.Staged = append(summary.Staged, "dirty/binary-staged.bin")

	// 暂存后又改：文件会同时出现在两侧
	if err := g.writeFile("dirty/staged-then-edit.txt", "初始内容\n暂存的部分\n"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.run("add", "dirty/staged-then-edit.txt"); err != nil {
		return DirtySummary{}, err
	}
	if err := g.writeFile("dirty/staged-then-edit.txt", "初始内容\n暂存的部分\n暂存之后又改的部分\n"); err != nil {
		return DirtySummary{}, err
	}
	summary.Staged = append(summary.Staged, "dirty/staged-then-edit.txt")
	summary.Unstaged = append(summary.Unstaged, "dirty/staged-then-edit.txt")

	// 未暂存：修改
	if err := g.writeFile("dirty/modify-unstaged.txt", "这一行不会暂存\n又加了一行\n"); err != nil {
		return DirtySummary{}, err
	}
	summary.Unstaged = append(summary.Unstaged, "dirty/modify-unstaged.txt")

	// 未暂存：删除
	if err := os.Remove(filepath.Join(opts.Worktree, "dirty", "delete-unstaged.txt")); err != nil {
		return DirtySummary{}, err
	}
	summary.Unstaged = append(summary.Unstaged, "dirty/delete-unstaged.txt")

	// 未跟踪：普通文件与整个目录
	if err := g.writeFile("dirty/untracked.txt", "未跟踪的文件\n"); err != nil {
		return DirtySummary{}, err
	}
	summary.Unstaged = append(summary.Unstaged, "dirty/untracked.txt")
	for i := 1; i <= 3; i++ {
		path := fmt.Sprintf("dirty/untracked-dir/file-%d.txt", i)
		if err := g.writeFile(path, fmt.Sprintf("未跟踪目录里的第 %d 个文件\n", i)); err != nil {
			return DirtySummary{}, err
		}
		summary.Unstaged = append(summary.Unstaged, path)
	}

	return summary, nil
}

// VerifyDirty 用 git 本身核对工作树里的改动，与 ApplyDirty 的预期逐项比对。
// 它的存在是为了让「造出来的状态」不依赖构造方自己的说法。
func VerifyDirty(worktree string) (DirtySummary, error) {
	g := &git{dir: worktree}
	out, err := g.output("status", "--porcelain=v1", "-uall")
	if err != nil {
		return DirtySummary{}, err
	}
	summary := DirtySummary{}
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 4 {
			continue
		}
		index, work := line[0], line[1]
		path := line[3:]
		if index == '?' && work == '?' {
			summary.Unstaged = append(summary.Unstaged, path)
			continue
		}
		if index != ' ' && index != '?' {
			summary.Staged = append(summary.Staged, path)
		}
		if work != ' ' {
			summary.Unstaged = append(summary.Unstaged, path)
		}
	}
	return summary, nil
}
