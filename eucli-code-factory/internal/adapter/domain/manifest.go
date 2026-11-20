package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SupportedContract 是本实现支持的契约版本。
const SupportedContract = 1

// Command 是适配器命令。
type Command string

const (
	CmdDeps          Command = "deps"
	CmdBuild         Command = "build"
	CmdStart         Command = "start"
	CmdHealth        Command = "health"
	CmdStop          Command = "stop"
	CmdTest          Command = "test"
	CmdSchemaVersion Command = "schema-version"
	CmdMigrate       Command = "migrate"
)

// Commands 返回契约规定的全部命令。
func Commands() []Command {
	return []Command{CmdDeps, CmdBuild, CmdStart, CmdHealth, CmdStop, CmdTest, CmdSchemaVersion, CmdMigrate}
}

// ManifestInput 是适配器清单校验前的原始内容。
type ManifestInput struct {
	Contract      int
	AppName       string
	Ports         int
	Commands      map[string]string
	Exceptions    []ExceptionInput
	QuickBuildEnv map[string]string
}

// ExceptionInput 是一条例外校验前的原始内容。
type ExceptionInput struct {
	Path   string
	Reason string
}

// Manifest 是校验过的适配器清单。
type Manifest struct {
	AppName       string
	Ports         int
	Commands      map[Command]string
	Exceptions    []Exception
	QuickBuildEnv map[string]string
}

// ManifestError 汇总适配器清单中的全部问题。
type ManifestError struct {
	Problems []string
}

func (e *ManifestError) Error() string {
	return "适配器清单不合法：" + strings.Join(e.Problems, "；")
}

var (
	appNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	envRefPattern  = regexp.MustCompile(`\$\{([^}]*)\}`)
)

// NewManifest 校验适配器清单。契约版本不被支持时直接报错，不再检查其他内容。
func NewManifest(in ManifestInput) (Manifest, error) {
	if in.Contract != SupportedContract {
		return Manifest{}, fmt.Errorf("适配器清单的契约版本 %d 不被支持：本实现支持 %d", in.Contract, SupportedContract)
	}

	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if !appNamePattern.MatchString(in.AppName) {
		add("app.name %q 不合法：应由字母、数字、点、下划线、连字符组成，并以字母或数字开头", in.AppName)
	}
	if in.Ports < 0 {
		add("app.ports %d 不合法：不能为负", in.Ports)
	}

	commands := map[Command]string{}
	known := map[string]bool{}
	for _, c := range Commands() {
		known[string(c)] = true
		line := strings.TrimSpace(in.Commands[string(c)])
		if line == "" {
			add("commands.%s 缺失或为空", c)
			continue
		}
		commands[c] = line
	}
	for _, k := range sortedKeys(in.Commands) {
		if !known[k] {
			add("commands.%s 不是契约规定的命令", k)
		}
	}

	var exceptions []Exception
	for _, ei := range in.Exceptions {
		e, err := NewException(ei.Path, ei.Reason)
		if err != nil {
			add("%v", err)
			continue
		}
		exceptions = append(exceptions, e)
	}

	quick := map[string]string{}
	for _, k := range sortedKeys(in.QuickBuildEnv) {
		v := in.QuickBuildEnv[k]
		if !envNamePattern.MatchString(k) {
			add("quick-build.env 的变量名 %q 不合法", k)
			continue
		}
		if strings.HasPrefix(k, envPrefix) {
			add("quick-build.env 不能声明 %s 开头的变量 %s", envPrefix, k)
			continue
		}
		if reason := checkEnvValue(v); reason != "" {
			add("quick-build.env.%s：%s", k, reason)
			continue
		}
		quick[k] = v
	}

	if len(problems) > 0 {
		return Manifest{}, &ManifestError{Problems: problems}
	}
	return Manifest{
		AppName:       in.AppName,
		Ports:         in.Ports,
		Commands:      commands,
		Exceptions:    exceptions,
		QuickBuildEnv: quick,
	}, nil
}

func checkEnvValue(v string) string {
	for _, m := range envRefPattern.FindAllStringSubmatch(v, -1) {
		if !isContextVar(m[1]) {
			return fmt.Sprintf("只能引用 %s 变量，%q 不是", envPrefix, m[1])
		}
	}
	if strings.Contains(envRefPattern.ReplaceAllString(v, ""), "$") {
		return "变量引用只能写成 ${名称} 的形式"
	}
	return ""
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
