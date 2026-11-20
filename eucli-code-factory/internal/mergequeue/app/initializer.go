// Package app 实现合并队列的用例。
package app

import (
	"context"
	"fmt"

	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	spaceapp "eucli-code-factory/internal/space/app"
)

// Queues 读写合并队列状态。
type Queues interface {
	LoadQueue(root string) (*mergequeue.Queue, error)
	SaveQueue(root string, q *mergequeue.Queue) error
}

// Git 是合并队列用例所需的 git 能力。
type Git interface {
	Head(ctx context.Context, dir string) (string, error)
}

// QueueInitializer 在创建开发空间时写入初始合并队列状态：队列为空，main 位于源码仓库的当前提交。
type QueueInitializer struct {
	Queues Queues
	Git    Git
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
