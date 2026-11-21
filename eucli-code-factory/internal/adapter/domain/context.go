package domain

import (
	"sort"
	"strconv"

	space "eucli-code-factory/internal/space/domain"
)

const envPrefix = "EUCLI_CF_"

// 注入给适配器命令的环境变量名。
const (
	EnvContract       = "EUCLI_CF_CONTRACT"
	EnvWorktree       = "EUCLI_CF_WORKTREE"
	EnvRuntime        = "EUCLI_CF_RUNTIME"
	EnvBuildDir       = "EUCLI_CF_BUILD_DIR"
	EnvDataRoot       = "EUCLI_CF_DATA_ROOT"
	EnvToolsDir       = "EUCLI_CF_TOOLS_DIR"
	EnvQuickBuildDir  = "EUCLI_CF_QUICK_BUILD_DIR"
	EnvDepsDir        = "EUCLI_CF_DEPS_DIR"
	EnvDepsStore      = "EUCLI_CF_DEPS_STORE"
	EnvInstanceSuffix = "EUCLI_CF_INSTANCE_SUFFIX"
	EnvPortBase       = "EUCLI_CF_PORT_BASE"
	EnvPortCount      = "EUCLI_CF_PORT_COUNT"
)

var contextVars = map[string]bool{
	EnvContract: true, EnvWorktree: true, EnvRuntime: true, EnvBuildDir: true,
	EnvDataRoot: true, EnvToolsDir: true, EnvQuickBuildDir: true, EnvDepsDir: true,
	EnvDepsStore: true, EnvInstanceSuffix: true, EnvPortBase: true, EnvPortCount: true,
}

func isContextVar(name string) bool { return contextVars[name] }

// Context 是调用适配器命令时注入的全部信息，以及推导它们所用的运行区与共享区。
type Context struct {
	Worktree  string
	Runtime   space.RuntimeDirs
	Shared    space.SharedDirs
	Suffix    string
	PortBase  int
	PortCount int
}

// Vars 返回注入的环境变量。
func (c Context) Vars() map[string]string {
	return map[string]string{
		EnvContract:       strconv.Itoa(SupportedContract),
		EnvWorktree:       c.Worktree,
		EnvRuntime:        c.Runtime.Root,
		EnvBuildDir:       c.Runtime.Build,
		EnvDataRoot:       c.Runtime.Instance,
		EnvToolsDir:       c.Runtime.Tools,
		EnvQuickBuildDir:  c.Runtime.QuickBuild,
		EnvDepsDir:        c.Runtime.Deps,
		EnvDepsStore:      c.Shared.Deps,
		EnvInstanceSuffix: c.Suffix,
		EnvPortBase:       strconv.Itoa(c.PortBase),
		EnvPortCount:      strconv.Itoa(c.PortCount),
	}
}

// Env 以 KEY=VALUE 形式返回注入的环境变量，按名称排列。
func (c Context) Env() []string {
	return toEnv(c.Vars())
}

// Vars 返回结合清单契约版本后的注入变量。
func (m Manifest) Vars(c Context) map[string]string {
	vars := c.Vars()
	if m.Contract > 0 {
		vars[EnvContract] = strconv.Itoa(m.Contract)
	}
	return vars
}

// Env 返回执行适配器命令时注入的环境变量，EUCLI_CF_CONTRACT 为清单声明的契约版本。
func (m Manifest) Env(c Context) []string {
	return toEnv(m.Vars(c))
}

// ExecEnv 返回快速构建等本地命令使用的环境变量：注入变量，加上清单 [quick-build.env] 中声明并展开后的变量。
func (m Manifest) ExecEnv(c Context) []string {
	vars := m.Vars(c)
	all := map[string]string{}
	for k, v := range vars {
		all[k] = v
	}
	for k, v := range m.QuickBuildEnv {
		all[k] = envRefPattern.ReplaceAllStringFunc(v, func(ref string) string {
			return vars[ref[2:len(ref)-1]]
		})
	}
	return toEnv(all)
}

func toEnv(vars map[string]string) []string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	env := make([]string, len(keys))
	for i, k := range keys {
		env[i] = k + "=" + vars[k]
	}
	return env
}
