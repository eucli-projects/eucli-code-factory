// Package repoadapter 调用源码仓库的适配器：读取适配器清单，按契约执行命令并解读结果。
package repoadapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	"eucli-code-factory/internal/infra/process"
	"eucli-code-factory/internal/infra/tomlfile"
)

// ManifestPath 是适配器清单相对工作树根的位置。
var ManifestPath = filepath.Join(".dev-tools", "adapter.toml")

// Runner 读取适配器清单并执行适配器命令。
type Runner struct{}

type manifestTOML struct {
	Contract int `toml:"contract"`
	App      struct {
		Name  string `toml:"name"`
		Ports int    `toml:"ports"`
	} `toml:"app"`
	Commands   map[string]string `toml:"commands"`
	Exceptions []struct {
		Path   string `toml:"path"`
		Reason string `toml:"reason"`
	} `toml:"exceptions"`
	QuickBuild struct {
		Env map[string]string `toml:"env"`
	} `toml:"quick-build"`
}

// LoadManifest 读取并校验工作树中的适配器清单。
func (Runner) LoadManifest(worktree string) (adapter.Manifest, error) {
	path := filepath.Join(worktree, ManifestPath)
	var t manifestTOML
	if err := tomlfile.Read(path, &t); err != nil {
		return adapter.Manifest{}, err
	}
	in := adapter.ManifestInput{
		Contract:      t.Contract,
		AppName:       t.App.Name,
		Ports:         t.App.Ports,
		Commands:      t.Commands,
		QuickBuildEnv: t.QuickBuild.Env,
	}
	for _, e := range t.Exceptions {
		in.Exceptions = append(in.Exceptions, adapter.ExceptionInput{Path: e.Path, Reason: e.Reason})
	}
	m, err := adapter.NewManifest(in)
	if err != nil {
		return adapter.Manifest{}, fmt.Errorf("%s：%w", path, err)
	}
	return m, nil
}

// Run 在工作树中执行一条适配器命令，按契约解读结果。命令的标准错误写入 logPath。
func (Runner) Run(ctx context.Context, m adapter.Manifest, cmd adapter.Command, c adapter.Context,
	timeout time.Duration, logPath string) (adapter.Outcome, error) {
	line, ok := m.Commands[cmd]
	if !ok {
		return adapter.Outcome{}, fmt.Errorf("适配器清单中没有命令 %s", cmd)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return adapter.Outcome{}, fmt.Errorf("创建日志目录失败：%w", err)
	}
	log, err := os.Create(logPath)
	if err != nil {
		return adapter.Outcome{}, fmt.Errorf("创建日志 %s 失败：%w", logPath, err)
	}
	defer log.Close()

	res, err := process.Run(ctx, process.Spec{
		Shell:   line,
		Dir:     c.Worktree,
		Env:     m.Env(c),
		Timeout: timeout,
		Stderr:  log,
	})
	if err != nil {
		return adapter.Outcome{}, fmt.Errorf("适配器命令 %s：%w（日志：%s）", cmd, err, logPath)
	}
	out, err := adapter.Interpret(cmd, res.ExitCode, res.Stdout)
	if err != nil {
		return adapter.Outcome{}, fmt.Errorf("%w（日志：%s）", err, logPath)
	}
	return out, nil
}
