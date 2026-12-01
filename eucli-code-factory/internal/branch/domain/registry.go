package domain

import (
	"fmt"
	"sort"
)

// Registry 是开发空间的登记表：由 CF 开出、尚未退役的分支。
type Registry struct {
	branches map[string]Name
}

// NewRegistry 返回空登记表。
func NewRegistry() *Registry {
	return &Registry{branches: map[string]Name{}}
}

// Open 登记一个新分支。分支已登记，或实例身份与已登记分支冲突时报错。
func (r *Registry) Open(name Name) error {
	key := name.String()
	if _, ok := r.branches[key]; ok {
		return fmt.Errorf("分支 %s 已登记", key)
	}
	for _, b := range r.branches {
		if b.Instance() == name.Instance() {
			return fmt.Errorf("分支 %s 的实例身份 %s 与已登记的分支 %s 冲突", key, name.Instance(), b)
		}
	}
	r.branches[key] = name
	return nil
}

// Retire 注销分支。
func (r *Registry) Retire(name Name) error {
	key := name.String()
	if _, ok := r.branches[key]; !ok {
		return fmt.Errorf("分支 %s 未登记", key)
	}
	delete(r.branches, key)
	return nil
}

// Has 判断分支是否已登记。
func (r *Registry) Has(name Name) bool {
	_, ok := r.branches[name.String()]
	return ok
}

// Names 返回全部已登记的分支，按分支名排列。
func (r *Registry) Names() []Name {
	out := make([]Name, 0, len(r.branches))
	for _, n := range r.branches {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// RegistryState 是登记表的持久化形态，由基础设施层读写。
type RegistryState struct {
	Branches []string
}

// State 导出登记表的持久化形态，分支按名称排列。
func (r *Registry) State() RegistryState {
	s := RegistryState{Branches: []string{}}
	for _, n := range r.Names() {
		s.Branches = append(s.Branches, n.String())
	}
	return s
}

// RestoreRegistry 从持久化形态恢复登记表，并校验其中的全部约束。
func RestoreRegistry(s RegistryState) (*Registry, error) {
	r := NewRegistry()
	for _, raw := range s.Branches {
		name, err := ParseName(raw)
		if err != nil {
			return nil, fmt.Errorf("登记表损坏：%w", err)
		}
		if err := r.Open(name); err != nil {
			return nil, fmt.Errorf("登记表损坏：%w", err)
		}
	}
	return r, nil
}
