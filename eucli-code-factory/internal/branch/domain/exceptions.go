package domain

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Exception 是一条登记在适配器清单中的例外。
type Exception struct {
	Pattern string // 相对工作树根，以 / 分隔；* 与 ? 只匹配一层，** 匹配零层或多层
	Reason  string
}

// NewException 校验例外的路径模式与原因。
func NewException(pattern, reason string) (Exception, error) {
	if strings.TrimSpace(reason) == "" {
		return Exception{}, fmt.Errorf("例外 %q 缺少 reason", pattern)
	}
	if pattern == "" || strings.HasPrefix(pattern, "/") || strings.Contains(pattern, `\`) {
		return Exception{}, fmt.Errorf("例外路径 %q 不合法：应为相对工作树根、以 / 分隔的路径", pattern)
	}
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return Exception{}, fmt.Errorf("例外路径 %q 不合法：含有空段、. 或 ..", pattern)
		}
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return Exception{}, fmt.Errorf("例外路径 %q 中的 %q 不是合法的通配模式", pattern, seg)
		}
	}
	return Exception{Pattern: pattern, Reason: reason}, nil
}

// Unregistered 返回没有被任何例外覆盖的路径，按字典序排列。
// ignored 是工作树中被 .gitignore 忽略、且实际存在的路径（相对工作树根，以 / 分隔，目录可带结尾 /）。
// 路径本身或它的任一上级目录与某条例外匹配，即视为已登记。
func Unregistered(ignored []string, exceptions []Exception) []string {
	var out []string
	for _, p := range ignored {
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			continue
		}
		if !covered(strings.Split(p, "/"), exceptions) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func covered(segs []string, exceptions []Exception) bool {
	for _, e := range exceptions {
		pat := strings.Split(e.Pattern, "/")
		for i := 1; i <= len(segs); i++ {
			if matchSegments(pat, segs[:i]) {
				return true
			}
		}
	}
	return false
}

func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchSegments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	// 模式已在 NewException 中校验，这里不会出错。
	ok, _ := path.Match(pat[0], segs[0])
	return ok && matchSegments(pat[1:], segs[1:])
}
