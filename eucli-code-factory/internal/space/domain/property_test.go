package domain

import (
	"encoding/hex"
	"math/rand"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var (
	propIDPattern   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	propRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

var propSources = []string{
	"", " ", "repo", "my-repo", "a.b_c-d", "-bad", ".bad", "bad.", "bad/name",
	"https://example.com/team/repo.git", "git@example.com:team/repo.git",
	`E:\projects\repo`, `E:\projects\repo\`, "/home/u/repo.git/", "repo.git",
	"worktrees", "MANAGEMENT", "管理区", "re po", "repo\n",
}

func randomSource(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return propSources[r.Intn(len(propSources))]
	}
	return propSources[r.Intn(len(propSources))] + propSources[r.Intn(len(propSources))]
}

// expectedRepoName 独立重写从地址推导仓库名的规则，覆盖去空白、去 .git 与取最后一段。
func expectedRepoName(source string) (string, bool) {
	s := strings.TrimRight(strings.TrimSpace(source), `/\`)
	s = strings.TrimSuffix(s, ".git")
	if i := strings.LastIndexAny(s, `/\:`); i >= 0 {
		s = s[i+1:]
	}
	if !propRepoPattern.MatchString(s) || strings.HasSuffix(s, ".") {
		return "", false
	}
	for _, reserved := range reservedNames {
		if strings.EqualFold(s, reserved) {
			return "", false
		}
	}
	return s, true
}

func TestPropertyRepoNameFromSource(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		source := randomSource(r)
		name, err := RepoNameFromSource(source)
		wantName, wantOK := expectedRepoName(source)
		if (err == nil) != wantOK {
			t.Fatalf("RepoNameFromSource(%q) = %q, %v，参考判定 = %q, %v", source, name, err, wantName, wantOK)
		}
		if !wantOK {
			continue
		}
		if name != wantName {
			t.Fatalf("RepoNameFromSource(%q) = %q，应为 %q", source, name, wantName)
		}
		if reason := checkRepoName(name); reason != "" {
			t.Fatalf("推导出的仓库名 %q 未通过校验：%s", name, reason)
		}
	}
}

func TestPropertyConfigValidation(t *testing.T) {
	r := newPropertyRand()
	ids := []string{
		"", "0123456789abcdef", "0123456789ABCDEF", "0123456789abcde", "0123456789abcdef0",
		"0123456789abcdeg", " 0123456789abcdef", "中文",
	}
	repos := []string{"repo", "my-repo", "a.b_c-d", "-bad", ".bad", "bad.", "worktrees", "WORKTRACES", "management", "管理区", "", "a/b"}
	mains := []string{"main", " master ", "", "  ", "ma in", "main\n", "发布", "a\tb"}
	for i := 0; i < 1000; i++ {
		id := ids[r.Intn(len(ids))]
		repo := repos[r.Intn(len(repos))]
		main := mains[r.Intn(len(mains))]
		config, err := NewConfig(ID(id), repo, main)
		wantOK := propIDPattern.MatchString(id) &&
			propRepoPattern.MatchString(repo) && !strings.HasSuffix(repo, ".") &&
			!strings.EqualFold(repo, WorktreesDir) && !strings.EqualFold(repo, ManagementDir) &&
			strings.TrimSpace(main) != "" && !strings.ContainsAny(main, " \t\r\n")
		if (err == nil) != wantOK {
			t.Fatalf("NewConfig(%q, %q, %q) = %v，参考判定 = %v", id, repo, main, err, wantOK)
		}
		if err != nil {
			continue
		}
		if config.ID.String() != id || config.Repo != repo || config.MainBranch != main {
			t.Fatalf("配置往返不一致：%+v", config)
		}
	}
}

func TestPropertyNewIDRoundTrip(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 500; i++ {
		var raw [IDBytes]byte
		for j := range raw {
			raw[j] = byte(r.Intn(256))
		}
		id := NewID(raw)
		if id.String() != hex.EncodeToString(raw[:]) || !propIDPattern.MatchString(id.String()) {
			t.Fatalf("NewID(%x) = %q 不合法", raw, id)
		}
		parsed, err := ParseID(id.String())
		if err != nil || parsed != id {
			t.Fatalf("ParseID(%q) = %q, %v", id, parsed, err)
		}
	}
}

var propSegments = []string{
	"", ".", "..", "a", "main", "中文", "🙂", "a b", `a\b`, "a/b", "a:b", "a*b", `a?b`, `a"b`, "a<b", "a>b", "a|b",
}

func TestPropertyTaskCellAndLayout(t *testing.T) {
	r := newPropertyRand()
	roots := []string{`C:\work\space`, "/tmp/space", "relative/root", ".", `C:\a b\c`}
	repos := []string{"repo", "a.b", "my-repo"}
	for i := 0; i < 500; i++ {
		task := propSegments[r.Intn(len(propSegments))]
		topic := propSegments[r.Intn(len(propSegments))]
		cell, err := TaskCell(task, topic)
		safe := task != "" && task != "." && task != ".." && topic != "" && topic != "." && topic != ".." &&
			!strings.ContainsAny(task, `/\:*?"<>|`) && !strings.ContainsAny(topic, `/\:*?"<>|`)
		if (err == nil) != safe {
			t.Fatalf("TaskCell(%q, %q) = %v，参考判定 = %v", task, topic, err, safe)
		}
		if err != nil {
			continue
		}
		if got, want := cell.String(), task+"/"+topic; got != want {
			t.Fatalf("格子 %q，应为 %q", got, want)
		}
		root := roots[r.Intn(len(roots))]
		layout := NewLayout(root, repos[r.Intn(len(repos))])
		worktree := layout.Worktree(cell)
		base := filepath.Join(layout.Root(), WorktreesDir)
		rel, relErr := filepath.Rel(base, worktree)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("工作树 %q 逃出了 %q：rel=%q, %v", worktree, base, rel, relErr)
		}
		if !strings.HasPrefix(worktree, base+string(filepath.Separator)) {
			t.Fatalf("工作树 %q 不在 %q 之下", worktree, base)
		}
		if layout.Worktree(MainCell()) != layout.SourceRepo() {
			t.Fatalf("main 的工作树应是源码仓库：%q vs %q", layout.Worktree(MainCell()), layout.SourceRepo())
		}
	}
}

func TestPropertyPathKeyIsIdempotent(t *testing.T) {
	r := newPropertyRand()
	parts := []string{"a", "B", "中文", "..", ".", "x y"}
	for i := 0; i < 500; i++ {
		var b strings.Builder
		b.WriteString(`C:\root`)
		for j := 0; j < r.Intn(4); j++ {
			b.WriteString(`\`)
			b.WriteString(parts[r.Intn(len(parts))])
		}
		key := PathKey(b.String())
		if PathKey(key) != key {
			t.Fatalf("PathKey 应幂等：%q → %q", b.String(), key)
		}
	}
}
