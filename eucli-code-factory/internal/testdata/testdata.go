// Package testdata 构造用于验证与演示的 Git 仓库数据。
//
// 同一份能力供两处使用：端到端测试拿它建仓库，手工验收拿命令行直接生成一份数据集。
// 它只依赖 git 命令与文件系统，不依赖 CF 的任何业务模块，因此两边都能直接用。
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
	Repo       string   `json:"repo"`       // 源码仓库路径（检出在主分支上，带三态改动）
	MainBranch string   `json:"mainBranch"` // 主分支名
	Branches   []Branch `json:"branches"`   // 开出的分支（不含主分支）
	Scenario   string   `json:"scenario"`   // 使用的场景
	Head       string   `json:"head"`       // 当前检出的提交号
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
}

// Commit 是一次提交。
type Commit struct {
	Message string
	Files   map[string]string
	Remove  []string
}

// Build 按场景构造一份数据集，并让指定的分支带着未提交改动。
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
		branch, err := g.openBranch(opts, i)
		if err != nil {
			return Result{}, err
		}
		result.Branches = append(result.Branches, branch)
	}
	if err := g.finish(result.Branches, opts); err != nil {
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

// git 在一个仓库里执行 git 命令。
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
		files[".gitignore"] = defaultGitignore
	}
	if sc.AdapterTOML != "" {
		files[".dev-tools/adapter.toml"] = sc.AdapterTOML
	}
	if sc.LargeFileSize > 0 {
		files["docs/large.txt"] = largeText(sc.LargeFileSize)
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

// largeText 生成足够大的文本：用来验证超过上限的文件不读内容、不计行数。
func largeText(size int) string {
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
		if err := os.Remove(filepath.Join(g.dir, filepath.FromSlash(path))); err != nil {
			return fmt.Errorf("删除 %s 失败：%w", path, err)
		}
	}
	if err := g.run("add", "-A"); err != nil {
		return err
	}
	return g.run("commit", "-q", "-m", c.Message)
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

// openBranch 从主分支开一条分支并提交一次改动，随后把工作区恢复干净：
// 留着改动会挡住下一条分支的 checkout，未提交改动统一由 finish 造在指定分支上。
func (g *git) openBranch(opts Options, index int) (Branch, error) {
	name := fmt.Sprintf("%03d-demo/branch-%d", index, index)
	if err := g.run("checkout", "-q", "-b", name, opts.MainBranch); err != nil {
		return Branch{}, err
	}
	path := fmt.Sprintf("branches/branch-%d.txt", index)
	if err := g.writeFile(path, fmt.Sprintf("分支 %s 的说明文件\n", name)); err != nil {
		return Branch{}, err
	}
	if err := g.commit(Commit{Message: "新增分支说明文件"}); err != nil {
		return Branch{}, err
	}
	head, err := g.output("rev-parse", "HEAD")
	if err != nil {
		return Branch{}, err
	}
	return Branch{Name: name, Head: head, Files: []string{path}}, nil
}

// finish 让仓库以主分支结束，并在主分支的工作区里造出三态改动：已暂存、未暂存、未跟踪。
//
// 必须切回主分支：源码仓库停在哪条分支上，CF 就把它当作哪条分支的检出，
// 留在最后一条开出的分支上会让开发空间的「主分支」变成那条分支。
// 三态改动放在主分支上也是实际开发中最常见的情形。
func (g *git) finish(_ []Branch, opts Options) error {
	if err := g.run("checkout", "-q", opts.MainBranch); err != nil {
		return err
	}
	staged := "docs/staged-and-modified.txt"
	if err := g.writeFile(staged, "第一行（已暂存）\n"); err != nil {
		return err
	}
	if err := g.run("add", staged); err != nil {
		return err
	}
	// 暂存之后再追加一行：这一行落在未暂存一侧。
	if err := g.writeFile(staged, "第一行（已暂存）\n第二行（未暂存）\n"); err != nil {
		return err
	}
	// 只暂存、不再改动的文件，用来区分「已暂存」与「暂存后又改」。
	if err := g.writeFile("docs/staged-only.txt", "只暂存，不再改动\n"); err != nil {
		return err
	}
	if err := g.run("add", "docs/staged-only.txt"); err != nil {
		return err
	}
	// 只改不暂存的文件。
	if err := g.writeFile("README.md", "# 测试数据\n\n这个文件在主分支上被改动但未暂存。\n"); err != nil {
		return err
	}
	// 未跟踪文件。
	return g.writeFile("docs/untracked.txt", "未跟踪的文件\n")
}

// defaultGitignore 覆盖构造中会产生的本地文件。
const defaultGitignore = `.env.local
*.local.json
data/
`
