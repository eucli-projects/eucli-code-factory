// Package domain 定义仓库适配器契约：开分支时由 CF 在新工作树中执行的文件改写。
package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// SupportedContract 是本实现支持的契约版本。
const SupportedContract = 4

// ManifestPath 是适配器清单相对工作树根的位置。
const ManifestPath = ".dev-tools/adapter.toml"

// RenderInput 是一条“由模板生成文件”的原始声明。
type RenderInput struct {
	Template string
	Target   string
}

// ReplaceInput 是一条“在已有文件中替换一处”的原始声明。
type ReplaceInput struct {
	File  string
	Match string
	Value string
}

// ManifestInput 是适配器清单校验前的原始内容。
type ManifestInput struct {
	Contract int
	Render   []RenderInput
	Replace  []ReplaceInput
}

// Render 是校验过的生成声明：读取被跟踪的模板 Template，替换变量后写到 Target。
type Render struct {
	Template string
	Target   string
}

// Replace 是校验过的替换声明：File 中恰好一处匹配 Match 的文本，替换为 Value 渲染后的结果。
type Replace struct {
	File  string
	Match *regexp.Regexp
	Value Template
}

// Manifest 是校验过的适配器清单。零值表示仓库没有适配器，开分支时不做任何改写。
type Manifest struct {
	Renders  []Render
	Replaces []Replace
}

// ManifestError 汇总适配器清单中的全部问题。
type ManifestError struct {
	Problems []string
}

func (e *ManifestError) Error() string {
	return "适配器清单不合法：" + strings.Join(e.Problems, "；")
}

// CheckContract 校验契约版本。契约版本不被支持时，清单的其余内容没有意义，应直接报错。
func CheckContract(contract int) error {
	switch {
	case contract == SupportedContract:
		return nil
	case contract > 0 && contract < SupportedContract:
		return fmt.Errorf("适配器清单的契约版本 %d 已不再支持：请按契约 %d 重写 %s（只声明开分支时的文件改写）",
			contract, SupportedContract, ManifestPath)
	default:
		return fmt.Errorf("适配器清单的契约版本 %d 不被支持：本实现支持 %d", contract, SupportedContract)
	}
}

// NewManifest 校验适配器清单。契约版本不被支持时直接报错，不再检查其他内容。
func NewManifest(in ManifestInput) (Manifest, error) {
	if err := CheckContract(in.Contract); err != nil {
		return Manifest{}, err
	}
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	written := map[string]string{}
	claim := func(path, by string) {
		if prev, ok := written[path]; ok {
			add("%s 与 %s 写入同一个文件 %s", by, prev, path)
			return
		}
		written[path] = by
	}

	var m Manifest
	for i, r := range in.Render {
		where := fmt.Sprintf("render[%d]", i)
		template, terr := checkPath(r.Template)
		target, gerr := checkPath(r.Target)
		if terr != nil {
			add("%s.template %v", where, terr)
		}
		if gerr != nil {
			add("%s.target %v", where, gerr)
		}
		if terr != nil || gerr != nil {
			continue
		}
		if template == target {
			add("%s 的 template 与 target 不能是同一个文件", where)
			continue
		}
		claim(target, where)
		m.Renders = append(m.Renders, Render{Template: template, Target: target})
	}
	for i, r := range in.Replace {
		where := fmt.Sprintf("replace[%d]", i)
		file, err := checkPath(r.File)
		if err != nil {
			add("%s.file %v", where, err)
			continue
		}
		if r.Match == "" {
			add("%s.match 不能为空", where)
			continue
		}
		re, err := regexp.Compile(r.Match)
		if err != nil {
			add("%s.match 不是合法的正则表达式：%v", where, err)
			continue
		}
		value, err := ParseTemplate(r.Value)
		if err != nil {
			add("%s.value %v", where, err)
			continue
		}
		claim(file, where)
		m.Replaces = append(m.Replaces, Replace{File: file, Match: re, Value: value})
	}

	if len(problems) > 0 {
		return Manifest{}, &ManifestError{Problems: problems}
	}
	return m, nil
}

// Sources 返回执行清单需要读取的文件：模板与被替换的文件，按声明顺序且不重复。
func (m Manifest) Sources() []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, r := range m.Renders {
		add(r.Template)
	}
	for _, r := range m.Replaces {
		add(r.File)
	}
	return out
}

// checkPath 校验清单中的路径：相对工作树根、以 / 分隔、不含空段与 . ..，不能指向 .git。
func checkPath(p string) (string, error) {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || strings.Contains(p, ":") {
		return "", fmt.Errorf("%q 不合法：应为相对工作树根、以 / 分隔的路径", p)
	}
	segs := strings.Split(p, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%q 不合法：含有空段、. 或 ..", p)
		}
	}
	if strings.EqualFold(segs[0], ".git") {
		return "", fmt.Errorf("%q 不合法：不能指向 .git", p)
	}
	return p, nil
}
