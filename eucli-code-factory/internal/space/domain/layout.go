package domain

import (
	"fmt"
	"path/filepath"
	"strings"
)

// 开发空间根目录下各区的名称。
const (
	MarkerDir     = ".eucli-dev-space"
	ConfigFile    = "eucli-dev-space.toml"
	RegistryDir   = "registry"
	WorktreesDir  = "worktrees"
	RuntimeDir    = "runtime"
	SharedDir     = "shared"
	ManagementDir = "management"
)

// DirName 返回开发空间文件夹名：<仓库名>-dev-space。
func DirName(repo string) string { return repo + "-dev-space" }

// Cell 标识工作树与运行区中的一格：main、integration 或 <任务>/<主题>。
// 只能通过构造函数取得，零值不可用。
type Cell struct {
	parts []string
}

// MainCell 返回 main 的格子。
func MainCell() Cell { return Cell{parts: []string{"main"}} }

// IntegrationCell 返回 integration 的格子。
func IntegrationCell() Cell { return Cell{parts: []string{"integration"}} }

// TaskCell 返回分支对应的格子。分支命名规则由分支模块负责，这里只保证路径安全。
func TaskCell(task, topic string) (Cell, error) {
	for _, s := range []string{task, topic} {
		if !isSafeSegment(s) {
			return Cell{}, fmt.Errorf("格子名 %q 不是安全的路径段", s)
		}
	}
	return Cell{parts: []string{task, topic}}, nil
}

// IsMain 判断是否为 main 的格子。
func (c Cell) IsMain() bool { return len(c.parts) == 1 && c.parts[0] == "main" }

func (c Cell) String() string { return strings.Join(c.parts, "/") }

func (c Cell) mustValid() {
	if len(c.parts) == 0 {
		panic("space: 使用了未初始化的 Cell")
	}
}

func isSafeSegment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, `/\:*?"<>|`)
}

// Layout 由开发空间根目录推导各区路径。
type Layout struct {
	root string
	repo string
}

// NewLayout 以开发空间根目录与源码仓库文件夹名创建 Layout。
func NewLayout(root, repo string) Layout {
	return Layout{root: filepath.Clean(root), repo: repo}
}

func (l Layout) Root() string        { return l.root }
func (l Layout) MarkerDir() string   { return filepath.Join(l.root, MarkerDir) }
func (l Layout) ConfigPath() string  { return filepath.Join(l.root, MarkerDir, ConfigFile) }
func (l Layout) RegistryDir() string { return filepath.Join(l.root, MarkerDir, RegistryDir) }
func (l Layout) SourceRepo() string  { return filepath.Join(l.root, l.repo) }
func (l Layout) Management() string  { return filepath.Join(l.root, ManagementDir) }
func (l Layout) ManagementTasks() string {
	return filepath.Join(l.Management(), "tasks")
}
func (l Layout) ManagementArchive() string {
	return filepath.Join(l.Management(), "archive")
}
func (l Layout) TaskDir(name string) string {
	return filepath.Join(l.ManagementTasks(), name)
}
func (l Layout) ArchivedTaskDir(name string) string {
	return filepath.Join(l.ManagementArchive(), name)
}

// Worktree 返回格子对应的工作树。main 的工作树就是源码仓库。
func (l Layout) Worktree(c Cell) string {
	c.mustValid()
	if c.IsMain() {
		return l.SourceRepo()
	}
	return filepath.Join(append([]string{l.root, WorktreesDir}, c.parts...)...)
}

// RuntimeDirs 是一个格子的运行区。
type RuntimeDirs struct {
	Root       string
	Build      string
	Instance   string
	Deps       string
	QuickBuild string
	Tools      string
}

// Runtime 返回格子对应的运行区。
func (l Layout) Runtime(c Cell) RuntimeDirs {
	c.mustValid()
	root := filepath.Join(append([]string{l.root, RuntimeDir}, c.parts...)...)
	return RuntimeDirs{
		Root:       root,
		Build:      filepath.Join(root, "build"),
		Instance:   filepath.Join(root, "instance"),
		Deps:       filepath.Join(root, "deps"),
		QuickBuild: filepath.Join(root, "quick-build"),
		Tools:      filepath.Join(root, "tools"),
	}
}

// SharedDirs 是共享区。
type SharedDirs struct {
	Root        string
	Credentials string
	Deps        string
}

// Shared 返回共享区。
func (l Layout) Shared() SharedDirs {
	root := filepath.Join(l.root, SharedDir)
	return SharedDirs{
		Root:        root,
		Credentials: filepath.Join(root, "credentials"),
		Deps:        filepath.Join(root, "deps"),
	}
}
