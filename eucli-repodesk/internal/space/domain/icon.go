package domain

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// MaxIconSVGBytes 限制单个自定义 SVG 图标的最大字节数，防止超大内容拖垮列表传输。
const MaxIconSVGBytes = 64 * 1024

const svgNamespace = "http://www.w3.org/2000/svg"

var forbiddenSVGElements = map[string]struct{}{
	"script":        {},
	"foreignobject": {},
	"iframe":        {},
	"object":        {},
	"embed":         {},
	"applet":        {},
	"audio":         {},
	"video":         {},
	"base":          {},
	"meta":          {},
	"link":          {},
}

var (
	svgOpenTagPattern = regexp.MustCompile(`(?i)<svg\b`)
	cssURLPattern     = regexp.MustCompile(`(?i)url\(\s*['"]?([^)'"\s]+)`)
)

// NormalizeIconSVG 严格校验自定义 SVG 图标的 XML 结构与安全边界；
// 若根 <svg> 缺少 xmlns 命名空间，自动补齐标准 SVG 命名空间以保证 <img> 数据 URI 渲染一致。
func NormalizeIconSVG(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("图标 SVG 不能为空；如需恢复默认图标请使用清除操作")
	}
	if len(trimmed) > MaxIconSVGBytes {
		return "", fmt.Errorf("图标 SVG 体积过大（%d 字节，上限 %d 字节）", len(trimmed), MaxIconSVGBytes)
	}

	hasXMLNS, err := validateSVGTokens(trimmed)
	if err != nil {
		return "", err
	}
	if hasXMLNS {
		return trimmed, nil
	}
	loc := svgOpenTagPattern.FindStringIndex(trimmed)
	if loc == nil {
		return "", errors.New("图标 SVG 缺少根标签 <svg>")
	}
	return trimmed[:loc[1]] + ` xmlns="` + svgNamespace + `"` + trimmed[loc[1]:], nil
}

type svgTokenValidator struct {
	rootSeen bool
	hasXMLNS bool
	depth    int
	inStyle  bool
}

func validateSVGTokens(src string) (bool, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	dec.Strict = true

	var v svgTokenValidator
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, fmt.Errorf("图标 SVG 不是合法 XML：%w", err)
		}
		if err := v.step(tok); err != nil {
			return false, err
		}
	}
	if !v.rootSeen {
		return false, errors.New("图标 SVG 缺少根元素 <svg>")
	}
	return v.hasXMLNS, nil
}

func (v *svgTokenValidator) step(tok xml.Token) error {
	switch t := tok.(type) {
	case xml.Directive:
		return validateSVGDirective(t)
	case xml.StartElement:
		return v.handleStart(t)
	case xml.EndElement:
		if strings.EqualFold(t.Name.Local, "style") {
			v.inStyle = false
		}
		v.depth--
		return nil
	case xml.CharData:
		return v.handleCharData(t)
	default:
		return nil
	}
}

func validateSVGDirective(d xml.Directive) error {
	upper := strings.ToUpper(strings.TrimSpace(string(d)))
	if strings.HasPrefix(upper, "DOCTYPE") || strings.HasPrefix(upper, "ENTITY") {
		return errors.New("图标 SVG 禁止包含 DOCTYPE 或实体声明")
	}
	return nil
}

func (v *svgTokenValidator) handleStart(el xml.StartElement) error {
	name := strings.ToLower(el.Name.Local)
	if v.depth == 0 {
		if v.rootSeen {
			return errors.New("图标 SVG 只能包含单个根元素 <svg>")
		}
		if name != "svg" {
			return fmt.Errorf("图标根元素必须是 <svg>，实际为 <%s>", el.Name.Local)
		}
		v.rootSeen = true
		v.hasXMLNS = hasSVGNamespace(el.Attr)
	} else if _, bad := forbiddenSVGElements[name]; bad {
		return fmt.Errorf("图标 SVG 禁止包含 <%s> 元素", el.Name.Local)
	}
	if err := validateSVGAttributes(el.Attr); err != nil {
		return err
	}
	v.depth++
	if name == "style" {
		v.inStyle = true
	}
	return nil
}

func (v *svgTokenValidator) handleCharData(data xml.CharData) error {
	if v.depth == 0 && strings.TrimSpace(string(data)) != "" {
		return errors.New("图标 SVG 根元素外不允许存在多余文本")
	}
	if v.inStyle {
		return validateStyleText(string(data))
	}
	return nil
}

func hasSVGNamespace(attrs []xml.Attr) bool {
	for _, a := range attrs {
		if a.Name.Space == "" && strings.EqualFold(a.Name.Local, "xmlns") && strings.TrimSpace(a.Value) != "" {
			return true
		}
	}
	return false
}

func validateSVGAttributes(attrs []xml.Attr) error {
	for _, a := range attrs {
		local := strings.ToLower(a.Name.Local)
		val := strings.TrimSpace(a.Value)
		if strings.HasPrefix(local, "on") {
			return fmt.Errorf("图标 SVG 禁止事件属性 %s", a.Name.Local)
		}
		if local == "href" || local == "src" {
			if !strings.HasPrefix(val, "#") {
				return fmt.Errorf("图标 SVG 的 %s 仅允许内部 #id 引用，禁止外链或脚本协议", a.Name.Local)
			}
		}
		if local == "style" {
			if err := validateStyleText(val); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateStyleText(css string) error {
	lower := strings.ToLower(css)
	for _, forbidden := range []string{"javascript:", "expression(", "@import"} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("图标 SVG 样式禁止包含 %s", forbidden)
		}
	}
	for _, m := range cssURLPattern.FindAllStringSubmatch(css, -1) {
		if len(m) >= 2 && !strings.HasPrefix(strings.TrimSpace(m[1]), "#") {
			return errors.New("图标 SVG 样式中的 url(...) 仅允许内部 #id 引用")
		}
	}
	return nil
}
