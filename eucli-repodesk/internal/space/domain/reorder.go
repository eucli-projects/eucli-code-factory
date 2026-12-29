package domain

import "fmt"

// Reorder 按指定 ID 顺序重排既有登记列表：
// 拒绝重复 ID 与未登记 ID；若并发新增了未出现在 ids 中的既有条目，按原顺序追加到末尾以防丢失。
func Reorder(current []Registration, ids []ID) ([]Registration, error) {
	byID := make(map[ID]Registration, len(current))
	for _, r := range current {
		byID[r.ID] = r
	}

	seen := make(map[ID]struct{}, len(ids))
	out := make([]Registration, 0, len(current))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("重排列表包含重复 ID：%s", id)
		}
		reg, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("仓库或开发空间 %s 未登记", id)
		}
		seen[id] = struct{}{}
		out = append(out, reg)
	}
	for _, r := range current {
		if _, ok := seen[r.ID]; !ok {
			out = append(out, r)
		}
	}
	return out, nil
}
