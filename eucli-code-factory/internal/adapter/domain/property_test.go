package domain

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// propertySeed 是全部属性测试共用的固定种子：同一份代码任何时候都跑同一批语料。
const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

// trickyStrings 是高危输入语料：空串、空白、Unicode/中文/Emoji、控制字符、路径穿越与 Windows 保留名。
var trickyStrings = []string{
	"", " ", "\t", "\n", "\r\n", "  mixed  ", "中文", "日本語", "🙂", "🙂🙂", "a\x00b", "\x01\x02",
	"../../etc/passwd", `..\..\windows`, "a/../b", "a/./b", "/abs", "C:/abs", `C:\abs`,
	"CON", "aux.txt", "nul", ".git/config", ".GIT/config", "a//b", "a/", "/", ".",
	"...", "..", strings.Repeat("a", 4096), strings.Repeat("中", 512),
}

// randomTricky 从高危语料或随机 Unicode 中取一个字符串。
func randomTricky(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return trickyStrings[r.Intn(len(trickyStrings))]
	}
	runes := []rune("abzAZ09-_/\\:.*?<>|中🙂\x00\t ")
	n := r.Intn(12)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteRune(runes[r.Intn(len(runes))])
	}
	return b.String()
}

// safeRelativePath 是 checkPath 接受后必须成立的不变量。
func safeRelativePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, `\:`) {
		return false
	}
	segs := strings.Split(p, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return !strings.EqualFold(segs[0], ".git")
}

func TestPropertyManifestPathInvariants(t *testing.T) {
	r := newPropertyRand()
	accepted := 0
	for i := 0; i < 500; i++ {
		template := randomTricky(r)
		target := randomTricky(r)
		m, err := NewManifest(ManifestInput{
			Contract: SupportedContract,
			Render:   []RenderInput{{Template: template, Target: target}},
		})
		if err != nil {
			continue
		}
		accepted++
		render := m.Renders[0]
		if !safeRelativePath(render.Template) || !safeRelativePath(render.Target) {
			t.Fatalf("清单接受了不安全的路径：template=%q target=%q", render.Template, render.Target)
		}
		if render.Template == render.Target {
			t.Fatalf("清单接受了 template 与 target 相同的声明：%q", render.Template)
		}
		sources := m.Sources()
		if len(sources) != 1 || sources[0] != render.Template {
			t.Fatalf("Sources = %v，应只含模板 %q", sources, render.Template)
		}
	}
	if accepted == 0 {
		t.Fatal("随机语料没有产生任何合法清单，测试失去意义")
	}
}

