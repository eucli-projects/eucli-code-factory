package app

import (
	"context"
	"fmt"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	space "eucli-code-factory/internal/space/domain"
)

// Deps 汇集合并队列用例依赖的外部能力。
type Deps struct {
	Spaces    Spaces
	Queues    Queues
	Git       Git
	Branches  Branches
	Manifests Manifests
	Tester    Tester
	Now       func() time.Time
}

// Service 实现合并队列用例。
type Service struct {
	d Deps
}

// New 创建合并队列服务。
func New(d Deps) *Service { return &Service{d: d} }

// Queued 是排队的结果。
type Queued struct {
	Branch   string `json:"branch"`
	Commit   string `json:"commit"`
	Position int    `json:"position"` // 在队列中的位置，从 1 起
	Priority bool   `json:"priority,omitempty"`
}

// Enqueue 把分支的当前提交加入合并队列。分支须已登记、工作树在该分支上且干净、没有未登记的例外、
// 当前提交有自测通过记录（D3）；检查与入队在开发空间串行化内一次完成，期间分支不会被退役。
func (s *Service) Enqueue(ctx context.Context, id space.ID, raw string) (Queued, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return Queued{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Queued{}, err
	}
	root := sp.Layout.Root()
	var queued Queued
	err = s.d.Spaces.Serialize(id, func() error {
		commit, err := s.d.Branches.CheckQueueable(ctx, id, name.String())
		if err != nil {
			return fmt.Errorf("分支 %s 不能排队：%w", name, err)
		}
		q, err := s.d.Queues.LoadQueue(root)
		if err != nil {
			return err
		}
		pos, err := q.Enqueue(mergequeue.Item{Branch: name, Commit: commit, Time: s.d.Now()})
		if err != nil {
			return err
		}
		if err := s.d.Queues.SaveQueue(root, q); err != nil {
			return err
		}
		it, _ := q.Item(name)
		queued = Queued{Branch: name.String(), Commit: commit, Position: pos, Priority: it.Priority}
		return nil
	})
	return queued, err
}
