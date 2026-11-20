package app

import (
	"context"
	"fmt"

	branch "eucli-code-factory/internal/branch/domain"
	space "eucli-code-factory/internal/space/domain"
)

// RetireGuard 实现分支模块的手动退役检查：在合并队列中的分支参加集成轮，不能手动退役。
// 它在分支模块的串行化内被调用，只读取队列，不进入串行化。
type RetireGuard struct {
	Spaces Spaces
	Queues Queues
}

// CheckRetire 分支在合并队列中时报错。
func (g RetireGuard) CheckRetire(_ context.Context, id space.ID, name branch.Name) error {
	sp, err := g.Spaces.Open(id)
	if err != nil {
		return err
	}
	q, err := g.Queues.LoadQueue(sp.Layout.Root())
	if err != nil {
		return err
	}
	if it, ok := q.Item(name); ok {
		return fmt.Errorf("分支 %s 在合并队列中（排队提交 %s），参加集成轮的分支不能手动退役；请等本轮结束，或等它被退回后再退役",
			name, it.Commit)
	}
	return nil
}
