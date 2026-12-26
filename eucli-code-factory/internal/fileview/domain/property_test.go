package domain

import (
	"math/rand"
	"path"
	"reflect"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

func expectedCleanPathOK(raw string, allowEmpty bool) bool {
	if raw == "" {
		return allowEmpty
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, "\\") || strings.HasPrefix(raw, "/") || strings.Contains(raw, ":") {
		return false
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func randomFilePath(r *rand.Rand) string {
	fixed := []string{
		"", " ", "a", "a/b", "中文/路径.txt", "../x", "a/../b", "a/./b",
		"/abs", "C:/abs", `a\b`, "a//b", "a/", ".", "..", "a\x00b", "worktrees/feat",
	}
	if r.Intn(2) == 0 {
		return fixed[r.Intn(len(fixed))]
	}
	segs := []string{"a", "b", "worktrees", ".git", "node_modules", "..", ".", "", "中文", `x\y`, "x:y", "x\x00y"}
	n := r.Intn(5)
	parts := make([]string, 0, n)
	for i := 0; i < n; i++ {
		parts = append(parts, segs[r.Intn(len(segs))])
	}
	return strings.Join(parts, "/")
}

func TestPropertyCleanRelPath(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		input := randomFilePath(r)
		for _, allowEmpty := range []bool{false, true} {
			got, err := CleanRelPath(input, allowEmpty)
			wantOK := expectedCleanPathOK(input, allowEmpty)
			if (err == nil) != wantOK {
				t.Fatalf("CleanRelPath(%q, %v) = %v，参考判定 = %v", input, allowEmpty, err, wantOK)
			}
			if err != nil {
				continue
			}
			if got != input {
				t.Fatalf("CleanRelPath(%q, %v) = %q，应与原路径一致", input, allowEmpty, got)
			}
			if got != "" && (path.IsAbs(got) || path.Clean(got) != got) {
				t.Fatalf("接受的路径必须是规范相对路径：%q", got)
			}
		}
	}
}

func TestPropertyFilterAndSortEntriesInvariants(t *testing.T) {
	r := newPropertyRand()
	names := []string{
		"README.md", "alpha", "Alpha", "beta", "worktrees", ".worktrees",
		".git", "node_modules", "target", "dist", "build", "vendor", "src", "docs",
	}
	kinds := []EntryKind{EntryDir, EntryFile, EntrySymlink, EntrySubmodule}

	for i := 0; i < 400; i++ {
		n := r.Intn(20)
		entries := make([]Entry, 0, n)
		for j := 0; j < n; j++ {
			name := names[r.Intn(len(names))]
			kind := kinds[r.Intn(len(kinds))]
			entries = append(entries, Entry{Name: name, Path: name, Kind: kind})
		}

		// 反转输入顺序后，排序与过滤结果必须完全一致（确定性）。
		reversed := make([]Entry, len(entries))
		for j := range entries {
			reversed[len(entries)-1-j] = entries[j]
		}

		folded, hidden := FilterAndSortEntries(entries, false)
		foldedRev, hiddenRev := FilterAndSortEntries(reversed, false)
		if hidden != hiddenRev || !reflect.DeepEqual(folded, foldedRev) {
			t.Fatalf("折叠结果不稳定：%v (%d) vs %v (%d)", folded, hidden, foldedRev, hiddenRev)
		}

		all, hiddenAll := FilterAndSortEntries(entries, true)
		if hiddenAll != 0 || len(all) != len(entries) || len(folded)+hidden != len(all) {
			t.Fatalf("折叠计数守恒被破坏：folded=%d hidden=%d all=%d", len(folded), hidden, len(all))
		}

		for _, e := range folded {
			if e.Ignored {
				t.Fatalf("includeIgnored=false 时不应出现 ignored 条目：%+v", e)
			}
		}
		for k := 1; k < len(all); k++ {
			prev, cur := all[k-1], all[k]
			if prev.Kind != EntryDir && cur.Kind == EntryDir {
				t.Fatalf("目录必须排在非目录之前：%+v -> %+v", prev, cur)
			}
			if (prev.Kind == EntryDir) == (cur.Kind == EntryDir) {
				pl, cl := strings.ToLower(prev.Name), strings.ToLower(cur.Name)
				if pl > cl || (pl == cl && prev.Name > cur.Name) {
					t.Fatalf("同类条目必须升序排列：%+v -> %+v", prev, cur)
				}
			}
		}
	}
}

// FuzzFileViewPath 用任意字节串驱动路径校验，确保不存在路径穿越或空段绕过。
func FuzzFileViewPath(f *testing.F) {
	for _, seed := range []string{"", "a", "a/b", "../etc/passwd", "a/./b", "/abs", "C:/abs", `a\b`, "a\x00b", "worktrees/demo"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		for _, allowEmpty := range []bool{false, true} {
			got, err := CleanRelPath(raw, allowEmpty)
			want := expectedCleanPathOK(raw, allowEmpty)
			if (err == nil) != want {
				t.Fatalf("CleanRelPath(%q, %v) 判定与参考不一致：%v", raw, allowEmpty, err)
			}
			if err == nil && got != raw {
				t.Fatalf("CleanRelPath(%q, %v) 返回 %q", raw, allowEmpty, got)
			}
		}
	})
}
