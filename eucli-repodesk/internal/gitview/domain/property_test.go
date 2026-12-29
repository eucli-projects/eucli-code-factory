package domain

import (
	"math/rand"
	"path"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var propCommitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func expectedPathOK(p string) bool {
	if p == "" || strings.Contains(p, "\\") || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

var propPaths = []string{
	"", " ", "a", "a/b", "a/b/c", "中文/文件", "🙂/x", "../../etc/passwd", "a/../b", "a/./b",
	"/abs", "C:/abs", `C:\abs`, `a\b`, "a//b", "a/", "/", ".", "..", "...", "a b/c d",
	strings.Repeat("x/", 200) + "y",
}

func randomPath(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return propPaths[r.Intn(len(propPaths))]
	}
	segs := []string{"a", "b", "..", ".", "", "中文", "🙂", `x\y`, "x:y", "x y"}
	n := r.Intn(5)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, segs[r.Intn(len(segs))])
	}
	return strings.Join(out, "/")
}

func TestPropertyValidatePath(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		input := randomPath(r)
		err := ValidatePath(input)
		if (err == nil) != expectedPathOK(input) {
			t.Fatalf("ValidatePath(%q) = %v，参考判定 = %v", input, err, expectedPathOK(input))
		}
		if err != nil {
			continue
		}
		if path.IsAbs(input) || path.Clean(input) != input {
			t.Fatalf("接受的路径应是规范化的相对路径：%q", input)
		}
		for _, seg := range strings.Split(input, "/") {
			if seg == ".." {
				t.Fatalf("接受的路径含路径穿越段：%q", input)
			}
		}
	}
}

func TestPropertyFileScopeValidation(t *testing.T) {
	r := newPropertyRand()
	sides := []Side{SideCommit, SideStaged, SideUnstaged, Side(""), Side("nope")}
	commits := []string{"", strings.Repeat("a", 40), strings.Repeat("A", 40), strings.Repeat("b", 64), "short"}
	for i := 0; i < 1000; i++ {
		scope := FileScope{
			Side:   sides[r.Intn(len(sides))],
			Target: []string{"", "001-a/x", "main"}[r.Intn(3)],
			Commit: commits[r.Intn(len(commits))],
		}
		validCommit := propCommitPattern.MatchString(scope.Commit)
		var want bool
		switch scope.Side {
		case SideCommit:
			want = scope.Commit != "" && validCommit && scope.Target == ""
		case SideStaged, SideUnstaged:
			want = scope.Target != "" && scope.Commit == ""
		default:
			want = false
		}
		if (scope.Validate() == nil) != want {
			t.Fatalf("FileScope.Validate(%+v) = %v，参考判定 = %v", scope, scope.Validate(), want)
		}
	}
}

func TestPropertyFilesQueryValidation(t *testing.T) {
	r := newPropertyRand()
	scope := FileScope{Side: SideStaged, Target: "001-a/x"}
	for i := 0; i < 500; i++ {
		n := r.Intn(MaxFilesPerBatch + 5)
		items := make([]FileItem, 0, n)
		allPathsOK := true
		for j := 0; j < n; j++ {
			p := randomPath(r)
			old := ""
			if r.Intn(3) == 0 {
				old = randomPath(r)
			}
			items = append(items, FileItem{Path: p, OldPath: old})
			if !expectedPathOK(p) || (old != "" && !expectedPathOK(old)) {
				allPathsOK = false
			}
		}
		query := FilesQuery{Scope: scope, Items: items}
		want := len(items) > 0 && len(items) <= MaxFilesPerBatch && allPathsOK
		if (query.Validate() == nil) != want {
			t.Fatalf("FilesQuery.Validate(%d 项) = %v，参考判定 = %v", len(items), query.Validate(), want)
		}
	}
}

func TestPropertyLogWindow(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		skip := r.Intn(400) - 50
		limit := r.Intn(600) - 20
		gotSkip, gotLimit, err := LogWindow(skip, limit)
		wantOK := skip >= 0 && (limit == 0 || (limit >= 1 && limit <= MaxLogLimit))
		if (err == nil) != wantOK {
			t.Fatalf("LogWindow(%d, %d) = %v，参考判定 = %v", skip, limit, err, wantOK)
		}
		if err != nil {
			continue
		}
		wantLimit := limit
		if wantLimit == 0 {
			wantLimit = DefaultLogLimit
		}
		if gotSkip != skip || gotLimit != wantLimit {
			t.Fatalf("LogWindow(%d, %d) = %d, %d，应为 %d, %d", skip, limit, gotSkip, gotLimit, skip, wantLimit)
		}
	}
}

func TestPropertyTipsDeduplicates(t *testing.T) {
	r := newPropertyRand()
	heads := []string{"", strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)}
	for i := 0; i < 500; i++ {
		n := r.Intn(6)
		targets := make([]Target, 0, n)
		for j := 0; j < n; j++ {
			targets = append(targets, Target{
				Name: []string{"main", "001-a/x", "002-b/y"}[r.Intn(3)],
				Head: heads[r.Intn(len(heads))],
				Main: j == 0,
			})
		}
		tips, err := Tips(targets, "")
		var want []string
		seen := map[string]bool{}
		for _, target := range targets {
			if target.Head != "" && !seen[target.Head] {
				seen[target.Head] = true
				want = append(want, target.Head)
			}
		}
		if len(want) == 0 {
			if err == nil {
				t.Fatalf("所有目标都没有 HEAD 时应报错：%+v", targets)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(tips, want) {
			t.Fatalf("Tips = %v, %v，应为 %v", tips, err, want)
		}
	}
}

func TestPropertyFindAndMain(t *testing.T) {
	r := newPropertyRand()
	targets := []Target{
		{Name: "main", Main: true, Head: strings.Repeat("a", 40)},
		{Name: "001-a/x", Head: strings.Repeat("b", 40)},
		{Name: "002-b/y", Head: ""},
	}
	for i := 0; i < 500; i++ {
		name := []string{"main", "001-a/x", "002-b/y", "003-missing", ""}[r.Intn(5)]
		found, err := Find(targets, name)
		wantOK := name == "main" || name == "001-a/x" || name == "002-b/y"
		if (err == nil) != wantOK {
			t.Fatalf("Find(%q) = %v，参考判定 = %v", name, err, wantOK)
		}
		if err == nil && found.Name != name {
			t.Fatalf("Find(%q) = %q", name, found.Name)
		}
		mainTarget, mainErr := Main(targets)
		if mainErr != nil || !mainTarget.Main {
			t.Fatalf("Main 应返回主分支目标：%+v, %v", mainTarget, mainErr)
		}
	}
}

// FuzzGitViewCommit 用任意字符串驱动提交号与路径校验，确认不存在能绕过防线的输入。
func FuzzGitViewCommit(f *testing.F) {
	for _, seed := range []string{"", "short", strings.Repeat("a", 40), strings.Repeat("b", 64), strings.Repeat("A", 40), "../x", "a/../b"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		err := ValidateCommit(raw)
		if (err == nil) != propCommitPattern.MatchString(raw) {
			t.Fatalf("ValidateCommit(%q) 判定与参考不一致：%v", raw, err)
		}
		scope := FileScope{Side: SideCommit, Commit: raw}
		if (scope.Validate() == nil) != (err == nil) {
			t.Fatalf("FileScope 对提交号 %q 的判定与 ValidateCommit 不一致", raw)
		}
		if (ValidatePath(raw) == nil) != expectedPathOK(raw) {
			t.Fatalf("ValidatePath(%q) 判定与参考不一致", raw)
		}
	})
}
