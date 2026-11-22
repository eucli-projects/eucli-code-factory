// Package domain 定义合并队列：排队项、main 位置、轮次记录，以及定位问题分支的算法。
package domain

import (
	"fmt"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

// Item 是队列中的一个排队项。
type Item struct {
	Branch   branch.Name
	Commit   string // 排队时的提交号
	Time     time.Time
	Priority bool // 因上一轮叠加冲突退回重排而获得优先置顶资格
}

func (it Item) validate() error {
	if err := branch.ValidateCommit(it.Commit); err != nil {
		return fmt.Errorf("分支 %s 的排队提交号不合法：%w", it.Branch, err)
	}
	if it.Time.IsZero() {
		return fmt.Errorf("分支 %s 的排队项缺少排队时间", it.Branch)
	}
	return nil
}

// Rejection 是分支最近一次被退回的结果。
type Rejection struct {
	Round    int       // 退回发生的轮次
	Time     time.Time // 该轮结束时间
	Reason   string
	Conflict bool // 是否因叠加冲突被退回（重排时优先置顶）
}

// Queue 是开发空间的合并队列：排队项（按排队先后）、main 位置、最近的轮次记录，
// 以及各分支最近一次被退回的结果。
type Queue struct {
	main       string
	items      []Item
	rounds     []Round // 按轮次号递增，最多 MaxRounds 轮
	rejections map[string]Rejection
}

// NewQueue 返回空队列，main 位于 main 提交号。
func NewQueue(main string) (*Queue, error) {
	if err := branch.ValidateCommit(main); err != nil {
		return nil, fmt.Errorf("main 的提交号不合法：%w", err)
	}
	return &Queue{main: main, rejections: map[string]Rejection{}}, nil
}

// Enqueue 把分支加入合并队列，返回 1 起的队列位置。同一分支不能重复排队。
// 若该分支最近一次退回是因为叠加冲突，自动赋予 Priority 并插入到普通新排队分支之前（多个优先分支间按重排先后排列）。
func (q *Queue) Enqueue(it Item) (int, error) {
	if err := it.validate(); err != nil {
		return 0, err
	}
	if _, ok := q.Item(it.Branch); ok {
		return 0, fmt.Errorf("分支 %s 已在合并队列中，不能重复排队", it.Branch)
	}
	if rj, ok := q.rejections[it.Branch.String()]; ok && rj.Conflict {
		it.Priority = true
	}
	if it.Priority {
		idx := len(q.items)
		for i, cur := range q.items {
			if !cur.Priority {
				idx = i
				break
			}
		}
		q.items = append(q.items, Item{})
		copy(q.items[idx+1:], q.items[idx:])
		q.items[idx] = it
		return idx + 1, nil
	}
	q.items = append(q.items, it)
	return len(q.items), nil
}

func (q *Queue) removeItem(key string) {
	for i, it := range q.items {
		if it.Branch.String() == key {
			q.items = append(q.items[:i:i], q.items[i+1:]...)
			return
		}
	}
}

// Item 查询分支的排队项。
func (q *Queue) Item(name branch.Name) (Item, bool) {
	for _, it := range q.items {
		if it.Branch.String() == name.String() {
			return it, true
		}
	}
	return Item{}, false
}

// Items 返回全部排队项，按排队先后排列。
func (q *Queue) Items() []Item { return append([]Item(nil), q.items...) }

// Main 返回记录的 main 提交号。
func (q *Queue) Main() string { return q.main }

// CheckMain 核对 main 的实际提交号与记录是否一致。
func (q *Queue) CheckMain(actual string) error {
	if actual != q.main {
		return &MainMovedError{Recorded: q.main, Actual: actual}
	}
	return nil
}

// LastRejection 返回分支最近一次被退回的结果。
func (q *Queue) LastRejection(name branch.Name) (Rejection, bool) {
	r, ok := q.rejections[name.String()]
	return r, ok
}

// MainMovedError 表示 main 被合并队列以外的途径移动。
type MainMovedError struct {
	Recorded string
	Actual   string
}

func (e *MainMovedError) Error() string {
	return fmt.Sprintf("main 被其他途径移动：合并队列记录的位置是 %s，实际是 %s；main 只能由合并队列前进，请把 main 恢复到 %s",
		e.Recorded, e.Actual, e.Recorded)
}
