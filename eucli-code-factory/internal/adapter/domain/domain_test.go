package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func mustManifest(t *testing.T, in ManifestInput) Manifest {
	t.Helper()
	in.Contract = SupportedContract
	m, err := NewManifest(in)
	if err != nil {
		t.Fatalf("NewManifest 失败：%v", err)
	}
	return m
}

func TestCheckContract(t *testing.T) {
	if err := CheckContract(SupportedContract); err != nil {
		t.Fatal(err)
	}
	if err := CheckContract(3); err == nil || !strings.Contains(err.Error(), "请按契约 4 重写") {
		t.Errorf("旧契约应提示按契约 4 重写，实际：%v", err)
	}
	for _, bad := range []int{0, 5} {
		if err := CheckContract(bad); err == nil {
			t.Errorf("契约 %d 应当失败", bad)
		}
	}
}

func TestNewManifestReportsAllProblems(t *testing.T) {
	_, err := NewManifest(ManifestInput{
		Contract: SupportedContract,
		Render: []RenderInput{
			{Template: "/abs", Target: "ok.env"},
			{Template: "a/../b", Target: ".git/config"},
			{Template: "same", Target: "same"},
			{Template: "t1", Target: "dup.env"},
		},
		Replace: []ReplaceInput{
			{File: `win\path`, Match: "x", Value: "y"},
			{File: "f", Match: "", Value: "y"},
			{File: "f", Match: "(", Value: "y"},
			{File: "f", Match: "x", Value: "{{prot.web}}"},
			{File: "dup.env", Match: "x", Value: "y"},
		},
	})
	var me *ManifestError
	if !errors.As(err, &me) {
		t.Fatalf("应返回 *ManifestError，实际：%v", err)
	}
	if len(me.Problems) != 9 {
		t.Fatalf("应一次报告 9 个问题，实际 %d 个：%v", len(me.Problems), me.Problems)
	}
}

func TestSources(t *testing.T) {
	m := mustManifest(t, ManifestInput{
		Render:  []RenderInput{{Template: ".env.example", Target: ".env.local"}},
		Replace: []ReplaceInput{{File: "vite.config.ts", Match: `port: \d+`, Value: "port: {{port.web}}"}, {File: ".env.example", Match: "A", Value: "B"}},
	})
	// .env.example 同时是模板与替换对象：清单检查只禁止写入同一文件，读取去重。
	if got, want := m.Sources(), []string{".env.example", "vite.config.ts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Sources = %v，应为 %v", got, want)
	}
}

func TestTemplate(t *testing.T) {
	tpl, err := ParseTemplate(`{"web": {{port.web}}, "api": {{ port.api }}, "id": "{{instance}}", "b": "{{branch}}", "again": {{port.web}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tpl.Ports(), []string{"api", "web"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Ports = %v，应为 %v", got, want)
	}
	out, err := tpl.Render(Vars{Branch: "012-a/x", Instance: "012-x", Ports: map[string]int{"web": 20000, "api": 20001}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"web": 20000, "api": 20001, "id": "012-x", "b": "012-a/x", "again": 20000}`; out != want {
		t.Fatalf("渲染结果 = %s，应为 %s", out, want)
	}
	if _, err := tpl.Render(Vars{Ports: map[string]int{"web": 1}}); err == nil {
		t.Error("引用的端口没有值时应当失败")
	}
	for _, bad := range []string{"{{prot.web}}", "{{port.Web}}", "{{port.}}", "{{}}", "{{ unknown }}"} {
		if _, err := ParseTemplate(bad); err == nil {
			t.Errorf("ParseTemplate(%q) 应当失败", bad)
		}
	}
	if _, err := ParseTemplate("没有变量 { 单个括号 } 原样保留"); err != nil {
		t.Errorf("普通花括号不应报错：%v", err)
	}
}

func TestPrepareAndRender(t *testing.T) {
	m := mustManifest(t, ManifestInput{
		Render:  []RenderInput{{Template: ".env.example", Target: ".env.local"}},
		Replace: []ReplaceInput{{File: "vite.config.ts", Match: `port: \d+`, Value: "port: {{port.web}}"}},
	})
	files := map[string][]byte{
		".env.example":   []byte("API_PORT={{port.api}}\nAPP_ID=my-app-{{instance}}\n"),
		"vite.config.ts": []byte("export default { server: { port: 5173 } }\n"),
	}
	p, err := Prepare(m, files)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := p.PortNames(), []string{"api", "web"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("PortNames = %v，应为 %v", got, want)
	}
	writes, err := p.Render(Vars{Branch: "012-a/x", Instance: "012-x", Ports: map[string]int{"api": 20001, "web": 20000}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Write{
		{Path: ".env.local", Content: []byte("API_PORT=20001\nAPP_ID=my-app-012-x\n")},
		{Path: "vite.config.ts", Content: []byte("export default { server: { port: 20000 } }\n")},
	}
	if !reflect.DeepEqual(writes, want) {
		t.Fatalf("写入不对：\n%q\n%q", writes, want)
	}

	// 替换后的文件仍能被同一条规则命中：刷新端口时可以重新执行。
	again, err := Prepare(m, map[string][]byte{".env.example": files[".env.example"], "vite.config.ts": writes[1].Content})
	if err != nil {
		t.Fatalf("改写后的文件应能再次预检通过：%v", err)
	}
	if _, err := again.Render(Vars{Ports: map[string]int{"api": 1, "web": 2}}); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareReportsAllProblems(t *testing.T) {
	m := mustManifest(t, ManifestInput{
		Render: []RenderInput{{Template: "missing.tpl", Target: "a"}, {Template: "bad.tpl", Target: "b"}},
		Replace: []ReplaceInput{
			{File: "missing.txt", Match: "x", Value: "y"},
			{File: "none.txt", Match: "PORT=\\d+", Value: "y"},
			{File: "many.txt", Match: "PORT=\\d+", Value: "y"},
		},
	})
	_, err := Prepare(m, map[string][]byte{
		"bad.tpl":  []byte("{{oops}}"),
		"none.txt": []byte("nothing here"),
		"many.txt": []byte("PORT=1\nPORT=2\n"),
	})
	var pe *PlanError
	if !errors.As(err, &pe) {
		t.Fatalf("应返回 *PlanError，实际：%v", err)
	}
	if len(pe.Problems) != 5 {
		t.Fatalf("应一次报告 5 个问题，实际 %d 个：%v", len(pe.Problems), pe.Problems)
	}
}

func TestEmptyManifestPlansNothing(t *testing.T) {
	p, err := Prepare(Manifest{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	writes, err := p.Render(Vars{})
	if err != nil || len(writes) != 0 || len(p.PortNames()) != 0 {
		t.Fatalf("空清单不应产生任何写入或端口：%v %v %v", writes, p.PortNames(), err)
	}
}
