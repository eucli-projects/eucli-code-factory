// Package domain 定义全局端口分配：端口按开发空间与分支归属，跨全部开发空间唯一。
package domain

import (
	"fmt"
	"sort"
)

const maxPort = 65535

// Range 是可分配的端口范围（含两端）。
type Range struct {
	From int
	To   int
}

// DefaultRange 返回缺省的分配范围：避开 1024 以下的系统端口与 Windows 动态端口段（49152 起）。
func DefaultRange() Range { return Range{From: 20000, To: 29999} }

// Validate 校验端口范围。
func (r Range) Validate() error {
	if r.From < 1024 || r.To > maxPort || r.From > r.To {
		return fmt.Errorf("端口范围 %d-%d 不合法：应满足 1024 ≤ from ≤ to ≤ %d", r.From, r.To, maxPort)
	}
	return nil
}

// Owner 是端口的归属：某个开发空间里的某个分支。
type Owner struct {
	Space  string
	Branch string
}

func (o Owner) String() string { return o.Space + "/" + o.Branch }

// Allocation 是一条端口分配：Owner 下名为 Name 的端口是 Port。
type Allocation struct {
	Owner Owner
	Name  string
	Port  int
}

// Table 是全局端口分配表。
type Table struct {
	items []Allocation
}

// NewTable 返回空分配表。
func NewTable() *Table { return &Table{} }

// Of 返回 owner 名下的端口，键为端口名。
func (t *Table) Of(owner Owner) map[string]int {
	out := map[string]int{}
	for _, a := range t.items {
		if a.Owner == owner {
			out[a.Name] = a.Port
		}
	}
	return out
}

// OfSpace 返回开发空间名下全部分支的端口：分支名 → 端口名 → 端口。
func (t *Table) OfSpace(space string) map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, a := range t.items {
		if a.Owner.Space != space {
			continue
		}
		if out[a.Owner.Branch] == nil {
			out[a.Owner.Branch] = map[string]int{}
		}
		out[a.Owner.Branch][a.Name] = a.Port
	}
	return out
}

// Ensure 让 owner 名下恰好拥有 names 这些端口：已有且 usable 为真的保留；已有但 usable 为假的换新；
// 缺少的新分配；不在 names 中的释放。新端口在 r 内按从小到大取第一个既未分配、又 usable 的端口。
// 失败时分配表保持不变。
func (t *Table) Ensure(owner Owner, names []string, r Range, usable func(port int) bool) (map[string]int, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, n := range names {
		if n == "" {
			return nil, fmt.Errorf("端口名不能为空")
		}
		want[n] = true
	}

	next := make([]Allocation, 0, len(t.items)+len(names))
	taken := map[int]bool{}
	kept := map[string]int{}
	for _, a := range t.items {
		if a.Owner == owner {
			if !want[a.Name] || !usable(a.Port) {
				continue
			}
			kept[a.Name] = a.Port
		}
		next = append(next, a)
		taken[a.Port] = true
	}

	missing := make([]string, 0, len(want))
	for n := range want {
		if _, ok := kept[n]; !ok {
			missing = append(missing, n)
		}
	}
	sort.Strings(missing)
	candidate := r.From
	for _, n := range missing {
		for ; candidate <= r.To && (taken[candidate] || !usable(candidate)); candidate++ {
		}
		if candidate > r.To {
			return nil, fmt.Errorf("端口范围 %d-%d 内已没有可用端口，无法为 %s 分配端口 %s", r.From, r.To, owner, n)
		}
		next = append(next, Allocation{Owner: owner, Name: n, Port: candidate})
		taken[candidate] = true
		kept[n] = candidate
		candidate++
	}

	t.items = next
	t.sort()
	return kept, nil
}

// Release 释放 owner 名下的全部端口，返回被释放的端口。
func (t *Table) Release(owner Owner) map[string]int {
	released := map[string]int{}
	kept := t.items[:0]
	for _, a := range t.items {
		if a.Owner == owner {
			released[a.Name] = a.Port
			continue
		}
		kept = append(kept, a)
	}
	t.items = kept
	return released
}

func (t *Table) sort() {
	sort.Slice(t.items, func(i, j int) bool { return t.items[i].Port < t.items[j].Port })
}

// State 导出分配表的持久化形态，按端口排列。
func (t *Table) State() []Allocation {
	return append([]Allocation(nil), t.items...)
}

// RestoreTable 从持久化形态恢复分配表，并校验其中的全部约束。
func RestoreTable(items []Allocation) (*Table, error) {
	t := NewTable()
	ports := map[int]Allocation{}
	names := map[Owner]map[string]bool{}
	for _, a := range items {
		if a.Owner.Space == "" || a.Owner.Branch == "" || a.Name == "" {
			return nil, fmt.Errorf("端口分配表损坏：存在缺少开发空间、分支或端口名的记录")
		}
		if a.Port < 1 || a.Port > maxPort {
			return nil, fmt.Errorf("端口分配表损坏：%s 的端口 %s 为 %d，超出 1-%d", a.Owner, a.Name, a.Port, maxPort)
		}
		if other, dup := ports[a.Port]; dup {
			return nil, fmt.Errorf("端口分配表损坏：端口 %d 同时分配给 %s 与 %s", a.Port, other.Owner, a.Owner)
		}
		if names[a.Owner] == nil {
			names[a.Owner] = map[string]bool{}
		}
		if names[a.Owner][a.Name] {
			return nil, fmt.Errorf("端口分配表损坏：%s 的端口名 %s 重复", a.Owner, a.Name)
		}
		ports[a.Port] = a
		names[a.Owner][a.Name] = true
		t.items = append(t.items, a)
	}
	t.sort()
	return t, nil
}
