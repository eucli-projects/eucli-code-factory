package domain

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

func randomHex(r *rand.Rand, n int) string {
	const digits = "0123456789abcdef"
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		b.WriteByte(digits[r.Intn(len(digits))])
	}
	return b.String()
}

func randomBranch(r *rand.Rand) string {
	prefixes := []string{"main", "feat", "fix", "release", "001-task", "chore"}
	topics := []string{"alpha", "beta", "gamma", "delta", "ui", "api", "core"}
	if r.Intn(3) == 0 {
		return prefixes[r.Intn(len(prefixes))]
	}
	return prefixes[r.Intn(len(prefixes))] + "/" + topics[r.Intn(len(topics))]
}

func TestPropertyIDRoundTrip(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 500; i++ {
		var raw [IDBytes]byte
		for j := range raw {
			raw[j] = byte(r.Intn(256))
		}
		id := NewID(raw)
		parsed, err := ParseID(id.String())
		if err != nil {
			t.Fatalf("NewID 生成的 %q 应能被 ParseID 解析：%v", id, err)
		}
		if parsed != id {
			t.Fatalf("ParseID 往返不一致：%q != %q", parsed, id)
		}
	}
}

func TestPropertyBuildTargetsInvariants(t *testing.T) {
	r := newPropertyRand()
	for iter := 0; iter < 500; iter++ {
		mainBranch := randomBranch(r)
		mainHead := randomHex(r, 40)
		wts := []WorktreeInfo{{
			Path:   filepath.Join("/repo", "main"),
			Main:   true,
			Branch: mainBranch,
			Head:   mainHead,
			Exists: true,
		}}

		extraWTs := r.Intn(7)
		seenBranch := map[string]bool{mainBranch: true}
		for i := 0; i < extraWTs; i++ {
			detached := r.Intn(3) == 0
			head := randomHex(r, 40)
			exists := r.Intn(4) != 0
			br := ""
			if !detached {
				cand := randomBranch(r)
				if seenBranch[cand] {
					cand = fmt.Sprintf("wt-%d/%s", i, cand)
				}
				seenBranch[cand] = true
				br = cand
			}
			wts = append(wts, WorktreeInfo{
				Path:     filepath.Join("/repo", "wt", fmt.Sprintf("d-%d", i)),
				Branch:   br,
				Detached: detached,
				Head:     head,
				Exists:   exists,
			})
		}

		locals := map[string]string{mainBranch: mainHead}
		extraLocals := r.Intn(7)
		for i := 0; i < extraLocals; i++ {
			locals[randomBranch(r)] = randomHex(r, 40)
		}

		gotMain, gotCommit, targets, _ := BuildTargets("/repo/.git", wts, locals)
		if gotMain != mainBranch || gotCommit != mainHead {
			t.Fatalf("主分支结果不一致：got=(%q,%q) want=(%q,%q)", gotMain, gotCommit, mainBranch, mainHead)
		}
		if len(targets) == 0 || !targets[0].Main {
			t.Fatalf("主工作树必须位于首位：%+v", targets)
		}
		names := map[string]bool{}
		for _, tgt := range targets {
			if tgt.Name == "" {
				t.Fatalf("目标名称不得为空：%+v", tgt)
			}
			if names[tgt.Name] {
				t.Fatalf("目标名称重复：%q（全部：%+v）", tgt.Name, targets)
			}
			names[tgt.Name] = true
			if tgt.CheckedOut && tgt.Worktree == "" {
				t.Fatalf("已检出目标必须带 Worktree：%+v", tgt)
			}
			if !tgt.CheckedOut && tgt.Worktree != "" {
				t.Fatalf("未检出目标不应带 Worktree：%+v", tgt)
			}
		}
		for b := range locals {
			if !names[b] {
				t.Fatalf("本地分支 %q 未出现在目标清单中", b)
			}
		}
	}
}

func FuzzSpaceID(f *testing.F) {
	f.Add("0123456789abcdef")
	f.Add("")
	f.Add("0123456789ABCDEF")
	f.Fuzz(func(t *testing.T, raw string) {
		id, err := ParseID(raw)
		if err == nil && id.String() != raw {
			t.Fatalf("ParseID 改变了合法输入：%q -> %q", raw, id)
		}
	})
}
