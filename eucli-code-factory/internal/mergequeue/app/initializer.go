// Package app 实现合并队列的用例：排队、执行一轮、查看状态，以及创建开发空间时写入初始状态。
package app

import (
	"context"
	"fmt"

	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	spaceapp "eucli-code-factory/internal/space/app"
)

// QueueInitializer 在创建开发空间时写入初始合并队列状态：队列为空，main 位于源码仓库的当前提交。
type QueueInitializer struct {
	Queues Queues
	Git    HeadReader
}

// InitSpace 为新建的开发空间写入初始合并队列状态。
func (i QueueInitializer) InitSpace(ctx context.Context, sp spaceapp.Space) error {
	head, err := i.Git.Head(ctx, sp.Layout.SourceRepo())
	if err != nil {
		return fmt.Errorf("无法取得源码仓库的当前提交：%w", err)
	}
	q, err := mergequeue.NewQueue(head)
	if err != nil {
		return err
	}
	return i.Queues.SaveQueue(sp.Layout.Root(), q)
}
