package domain

import (
	"reflect"
	"strings"
	"testing"

	branch "eucli-code-factory/internal/branch/domain"
)

func names(t *testing.T, raw ...string) []branch.Name {
	t.Helper()
	out := make([]branch.Name, len(raw))
	for i, s := range raw {
		n, err := branch.ParseName(s)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = n
	}
	return out
}

func topics(list []branch.Name) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = n.Topic()
	}
	return strings.Join(parts, "")
}

// locate 用 fails 判定集合是否失败，跑完定位，返回结果与依次测试过的集合（以主题拼接表示）。
func locate(t *testing.T, topicList string, fails func(set string) bool) (Outcome, []string) {
	t.Helper()
	var raw []string
	for _, c := range topicList {
		raw = append(raw, "001-demo/"+string(c))
	}
	l := NewLocator(names(t, raw...))
	var tested []string
	for {
		set, done := l.Next()
		if done {
			break
		}
		key := topics(set)
		tested = append(tested, key)
		if len(tested) > 64 {
			t.Fatalf("定位没有结束：%v", tested)
		}
		if err := l.Report(!fails(key)); err != nil {
			t.Fatal(err)
		}
	}
	o, err := l.Outcome()
	if err != nil {
		t.Fatal(err)
	}
	return o, tested
}

func containsAny(set, bad string) bool { return strings.ContainsAny(set, bad) }

func rejected(o Outcome) map[string]Cause {
	out := map[string]Cause{}
	for _, r := range o.Rejected {
		out[r.Branch.Topic()] = r.Cause
	}
	return out
}

func TestLocatorScenarios(t *testing.T) {
	cases := []struct {
		name     string
		cands    string
		fails    func(string) bool
		tested   []string
		accepted string
		rejected map[string]Cause
	}{
		{"全部通过", "abc", func(string) bool { return false },
			[]string{"abc"}, "abc", map[string]Cause{}},
		{"4 个中 1 个有问题", "abcd", func(s string) bool { return containsAny(s, "c") },
			[]string{"abcd", "ab", "cd", "c", "d", "abd"}, "abd", map[string]Cause{"c": CauseAlone}},
		{"2 个有问题", "abcd", func(s string) bool { return containsAny(s, "bd") },
			[]string{"abcd", "ab", "a", "b", "cd", "c", "d", "ac"}, "ac",
			map[string]Cause{"b": CauseAlone, "d": CauseAlone}},
		{"其余分支已单独测试通过时不重测", "abcd", func(s string) bool { return containsAny(s, "cd") },
			[]string{"abcd", "ab", "cd", "c", "d"}, "ab",
			map[string]Cause{"c": CauseAlone, "d": CauseAlone}},
		{"单独都通过但组合失败", "abcd", func(s string) bool { return strings.Contains(s, "a") && strings.Contains(s, "c") },
			[]string{"abcd", "ab", "cd", "a", "abc", "abd"}, "abd", map[string]Cause{"c": CauseCombination}},
		{"剔除后其余分支组合仍失败", "abcd", func(s string) bool {
			return containsAny(s, "d") || strings.Contains(s, "a") && strings.Contains(s, "c")
		}, []string{"abcd", "ab", "cd", "c", "d", "abc", "a"}, "ab",
			map[string]Cause{"c": CauseCombination, "d": CauseAlone}},
		{"唯一的分支失败", "a", func(string) bool { return true },
			[]string{"a"}, "", map[string]Cause{"a": CauseAlone}},
		{"全部失败", "ab", func(string) bool { return true },
			[]string{"ab", "a", "b"}, "", map[string]Cause{"a": CauseAlone, "b": CauseAlone}},
		{"空候选", "", func(string) bool { panic("空候选不应测试") },
			nil, "", map[string]Cause{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, tested := locate(t, c.cands, c.fails)
			if !reflect.DeepEqual(tested, c.tested) {
				t.Errorf("测试过的集合：%v，期望 %v", tested, c.tested)
			}
			if got := topics(o.Accepted); got != c.accepted {
				t.Errorf("可进入 main：%q，期望 %q", got, c.accepted)
			}
			if got := rejected(o); !reflect.DeepEqual(got, c.rejected) {
				t.Errorf("退回：%v，期望 %v", got, c.rejected)
			}
		})
	}
}

func TestLocatorProtocol(t *testing.T) {
	l := NewLocator(names(t, "001-demo/a", "001-demo/b"))
	if err := l.Report(true); err == nil {
		t.Fatal("没有等待结果的测试时 Report 应报错")
	}
	first, _ := l.Next()
	again, _ := l.Next()
	if topics(first) != "ab" || topics(again) != "ab" {
		t.Fatalf("未报告结果时 Next 应返回同一集合：%s，%s", topics(first), topics(again))
	}
	if _, err := l.Outcome(); err == nil {
		t.Fatal("未结束时 Outcome 应报错")
	}
	if err := l.Report(true); err != nil {
		t.Fatal(err)
	}
	if _, done := l.Next(); !done {
		t.Fatal("整批通过后应结束")
	}
	if CauseAlone.Describe() != "在 main 上单独测试失败" || CauseCombination.Describe() != "与本轮其他分支组合后失败" {
		t.Fatal("原因说明不对")
	}
}
