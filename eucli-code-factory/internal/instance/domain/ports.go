package domain

import (
	"fmt"

	space "eucli-code-factory/internal/space/domain"
)

// PortRange 是分配给一个实例的连续端口。
type PortRange struct {
	Base  int
	Count int
}

// PortsFor 计算第 slot 号槽位上、需要 need 个端口的实例的端口段。
func PortsFor(cfg space.PortConfig, slot, need int) (PortRange, error) {
	if slot < 0 || slot >= cfg.Slots {
		return PortRange{}, fmt.Errorf("槽位 %d 超出范围：应在 0 到 %d 之间", slot, cfg.Slots-1)
	}
	if need < 0 {
		return PortRange{}, fmt.Errorf("端口数 %d 不合法：不能为负", need)
	}
	if need > cfg.Step {
		return PortRange{}, fmt.Errorf("应用需要 %d 个端口，超过每个槽位的端口数 %d（ports.step）", need, cfg.Step)
	}
	return PortRange{Base: cfg.Base + slot*cfg.Step, Count: need}, nil
}