func TestPropertyTemplateRenderIdempotent(t *testing.T) {
	r := newPropertyRand()
	vars := Vars{
		Branch:   "001-demo/feature",
		Instance: "001-feature",
		Ports:    map[string]int{"api": 20000, "web": 20001},
	}
	parts := []string{
		"", "plain", "中文", "🙂", " ", "\n", "{{branch}}", "{{ instance }}", "{{port.api}}",
		"{{port.web}}", "{{port.missing}}", "{{unknown}}", "{{", "}}", "{{branch", "x{{branch}}y",
		"{{port.API}}", "{{port.}}", "{{ branch }}",
	}
	accepted := 0
	for i := 0; i < 500; i++ {
		var b strings.Builder
		for j := 0; j < r.Intn(4)+1; j++ {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		text := b.String()
		tmpl, err := ParseTemplate(text)
		if err != nil {
			continue
		}
		missingPort := false
		for _, name := range tmpl.Ports() {
			if _, ok := vars.Ports[name]; !ok {
				missingPort = true
			}
		}
		if missingPort {
			continue
		}
		accepted++
		out, err := tmpl.Render(vars)
		if err != nil {
			t.Fatalf("模板 %q 的端口均已提供，渲染不应失败：%v", text, err)
		}
		if !utf8.ValidString(out) {
			t.Fatalf("渲染结果不是合法 UTF-8：%q", out)
		}
		again, err := tmpl.Render(vars)
		if err != nil || again != out {
			t.Fatalf("同一模板重复渲染应得到相同结果：%q vs %q（%v）", out, again, err)
		}
		reparsed, err := ParseTemplate(out)
		if err == nil {
			rerendered, rerr := reparsed.Render(vars)
			if rerr == nil && rerendered != out {
				t.Fatalf("渲染结果再次渲染应保持不变：%q → %q", out, rerendered)
			}
		}
		ports := tmpl.Ports()
		for i := 1; i < len(ports); i++ {
			if ports[i-1] >= ports[i] {
				t.Fatalf("端口名应唯一且按名称排列：%v", ports)
			}
		}
		for _, name := range ports {
			if name != "api" && name != "web" {
				continue
			}
			without := Vars{Branch: vars.Branch, Instance: vars.Instance, Ports: map[string]int{}}
			for other, port := range vars.Ports {
				if other != name {
					without.Ports[other] = port
				}
			}
			if _, err := tmpl.Render(without); err == nil {
				t.Fatalf("缺少端口 %s 的取值时渲染应当失败：%q", name, text)
			}
		}
	}
	if accepted == 0 {
		t.Fatal("随机语料没有产生任何合法模板，测试失去意义")
	}
}

func TestPropertyPrepareReplacesExactlyOnce(t *testing.T) {
	r := newPropertyRand()
	literals := []string{"", "x", "中文", "🙂", "a.b", "{{branch}}", "line\n", " ", "\x00"}
	for i := 0; i < 400; i++ {
		literal := literals[r.Intn(len(literals))]
		if literal == "" {
			continue
		}
		content := strings.Repeat("前缀", r.Intn(3)) + literal + strings.Repeat("后缀", r.Intn(3))
		if r.Intn(3) == 0 {
			content += literal
		}
		m, err := NewManifest(ManifestInput{
			Contract: SupportedContract,
			Replace: []ReplaceInput{{
				File:  "config/app.env",
				Match: regexp.QuoteMeta(literal),
				Value: "值-{{branch}}",
			}},
		})
		if err != nil {
			t.Fatalf("合法替换声明不应被拒绝：%v", err)
		}
		plan, err := Prepare(m, map[string][]byte{"config/app.env": []byte(content)})
		hits := strings.Count(content, literal)
		if hits != 1 {
			if err == nil {
				t.Fatalf("匹配 %d 处时应预检失败：%q", hits, content)
			}
			continue
		}
		if err != nil {
			t.Fatalf("匹配恰好一处时应预检通过：%v（%q）", err, content)
		}
		writes, err := plan.Render(Vars{Branch: "001-demo/feature"})
		if err != nil {
			t.Fatal(err)
		}
		index := strings.Index(content, literal)
		want := content[:index] + "值-001-demo/feature" + content[index+len(literal):]
		if len(writes) != 1 || writes[0].Path != "config/app.env" || string(writes[0].Content) != want {
			t.Fatalf("替换结果不对：%#v，应为 %q", writes, want)
		}
	}
}

func TestPropertyPrepareReportsMissingSources(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 200; i++ {
		m, err := NewManifest(ManifestInput{
			Contract: SupportedContract,
			Render:   []RenderInput{{Template: "template.tpl", Target: "out.txt"}},
			Replace:  []ReplaceInput{{File: "app.env", Match: "x", Value: "y"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		if r.Intn(2) == 0 {
			files["template.tpl"] = []byte("value={{branch}}")
		}
		if r.Intn(2) == 0 {
			files["app.env"] = []byte("key=x")
		}
		plan, err := Prepare(m, files)
		missing := len(files) != 2
		if missing && err == nil {
			t.Fatalf("缺少文件时预检应当失败：%v", files)
		}
		if !missing {
			if err != nil {
				t.Fatalf("文件齐全时预检应当通过：%v", err)
			}
			if names := plan.PortNames(); len(names) != 0 {
				t.Fatalf("未引用端口时 PortNames 应为空：%v", names)
			}
		}
	}
}

// FuzzAdapterParse 把任意文本同时当作模板、清单路径与替换内容，确认三处都只返回错误而不 panic。
func FuzzAdapterParse(f *testing.F) {
	for _, seed := range []string{"", "hello", "{{branch}}", "{{port.api}}", "{{unknown}}", "中文🙂", "a/../b", "/abs", ".git/config", "\xaa\xbb"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		tmpl, err := ParseTemplate(text)
		if err == nil {
			vars := Vars{Branch: "001-demo/feature", Instance: "001-feature", Ports: map[string]int{"api": 20000}}
			out, renderErr := tmpl.Render(vars)
			if renderErr == nil {
				// 模板本身是合法 UTF-8 时，渲染不得破坏它；模板是任意字节时按字节原样保留。
				if utf8.ValidString(text) && !utf8.ValidString(out) {
					t.Fatalf("合法 UTF-8 模板的渲染结果不是合法 UTF-8：%q", out)
				}
				if again, secondErr := tmpl.Render(vars); secondErr == nil && again != out {
					t.Fatalf("同一模板重复渲染结果不一致：%q vs %q", out, again)
				}
				if reparsed, parseErr := ParseTemplate(out); parseErr == nil {
					if rerendered, rerr := reparsed.Render(vars); rerr == nil && rerendered != out {
						t.Fatalf("再次渲染应保持不变：%q → %q", out, rerendered)
					}
				}
			}
		}
		if p, pathErr := checkPath(text); pathErr == nil {
			if p != text {
				t.Fatalf("checkPath 不应改写路径：%q → %q", text, p)
			}
			if !safeRelativePath(p) {
				t.Fatalf("checkPath 接受了不安全路径：%q", p)
			}
		}
		// 任意文本组成的清单声明只允许返回错误，不允许 panic。
		_, _ = NewManifest(ManifestInput{
			Contract: SupportedContract,
			Render:   []RenderInput{{Template: text, Target: "out.txt"}},
			Replace:  []ReplaceInput{{File: "f.txt", Match: regexp.QuoteMeta(text), Value: text}},
		})
	})
}
