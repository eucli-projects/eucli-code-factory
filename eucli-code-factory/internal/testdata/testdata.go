// Package testdata 构造用于验证与演示的 Git 数据。
//
// 两件事分开做，各自都能单独调用：
//   - Build 造一个源仓库：主分支上有完整历史，另开若干分支各带自己的提交；
//   - ApplyDirty 在指定的工作树里造出各种未提交改动（已暂存、未暂存、未跟踪）。
//
// 分成两步是因为克隆只搬运已提交的内容：未提交改动必须在开发空间里现造。
// 只依赖 git 命令与文件系统，不 import 任何业务模块，因此测试与命令都能直接用。
package testdata

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Options 是一次构造的输入。
type Options struct {
	// Root 是输出目录；不存在时创建。
	Root string
	// Repo 是仓库目录名，默认为 miniapp。
	Repo string
	// MainBranch 是主分支名，默认为 main。
	MainBranch string
	// Author 是提交者名字，默认为「测试」。
	Author string
	// BranchCount 是额外开出的分支数，默认为 2。
	BranchCount int
}

// Result 是构造结果。
type Result struct {
	Root       string   `json:"root"`       // 数据集根目录
	Repo       string   `json:"repo"`       // 源仓库路径（检出在主分支上）
	MainBranch string   `json:"mainBranch"` // 主分支名
	Branches   []Branch `json:"branches"`   // 开出的分支（不含主分支）
	Scenario   string   `json:"scenario"`   // 使用的场景
	Head       string   `json:"head"`       // 主分支当前提交号
}

// Branch 是一条已开出的分支。
type Branch struct {
	Name  string   `json:"name"`  // 分支名，形如 001-demo/branch-1
	Head  string   `json:"head"`  // 分支当前的提交号
	Files []string `json:"files"` // 这条分支改过的文件
}

// Scenario 是一个构造场景。
type Scenario struct {
	Files         map[string]string // 初始提交里的文件
	BinaryFiles   []string          // 初始提交里的二进制文件路径
	LargeFileSize int               // 大于 0 时在初始提交里放一个该字节数的文本文件
	AdapterTOML   string            // 非空时写入 .dev-tools/adapter.toml
	MainCommits   []Commit          // 主分支上的后续提交
	// BranchCommits 是每条分支上依次做的提交；分支数多于它的长度时，多出的分支只做一次默认提交。
	BranchCommits [][]Commit
}

// Commit 是一次提交。
type Commit struct {
	Message string
	Files   map[string]string
	Remove  []string
}

// Build 按场景构造一个源仓库，结束时检出在主分支上。
func Build(opts Options, scenario string) (Result, error) {
	sc, ok := scenarios[scenario]
	if !ok {
		return Result{}, fmt.Errorf("未知场景 %q：可选 %s", scenario, strings.Join(ScenarioNames(), "、"))
	}
	if opts.Root == "" {
		return Result{}, fmt.Errorf("必须指定输出目录")
	}
	opts = withDefaults(opts)

	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return Result{}, fmt.Errorf("解析输出目录失败：%w", err)
	}
	repo := filepath.Join(root, opts.Repo)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		return Result{}, fmt.Errorf("创建仓库目录失败：%w", err)
	}

	g := &git{dir: repo, author: opts.Author}
	if err := g.seed(sc, opts); err != nil {
		return Result{}, err
	}
	for _, commit := range sc.MainCommits {
		if err := g.commit(commit); err != nil {
			return Result{}, err
		}
	}

	result := Result{Root: root, Repo: repo, MainBranch: opts.MainBranch, Scenario: scenario}
	for i := 1; i <= opts.BranchCount; i++ {
		branch, err := g.openBranch(sc, opts, i)
		if err != nil {
			return Result{}, err
		}
		result.Branches = append(result.Branches, branch)
	}
	// 收尾必须回到主分支：源仓库停在哪条分支上，CF 就把哪条当作开发空间的主分支。
	if err := g.run("checkout", "-q", opts.MainBranch); err != nil {
		return Result{}, err
	}
	result.Head, err = g.output("rev-parse", "HEAD")
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// withDefaults 补齐可选参数。
func withDefaults(opts Options) Options {
	if opts.Repo == "" {
		opts.Repo = "miniapp"
	}
	if opts.MainBranch == "" {
		opts.MainBranch = "main"
	}
	if opts.Author == "" {
		opts.Author = "测试"
	}
	if opts.BranchCount <= 0 {
		opts.BranchCount = 2
	}
	return opts
}

