package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// Config 是开发空间配置，对应 eucli-dev-space.toml。
type Config struct {
	ID         ID
	Repo       string // 源码仓库文件夹名
	MainBranch string // 主分支的实际名称
}

// NewConfig 创建配置并校验。
func NewConfig(id ID, repo, mainBranch string) (Config, error) {
	c := Config{ID: id, Repo: repo, MainBranch: mainBranch}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// FieldError 指出一个不合法的配置项，Field 使用配置文件中的键名。
type FieldError struct {
	Field  string
	Reason string
}

func (e FieldError) Error() string { return e.Field + "：" + e.Reason }

// ConfigError 汇总配置中全部不合法的配置项。
type ConfigError struct {
	Fields []FieldError
}

func (e *ConfigError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Error()
	}
	return "开发空间配置不合法：" + strings.Join(parts, "；")
}

// Validate 校验全部配置项，一次报告所有问题。
func (c Config) Validate() error {
	var fields []FieldError
	add := func(field, reason string) {
		fields = append(fields, FieldError{Field: field, Reason: reason})
	}

	if _, err := ParseID(string(c.ID)); err != nil {
		add("id", "应为 16 位小写十六进制")
	}
	if reason := checkRepoName(c.Repo); reason != "" {
		add("repo", reason)
	}
	if strings.TrimSpace(c.MainBranch) == "" || strings.ContainsAny(c.MainBranch, " \t\r\n") {
		add("main-branch", "不能为空，也不能包含空白字符")
	}

	if len(fields) > 0 {
		return &ConfigError{Fields: fields}
	}
	return nil
}

var repoNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// reservedNames 是开发空间根目录下各区已占用的名称，源码仓库不能与它们同名。
var reservedNames = []string{WorktreesDir, ManagementDir}

func checkRepoName(name string) string {
	if !repoNamePattern.MatchString(name) {
		return "应由字母、数字、点、下划线、连字符组成，并以字母或数字开头"
	}
	if strings.HasSuffix(name, ".") {
		return "不能以点结尾"
	}
	for _, r := range reservedNames {
		if strings.EqualFold(name, r) {
			return fmt.Sprintf("与开发空间的 %s 区同名", r)
		}
	}
	return ""
}
