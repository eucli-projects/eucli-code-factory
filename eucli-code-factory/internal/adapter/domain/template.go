package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// 模板变量。
const (
	VarBranch   = "branch"
	VarInstance = "instance"
	varPortPref = "port."
)

var (
	refPattern      = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	portNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// Vars 是渲染模板所用的变量值。
type Vars struct {
	Branch   string
	Instance string
	Ports    map[string]int // 端口名 → 端口
}

// Template 是解析过的文本模板：{{branch}}、{{instance}}、{{port.<名字>}} 会被替换，其余文本原样保留。
type Template struct {
	text  string
	ports []string
}

// ParseTemplate 解析模板：出现无法识别的 {{...}} 时报错，防止拼错的变量被原样写出。
func ParseTemplate(text string) (Template, error) {
	seen := map[string]bool{}
	var ports []string
	var bad []string
	for _, m := range refPattern.FindAllStringSubmatch(text, -1) {
		name := strings.TrimSpace(m[1])
		switch {
		case name == VarBranch || name == VarInstance:
		case strings.HasPrefix(name, varPortPref) && portNamePattern.MatchString(name[len(varPortPref):]):
			p := name[len(varPortPref):]
			if !seen[p] {
				seen[p] = true
				ports = append(ports, p)
			}
		default:
			bad = append(bad, m[0])
		}
	}
	if len(bad) > 0 {
		return Template{}, fmt.Errorf("含有无法识别的变量 %s：可用 {{branch}}、{{instance}}、{{port.<名字>}}（名字由小写字母、数字、连字符组成，以字母开头）",
			strings.Join(bad, "、"))
	}
	sort.Strings(ports)
	return Template{text: text, ports: ports}, nil
}

// Ports 返回模板引用的端口名，按名称排列。
func (t Template) Ports() []string { return append([]string(nil), t.ports...) }

// Render 用变量值渲染模板。引用的端口没有值时报错。
func (t Template) Render(v Vars) (string, error) {
	for _, p := range t.ports {
		if _, ok := v.Ports[p]; !ok {
			return "", fmt.Errorf("端口 %s 没有分配值", p)
		}
	}
	return refPattern.ReplaceAllStringFunc(t.text, func(ref string) string {
		name := strings.TrimSpace(ref[2 : len(ref)-2])
		switch name {
		case VarBranch:
			return v.Branch
		case VarInstance:
			return v.Instance
		default:
			return strconv.Itoa(v.Ports[name[len(varPortPref):]])
		}
	}), nil
}
