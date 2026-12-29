package domain

import (
	"strings"
	"testing"
)

func TestNormalizeIconSVGValidAndInjectsNamespace(t *testing.T) {
	// 1. 合法带渐变、defs 与内部 #href 引用的 SVG 原样保留。
	rich := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><linearGradient id="g"><stop offset="0%" stop-color="#0f766e"/><stop offset="100%" stop-color="#14b8a6"/></linearGradient></defs><rect width="32" height="32" rx="8" fill="url(#g)"/><use href="#shape"/></svg>`
	got, err := NormalizeIconSVG("  " + rich + "\n")
	if err != nil {
		t.Fatalf("合法 SVG 不应报错：%v", err)
	}
	if got != rich {
		t.Fatalf("带 xmlns 的合法 SVG 应保持原貌：\ngot = %s\nwant = %s", got, rich)
	}

	// 2. AI 忘记写 xmlns 时自动补齐标准 SVG 命名空间，确保 data:image/svg+xml 可渲染。
	noNS := `<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="#0f766e"/></svg>`
	normalized, err := NormalizeIconSVG(noNS)
	if err != nil {
		t.Fatalf("缺少 xmlns 的合法 SVG 应自动补齐：%v", err)
	}
	if !strings.Contains(normalized, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("应自动补齐 xmlns：%s", normalized)
	}
	// 再次规范化必须幂等。
	again, err := NormalizeIconSVG(normalized)
	if err != nil || again != normalized {
		t.Fatalf("NormalizeIconSVG 必须幂等：again=%s err=%v", again, err)
	}
}

func TestNormalizeIconSVGRejectsUnsafeOrMalformedInputs(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"空串", "   "},
		{"非 XML", "not svg"},
		{"非 svg 根元素", `<div>hello</div>`},
		{"未闭合标签", `<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="5">`},
		{"多余尾部元素", `<svg viewBox="0 0 24 24"></svg><svg viewBox="0 0 24 24"></svg>`},
		{"含 DOCTYPE", `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://example.com"><svg></svg>`},
		{"含 script 标签", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`},
		{"含大写 SCRIPT 标签", `<svg xmlns="http://www.w3.org/2000/svg"><SCRIPT>alert(1)</SCRIPT></svg>`},
		{"含 foreignObject", `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><body>x</body></foreignObject></svg>`},
		{"含 iframe", `<svg xmlns="http://www.w3.org/2000/svg"><iframe src="https://evil.example"/></svg>`},
		{"含 onload 事件属性", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect width="10" height="10"/></svg>`},
		{"含 onclick 事件属性", `<svg xmlns="http://www.w3.org/2000/svg"><rect onclick="evil()" width="10" height="10"/></svg>`},
		{"含外链 href", `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/a.png"/></svg>`},
		{"含 javascript href", `<svg xmlns="http://www.w3.org/2000/svg"><a href="javascript:alert(1)"><rect width="5" height="5"/></a></svg>`},
		{"含外部 style url", `<svg xmlns="http://www.w3.org/2000/svg"><rect style="fill: url(https://evil.example/x)" width="5" height="5"/></svg>`},
		{"含 style 标签 import", `<svg xmlns="http://www.w3.org/2000/svg"><style>@import url("https://evil.example/a.css");</style></svg>`},
		{"超体积上限", `<svg xmlns="http://www.w3.org/2000/svg"><path d="` + strings.Repeat("M0 0 ", MaxIconSVGBytes/4) + `"/></svg>`},
	}
	for _, tc := range cases {
		if got, err := NormalizeIconSVG(tc.raw); err == nil {
			t.Errorf("%s 应当被拒绝，却通过了：%s", tc.name, got)
		}
	}
}
