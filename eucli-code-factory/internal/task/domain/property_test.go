package domain

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var (
	propSlugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	propNamePattern   = regexp.MustCompile(`^([0-9]{3})-([a-z0-9]+(?:-[a-z0-9]+)*)$`)
	propNumberPattern = regexp.MustCompile(`^([0-9]{3})-`)
)

var propSlugs = []string{
	"", " ", "sync", "sync-engine", "a-b-c", "a--b", "-a", "a-", "A", "中文", "🙂", "a_b", "a b",
	"sync engine", strings.Repeat("a", 300), "0", "9",
}

func randomSlug(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return propSlugs[r.Intn(len(propSlugs))]
	}
	runes := []rune("abz09- _中🙂")
	n := r.Intn(10)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteRune(runes[r.Intn(len(runes))])
	}
	return b.String()
}

func TestPropertyValidateSlug(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		raw := randomSlug(r)
		slug, err := ValidateSlug(raw)
		trimmed := strings.TrimSpace(raw)
		want := propSlugPattern.MatchString(trimmed)
		if (err == nil) != want {
			t.Fatalf("ValidateSlug(%q) = %q, %v，参考判定 = %v", raw, slug, err, want)
		}
		if err == nil && slug != trimmed {
			t.Fatalf("ValidateSlug(%q) = %q，应为去空白后的 %q", raw, slug, trimmed)
		}
	}
}

func TestPropertyParseName(t *testing.T) {
	r := newPropertyRand()
	inputs := []string{
		"", " ", "001-a", "001-sync-engine", "999-z", "000-x", "1000-x", "01-x", "001-", "001-A",
		"001-a-b", "001-a--b", "001-a_b", "001-中文", " 001-a ", "001-a/x", "001-a/x-y", "001-a/x-y-z",
	}
	for i := 0; i < 1000; i++ {
		raw := inputs[r.Intn(len(inputs))]
		name, err := ParseName(raw)
		trimmed := strings.TrimSpace(raw)
		m := propNamePattern.FindStringSubmatch(trimmed)
		want := m != nil
		if (err == nil) != want {
			t.Fatalf("ParseName(%q) = %v，参考判定 = %v", raw, err, want)
		}
		if err != nil {
			continue
		}
		number, atoiErr := strconv.Atoi(m[1])
		if atoiErr != nil || name.Number() != number || name.Slug() != m[2] || name.String() != trimmed {
			t.Fatalf("ParseName(%q) = %+v 与参考不一致", raw, name)
		}
	}
}

func randomExistingDirs(r *rand.Rand) []string {
	corpus := []string{
		"001-sync-engine", "002-x", "999-last", "1000-over", "abc", "", "-01-x", "01-x", "001-", "001-A",
		"中文目录", "005-a-b", "005-z", "000-zero", "007-", "008_a",
	}
	n := r.Intn(8)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, corpus[r.Intn(len(corpus))])
	}
	return out
}

func TestPropertyNextName(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		dirs := randomExistingDirs(r)
		rawSlug := randomSlug(r)
		name, err := NextName(dirs, rawSlug)
		slug := strings.TrimSpace(rawSlug)
		slugOK := propSlugPattern.MatchString(slug)
		maxNum := 0
		for _, dir := range dirs {
			if m := propNumberPattern.FindStringSubmatch(dir); m != nil {
				if n, atoiErr := strconv.Atoi(m[1]); atoiErr == nil && n > maxNum {
					maxNum = n
				}
			}
		}
		wantOK := slugOK && maxNum < 999
		if (err == nil) != wantOK {
			t.Fatalf("NextName(%v, %q) = %v，参考判定 = %v", dirs, rawSlug, err, wantOK)
		}
		if err != nil {
			continue
		}
		wantName := fmt.Sprintf("%03d-%s", maxNum+1, slug)
		if name.String() != wantName || name.Number() != maxNum+1 || name.Slug() != slug {
			t.Fatalf("NextName(%v, %q) = %+v，应为 %q", dirs, rawSlug, name, wantName)
		}
		for _, dir := range dirs {
			if dir == name.String() {
				t.Fatalf("NextName 分配了与已有目录相同的名字：%q", dir)
			}
		}
	}
}

func TestPropertySortInfos(t *testing.T) {
	r := newPropertyRand()
	items := make([]Info, 0, 50)
	for i := 0; i < 50; i++ {
		number := r.Intn(10)
		items = append(items, Info{
			Name:   fmt.Sprintf("%03d-%s", number, propSlugs[r.Intn(len(propSlugs))]),
			Number: number,
			Status: []Status{StatusActive, StatusArchived}[r.Intn(2)],
		})
	}
	SortInfos(items)
	if !sort.SliceIsSorted(items, func(i, j int) bool {
		if items[i].Number != items[j].Number {
			return items[i].Number < items[j].Number
		}
		return items[i].Name < items[j].Name
	}) {
		t.Fatalf("SortInfos 未按编号与名称排序：%+v", items)
	}
}

// FuzzTaskSlug 用任意字符串驱动任务名与顺延编号，确认校验与编号规则始终自洽。
func FuzzTaskSlug(f *testing.F) {
	for _, seed := range []string{"", "sync-engine", "sync--engine", "中文", "A", "001-x", "  x  "} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		_, err := ValidateSlug(raw)
		trimmed := strings.TrimSpace(raw)
		if (err == nil) != propSlugPattern.MatchString(trimmed) {
			t.Fatalf("ValidateSlug(%q) 判定与参考不一致：%v", raw, err)
		}
		dirs := []string{"001-a", "005-b"}
		name, nextErr := NextName(dirs, raw)
		if err == nil && nextErr != nil {
			t.Fatalf("合法任务名应能顺延编号：%v", nextErr)
		}
		if nextErr == nil {
			if name.Slug() != trimmed || name.Number() < 1 || name.Number() > 999 {
				t.Fatalf("NextName(%q) = %+v 不合法", raw, name)
			}
			if !strings.HasPrefix(name.String(), fmt.Sprintf("%03d-", name.Number())) {
				t.Fatalf("任务名编号格式不对：%q", name.String())
			}
		}
		if parsed, parseErr := ParseName(name.String()); nextErr == nil && (parseErr != nil || parsed.Number() != name.Number()) {
			t.Fatalf("顺延得到任务名后应能被 ParseName 接受：%q（%v）", name.String(), parseErr)
		}
	})
}
