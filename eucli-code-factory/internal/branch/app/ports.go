package app

import (
	"context"
	"fmt"
	"sort"

	space "eucli-code-factory/internal/space/domain"
)

// PortChange 是刷新时一个端口的变化：Old 为 0 表示新增，New 为 0 表示释放。
type PortChange struct {
	Name string
	Old  int
	New  int
}

// Refreshed 是刷新端口的结果。
type Refreshed struct {
	Branch  string
	Ports   map[string]int
	Changes []PortChange
	Files   []string
}

// RefreshPorts 刷新单个分支的端口：以分支工作树当前的适配器为准，保留仍空闲的端口，换掉被占用的，
// 补齐缺少的，释放不再使用的，然后按适配器重新改写文件。只作用于这一个分支。
func (s *Service) RefreshPorts(ctx context.Context, id space.ID, raw string) (Refreshed, error) {
	name, sp, reg, err := s.load(id, raw)
	if err != nil {
		return Refreshed{}, err
	}
	if !reg.Has(name) {
		return Refreshed{}, fmt.Errorf("分支 %s 未登记", name)
	}
	wt := sp.Layout.Worktree(name.Cell())
	if err := s.onBranch(ctx, wt, name); err != nil {
		return Refreshed{}, err
	}
	plan, err := s.planInWorktree(wt)
	if err != nil {
		return Refreshed{}, err
	}
	var out Refreshed
	err = s.d.Spaces.Serialize(id, func() error {
		before, err := s.d.Ports.Of(id.String(), name.String())
		if err != nil {
			return err
		}
		after, err := s.d.Ports.Ensure(id.String(), name.String(), plan.PortNames())
		if err != nil {
			return err
		}
		writes, err := plan.Render(vars(name, after))
		if err != nil {
			return err
		}
		if err := s.d.Adapter.Write(wt, writes); err != nil {
			return fmt.Errorf("端口已更新为 %v，但改写文件失败：%w", after, err)
		}
		out = Refreshed{Branch: name.String(), Ports: after, Changes: diff(before, after), Files: paths(writes)}
		return nil
	})
	if err != nil {
		return Refreshed{}, err
	}
	return out, nil
}

func diff(before, after map[string]int) []PortChange {
	names := map[string]bool{}
	for n := range before {
		names[n] = true
	}
	for n := range after {
		names[n] = true
	}
	changes := []PortChange{}
	for n := range names {
		if before[n] != after[n] {
			changes = append(changes, PortChange{Name: n, Old: before[n], New: after[n]})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Name < changes[j].Name })
	return changes
}
