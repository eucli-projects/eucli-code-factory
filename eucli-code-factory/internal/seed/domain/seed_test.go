package domain

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	at         = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	validHash  = strings.Repeat("d", 64)
	validSHA   = strings.Repeat("a", 40)
)

func label(schema int) Label {
	return Label{Schema: schema, Mode: ModeMigrate, Digest: validHash, Commit: validSHA, Time: at}
}

func catalog(t *testing.T, seeds ...Seed) Catalog {
	t.Helper()
	c, err := NewCatalog(seeds)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSelect(t *testing.T) {
	c := catalog(t, Seed{4, label(5)}, Seed{1, label(1)}, Seed{3, label(3)}, Seed{2, label(3)})

	cases := map[int]int{1: 1, 2: 1, 3: 3, 4: 3, 5: 4, 9: 4}
	for schema, want := range cases {
		s, ok := c.Select(schema)
		if !ok || s.Number != want {
			t.Errorf("Select(%d) = %d、%v，应为种子 %d", schema, s.Number, ok, want)
		}
	}

	if _, ok := c.Select(0); ok {
		t.Error("全部种子的 schema 版本都更高时应当没有符合的种子")
	}
	if _, ok := catalog(t).Select(5); ok {
		t.Error("没有种子时应当没有符合的种子")
	}
}

func TestNextNumberAndOrder(t *testing.T) {
	if n := catalog(t).NextNumber(); n != 1 {
		t.Fatalf("没有种子时下一个序号应为 1，实际 %d", n)
	}
	c := catalog(t, Seed{5, label(2)}, Seed{2, label(1)})
	if n := c.NextNumber(); n != 6 {
		t.Fatalf("下一个序号应为 6，实际 %d", n)
	}
	if got := c.Seeds(); !reflect.DeepEqual(got, []Seed{{2, label(1)}, {5, label(2)}}) {
		t.Fatalf("种子应按序号排列：%+v", got)
	}
}

func TestLatest(t *testing.T) {
	if _, ok := catalog(t).Latest(); ok {
		t.Error("没有种子时应当没有最新种子")
	}
	c := catalog(t, Seed{5, label(2)}, Seed{7, label(1)}, Seed{2, label(3)})
	if s, ok := c.Latest(); !ok || s.Number != 7 {
		t.Errorf("最新种子应为序号最大的种子 7，实际 %d、%v", s.Number, ok)
	}
}

func TestNeedsUpdate(t *testing.T) {
	if need, _ := NeedsUpdate(Seed{}, false, 1, "", false); !need {
		t.Error("没有种子时应当需要更新")
	}
	l := label(2)
	l.SeedVersion = "v1"
	latest := Seed{Number: 3, Label: l}

	if need, _ := NeedsUpdate(latest, true, 3, "v1", true); !need {
		t.Error("schema 版本高于最新种子时应当需要更新")
	}
	if need, _ := NeedsUpdate(latest, true, 2, "v2", true); !need {
		t.Error("schema 未变但基线脚本版本变化时应当需要更新")
	}
	if need, skipped := NeedsUpdate(latest, true, 2, "v1", true); need || !strings.Contains(skipped, "v1") {
		t.Errorf("schema 与基线脚本版本都一致时不应更新：%v、%q", need, skipped)
	}
	if need, skipped := NeedsUpdate(latest, true, 2, "", false); need || !strings.Contains(skipped, "种子 3") {
		t.Errorf("未启用基线脚本且 schema 未涨时不应更新：%v、%q", need, skipped)
	}
}

func TestNeedsCalibration(t *testing.T) {
	l := label(2)
	l.SeedVersion = "v1"
	chosen := Seed{Number: 1, Label: l}

	if NeedsCalibration(chosen, true, "", false) {
		t.Error("未启用基线脚本时不应校准")
	}
	if !NeedsCalibration(Seed{}, false, "v1", true) {
		t.Error("启用基线脚本但没有选中种子时应当校准")
	}
	if NeedsCalibration(chosen, true, "v1", true) {
		t.Error("基线脚本版本与所选种子一致时不应校准")
	}
	if !NeedsCalibration(chosen, true, "v2", true) {
		t.Error("基线脚本版本与所选种子不一致时应当校准")
	}
}

func TestNewCatalogRejectsBroken(t *testing.T) {
	with := func(edit func(*Label)) Label {
		l := label(1)
		edit(&l)
		return l
	}
	cases := map[string][]Seed{
		"序号为 0":      {{0, label(1)}},
		"序号为负":       {{-1, label(1)}},
		"序号重复":       {{1, label(1)}, {2, label(1)}, {1, label(2)}},
		"schema 为负":  {{1, label(-1)}},
		"基线版本全空白":    {{1, with(func(l *Label) { l.SeedVersion = "  " })}},
		"基线版本含换行":    {{1, with(func(l *Label) { l.SeedVersion = "v1\nv2" })}},
		"生成方式不合法":    {{1, with(func(l *Label) { l.Mode = "copy" })}},
		"缺少生成方式":     {{1, with(func(l *Label) { l.Mode = "" })}},
		"数据指纹长度不对":   {{1, with(func(l *Label) { l.Digest = "abcd" })}},
		"数据指纹含大写":    {{1, with(func(l *Label) { l.Digest = strings.Repeat("A", 64) })}},
		"提交号不合法":     {{1, with(func(l *Label) { l.Commit = "abc" })}},
		"缺少生成时间":     {{1, with(func(l *Label) { l.Time = time.Time{} })}},
	}
	for name, seeds := range cases {
		if _, err := NewCatalog(seeds); err == nil || !strings.Contains(err.Error(), "种子损坏") {
			t.Errorf("%s：应报告种子损坏，实际：%v", name, err)
		}
	}
}
