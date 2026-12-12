package domain

import (
	"math/rand"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var (
	propTaskPattern     = regexp.MustCompile(`^[0-9]{3}-[a-z0-9]+(-[a-z0-9]+)*$`)
	propTopicPattern    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	propInstancePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// expectedBranchName 是 ParseName 的参考判定，独立重写规则以免测试跟着实现走。
func expectedBranchName(s string) bool {
	task, topic, ok := strings.Cut(s, "/")
	if !ok || strings.Contains(topic, "/") {
		return false
	}
	if !propTaskPattern.MatchString(task) || !propTopicPattern.MatchString(topic) {
		return false
	}
	instance := task[:3] + "-" + topic
	return len(instance) <= maxInstanceLen && propInstancePattern.MatchString(instance)
}

func randomBranchInput(r *rand.Rand) string {
	corpus := []string{
		"", " ", "001-a/x", "001-sync-engine/storage", "012-sync-engine/storage",
		"001-a/topic/sub", "1-a/x", "000-a/x", "1000-a/x", "001-/x", "001-a/", "/x",
		"001-A/x", "001-a/X", "001-a/x_y", "001-a//x", "001-a/..", "001-a/中文",
		"044-" + strings.Repeat("a", 40) + "/" + strings.Repeat("b", 20),
	}
	if r.Intn(2) == 0 {
		return corpus[r.Intn(len(corpus))]
	}
	tasks := []string{"001-a", "012-b2", "999-z", "01-a", "001-", "001-a-", "001-A"}
	topics := []string{"x", "storage", "a-b-c", "a--b", "x_y", "中文", "..", ""}
	return tasks[r.Intn(len(tasks))] + "/" + topics[r.Intn(len(topics))]
}

func TestPropertyParseNameMatchesRules(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		input := randomBranchInput(r)
		name, err := ParseName(input)
		ok := err == nil
		if ok != expectedBranchName(input) {
			t.Fatalf("ParseName(%q) 判定 = %v（%v），参考判定 = %v", input, ok, err, expectedBranchName(input))
		}
		if !ok {
			continue
		}
		if name.String() != input {
			t.Fatalf("分支名往返不一致：%q → %q", input, name.String())
		}
		task, topic, _ := strings.Cut(input, "/")
		if name.Task() != task || name.Topic() != topic || name.TaskNumber() != task[:3] {
			t.Fatalf("分支名拆分不一致：%#v", name)
		}
		if name.Instance().String() != task[:3]+"-"+topic {
			t.Fatalf("实例身份 = %q，应为 %q", name.Instance(), task[:3]+"-"+topic)
		}
		if name.Cell().String() != task+"/"+topic {
			t.Fatalf("工作树格子 = %q，应为 %q", name.Cell(), task+"/"+topic)
		}
	}
}

func TestPropertyCommitValidation(t *testing.T) {
	r := newPropertyRand()
	hexDigits := "0123456789abcdef"
	randomHex := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(hexDigits[r.Intn(len(hexDigits))])
		}
		return b.String()
	}
	for i := 0; i < 500; i++ {
		var input string
		switch r.Intn(5) {
		case 0:
			input = randomHex(40)
		case 1:
			input = randomHex(64)
		case 2:
			input = randomHex(r.Intn(70))
		case 3:
			input = strings.ToUpper(randomHex(40))
		default:
			input = " " + randomHex(40) + " "
		}
		err := ValidateCommit(input)
		want := (len(input) == 40 || len(input) == 64) && input == strings.ToLower(input) && isHex(input)
		if (err == nil) != want {
			t.Fatalf("ValidateCommit(%q) = %v，参考判定 = %v", input, err, want)
		}
	}
}

func isHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func TestPropertyRegistryOperations(t *testing.T) {
	r := newPropertyRand()
	tasks := []string{"001-a", "001-b", "002-c", "012-sync-engine"}
	topics := []string{"x", "storage", "a-b", "topic"}
	for run := 0; run < 100; run++ {
		reg := NewRegistry()
		var known []Name
		for step := 0; step < 30; step++ {
			task := tasks[r.Intn(len(tasks))]
			topic := topics[r.Intn(len(topics))]
			name, err := ParseName(task + "/" + topic)
			if err != nil {
				t.Fatalf("测试语料里的分支名应合法：%v", err)
			}
			before := reg.State()
			beforeNames := reg.Names()
			switch r.Intn(3) {
			case 0, 1:
				openErr := reg.Open(name)
				if openErr == nil {
					known = append(known, name)
				} else if !reflect.DeepEqual(reg.State(), before) || !reflect.DeepEqual(reg.Names(), beforeNames) {
					t.Fatalf("Open 失败后登记表不得改变：%v", openErr)
				}
			default:
				retireErr := reg.Retire(name)
				if retireErr != nil && !reflect.DeepEqual(reg.State(), before) {
					t.Fatalf("Retire 失败后登记表不得改变：%v", retireErr)
				}
				if retireErr == nil {
					for i, item := range known {
						if item.String() == name.String() {
							known = append(known[:i], known[i+1:]...)
							break
						}
					}
				}
			}
			assertRegistryInvariants(t, reg)
		}
		state := reg.State()
		restored, err := RestoreRegistry(state)
		if err != nil {
			t.Fatalf("合法登记表应能恢复：%v", err)
		}
		if !reflect.DeepEqual(restored.State(), state) {
			t.Fatalf("恢复后的登记表应与持久化形态一致：%v vs %v", restored.State(), state)
		}
	}
}

func assertRegistryInvariants(t *testing.T, reg *Registry) {
	t.Helper()
	names := reg.Names()
	for i := 1; i < len(names); i++ {
		if names[i-1].String() >= names[i].String() {
			t.Fatalf("登记表应按分支名升序且无重复：%v", names)
		}
	}
	instances := map[string]string{}
	for _, name := range names {
		if !reg.Has(name) {
			t.Fatalf("Names 返回的分支 %s 应已登记", name)
		}
		if prev, ok := instances[name.Instance().String()]; ok {
			t.Fatalf("实例身份 %s 同时属于 %s 与 %s", name.Instance(), prev, name)
		}
		instances[name.Instance().String()] = name.String()
	}
	state := reg.State()
	if len(state.Branches) != len(names) {
		t.Fatalf("State 的分支数与 Names 不一致：%v vs %v", state.Branches, names)
	}
}

// FuzzBranchName 用任意字符串驱动分支名校验与登记表恢复，确认只返回错误而不 panic。
func FuzzBranchName(f *testing.F) {
	for _, seed := range []string{"", "001-a/x", "012-sync-engine/storage", "001-a/../x", "001-a/中文", "/", "\x00"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		name, err := ParseName(raw)
		if (err == nil) != expectedBranchName(raw) {
			t.Fatalf("ParseName(%q) 判定与参考不一致：%v", raw, err)
		}
		if err == nil {
			if name.String() != raw {
				t.Fatalf("分支名往返不一致：%q → %q", raw, name.String())
			}
			if !propInstancePattern.MatchString(name.Instance().String()) || len(name.Instance().String()) > maxInstanceLen {
				t.Fatalf("实例身份不合法：%q", name.Instance())
			}
		}
		_, _ = RestoreRegistry(RegistryState{Branches: []string{raw}})
	})
}
