package domain

import (
	"fmt"
	"sort"
	"strings"
)

// Write 是一次文件写入：Path 相对工作树根、以 / 分隔。
type Write struct {
	Path    string
	Content []byte
}

// Plan 是对一组文件内容预检通过的改写计划：所有模板都存在且变量合法，所有替换都恰好命中一处。
type Plan struct {
	steps []step
	ports []string
}

type step struct {
	path     string
	template Template // 生成：整个文件由模板渲染
	replace  *replaceStep
}

type replaceStep struct {
	before, after []byte
	value         Template
}

// PlanError 汇总预检发现的全部问题。
type PlanError struct {
	Problems []string
}

func (e *PlanError) Error() string {
	return "适配器预检未通过：" + strings.Join(e.Problems, "；")
}

// Prepare 按清单对文件内容做预检并生成改写计划。files 是 Sources() 中各文件的内容，缺少的键表示文件不存在。
func Prepare(m Manifest, files map[string][]byte) (Plan, error) {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	var p Plan
	ports := map[string]bool{}
	for _, r := range m.Renders {
		content, ok := files[r.Template]
		if !ok {
			add("模板 %s 不存在", r.Template)
			continue
		}
		t, err := ParseTemplate(string(content))
		if err != nil {
			add("模板 %s %v", r.Template, err)
			continue
		}
		for _, n := range t.Ports() {
			ports[n] = true
		}
		p.steps = append(p.steps, step{path: r.Target, template: t})
	}
	for _, r := range m.Replaces {
		content, ok := files[r.File]
		if !ok {
			add("要替换的文件 %s 不存在", r.File)
			continue
		}
		hits := r.Match.FindAllIndex(content, 2)
		if len(hits) != 1 {
			add("%s 中匹配 %q 的位置应恰好一处，实际 %s", r.File, r.Match.String(), countText(len(hits)))
			continue
		}
		for _, n := range r.Value.Ports() {
			ports[n] = true
		}
		start, end := hits[0][0], hits[0][1]
		p.steps = append(p.steps, step{path: r.File, replace: &replaceStep{
			before: content[:start], after: content[end:], value: r.Value,
		}})
	}
	if len(problems) > 0 {
		return Plan{}, &PlanError{Problems: problems}
	}
	for n := range ports {
		p.ports = append(p.ports, n)
	}
	sort.Strings(p.ports)
	return p, nil
}

func countText(n int) string {
	if n >= 2 {
		return "不止一处"
	}
	return "零处"
}

// PortNames 返回计划引用的全部端口名，按名称排列。
func (p Plan) PortNames() []string { return append([]string(nil), p.ports...) }

// Render 用变量值渲染出全部写入。
func (p Plan) Render(v Vars) ([]Write, error) {
	out := make([]Write, 0, len(p.steps))
	for _, s := range p.steps {
		if s.replace == nil {
			text, err := s.template.Render(v)
			if err != nil {
				return nil, fmt.Errorf("渲染 %s 失败：%w", s.path, err)
			}
			out = append(out, Write{Path: s.path, Content: []byte(text)})
			continue
		}
		value, err := s.replace.value.Render(v)
		if err != nil {
			return nil, fmt.Errorf("渲染 %s 失败：%w", s.path, err)
		}
		content := make([]byte, 0, len(s.replace.before)+len(value)+len(s.replace.after))
		content = append(content, s.replace.before...)
		content = append(content, value...)
		content = append(content, s.replace.after...)
		out = append(out, Write{Path: s.path, Content: content})
	}
	return out, nil
}