// git 在一个仓库或工作树里执行 git 命令。
type git struct {
	dir    string
	author string
}

func (g *git) env() []string {
	return append(os.Environ(),
		"GIT_AUTHOR_NAME="+g.author, "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME="+g.author, "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1",
	)
}

func (g *git) run(args ...string) error {
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = g.dir
	cmd.Env = g.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

func (g *git) output(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = g.dir
	cmd.Env = g.env()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s 失败：%w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// seed 初始化仓库并写入初始提交。
func (g *git) seed(sc Scenario, opts Options) error {
	if err := g.run("init", "-q", "-b", opts.MainBranch); err != nil {
		return err
	}
	files := map[string]string{}
	for path, content := range sc.Files {
		files[path] = content
	}
	if _, ok := files["README.md"]; !ok {
		files["README.md"] = "# 测试数据\n\n由 testdata 模块构造，用于验证与演示。\n"
	}
	if _, ok := files[".gitignore"]; !ok {
		files[".gitignore"] = DefaultGitignore
	}
	if sc.AdapterTOML != "" {
		files[".dev-tools/adapter.toml"] = sc.AdapterTOML
	}
	if sc.LargeFileSize > 0 {
		files["docs/large.txt"] = LargeText(sc.LargeFileSize)
	}
	for path, content := range files {
		if err := g.writeFile(path, content); err != nil {
			return err
		}
	}
	for _, path := range sc.BinaryFiles {
		if err := g.writeBinary(path); err != nil {
			return err
		}
	}
	return g.commit(Commit{Message: "初始提交"})
}

// LargeText 生成足够大的文本：用来验证超过上限的文件不读内容、不计行数。
func LargeText(size int) string {
	const line = "这一行用于撑大文件体积，用来验证大文件不被读取内容。\n"
	return strings.Repeat(line, size/len(line)+1)
}

// commit 写入或删除文件后提交一次。
func (g *git) commit(c Commit) error {
	for path, content := range c.Files {
		if err := g.writeFile(path, content); err != nil {
			return err
		}
	}
	for _, path := range c.Remove {
		full := filepath.Join(g.dir, filepath.FromSlash(path))
		if err := os.Remove(full); err != nil {
			return fmt.Errorf("删除 %s 失败：%w", path, err)
		}
	}
	if err := g.run("add", "-A"); err != nil {
		return err
	}
	return g.run("commit", "-q", "--allow-empty", "-m", c.Message)
}

func (g *git) writeFile(path, content string) error {
	full := filepath.Join(g.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("创建 %s 的目录失败：%w", path, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

// writeBinary 写一个含 NUL 的文件：git 会把它当二进制，差异统计里不计行数。
func (g *git) writeBinary(path string) error {
	full := filepath.Join(g.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("创建 %s 的目录失败：%w", path, err)
	}
	data := []byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02, 0x03, 0x00}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

// openBranch 从主分支开一条分支，做该分支自己的提交，然后回到主分支。
func (g *git) openBranch(sc Scenario, opts Options, index int) (Branch, error) {
	name := fmt.Sprintf("%03d-demo/branch-%d", index, index)
	if err := g.run("checkout", "-q", "-b", name, opts.MainBranch); err != nil {
		return Branch{}, err
	}
	commits := []Commit{{Message: "新增分支说明文件", Files: map[string]string{
		fmt.Sprintf("branches/branch-%d.txt", index): fmt.Sprintf("分支 %s 的说明文件\n", name),
	}}}
	if index <= len(sc.BranchCommits) {
		commits = sc.BranchCommits[index-1]
	}
	var files []string
	for _, commit := range commits {
		if err := g.commit(commit); err != nil {
			return Branch{}, err
		}
		for path := range commit.Files {
			files = append(files, path)
		}
	}
	head, err := g.output("rev-parse", "HEAD")
	if err != nil {
		return Branch{}, err
	}
	if err := g.run("checkout", "-q", opts.MainBranch); err != nil {
		return Branch{}, err
	}
	return Branch{Name: name, Head: head, Files: files}, nil
}

// DefaultGitignore 覆盖构造中会产生的本地文件。
const DefaultGitignore = `.env.local
*.local.json
data/
`
