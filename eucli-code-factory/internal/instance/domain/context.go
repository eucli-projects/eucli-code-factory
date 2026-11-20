package domain

import (
	adapter "eucli-code-factory/internal/adapter/domain"
	space "eucli-code-factory/internal/space/domain"
)

// AdapterContext 组装在格子 cell 上调用适配器命令时注入的信息：格子的工作树与运行区、开发空间的共享区（依赖仓库为其中的 deps），
// 身份后缀 suffix，以及第 slot 号槽位上为需要 need 个端口的应用分配的端口段。
func AdapterContext(l space.Layout, cell space.Cell, slot int, suffix Suffix, ports space.PortConfig, need int) (adapter.Context, error) {
	r, err := PortsFor(ports, slot, need)
	if err != nil {
		return adapter.Context{}, err
	}
	return adapter.Context{
		Worktree:  l.Worktree(cell),
		Runtime:   l.Runtime(cell),
		Shared:    l.Shared(),
		Suffix:    suffix.String(),
		PortBase:  r.Base,
		PortCount: r.Count,
	}, nil
}
