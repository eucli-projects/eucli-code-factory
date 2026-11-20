package app

import (
	"context"
	"fmt"

	adapter "eucli-code-factory/internal/adapter/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	seedapp "eucli-code-factory/internal/seed/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// Queues 读写合并队列状态。
type Queues interface {
	LoadQueue(root string) (*mergequeue.Queue, error)
	SaveQueue(root string, q *mergequeue.Queue) error
}

// HeadReader 读取仓库当前提交，创建开发空间时用来记录 main 的位置。
type HeadReader interface {
	Head(ctx context.Context, dir string) (string, error)
}

// Git 是执行一轮所需的 git 能力。
type Git interface {
	CurrentBranch(ctx context.Context, dir string) (string, error)
	BranchExists(ctx context.Context, repo, branch string) (bool, error)
	// ResolveCommit 把引用解析为完整提交号。
	ResolveCommit(ctx context.Context, repo, ref string) (string, error)
	// ResetHard 把 dir 的当前分支、暂存区与工作树重置到 commit。
	ResetHard(ctx context.Context, dir, commit string) error
	// Clean 删除 dir 中未跟踪的文件与目录，保留被忽略的。
	Clean(ctx context.Context, dir string) error
	// Merge 在 dir 上以 eucli-cfd 身份执行 merge --no-ff，提交说明为 message。
	// 成功时返回合并后的提交号（commit 已包含在当前提交中时返回原提交号）、conflicts 为空；
	// 发生冲突时合并已中止、工作树已恢复，返回冲突文件（非空），err 为 nil；其他失败返回 err。
	Merge(ctx context.Context, dir, commit, message string) (head string, conflicts []string, err error)
	// FastForward 把 dir 的当前分支快进到 commit，不能快进时报错。
	FastForward(ctx context.Context, dir, commit string) error
}

// Spaces 打开开发空间，并串行化修改登记表与合并队列状态的操作。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
	Serialize(id space.ID, fn func() error) error
}

// Branches 是合并队列所需的分支用例。
type Branches interface {
	// CheckQueueable 检查分支能否排队，返回可排队的提交号。只读取，可在串行化内调用。
	CheckQueueable(ctx context.Context, id space.ID, name string) (string, error)
	// RetireMerged 退役已进入 main 的分支。自行进入串行化，不能在串行化内调用。
	RetireMerged(ctx context.Context, id space.ID, name string) error
}

// Manifests 读取工作树中的适配器清单。
type Manifests interface {
	LoadManifest(worktree string) (adapter.Manifest, error)
}

// Tester 执行实例测试。
type Tester interface {
	Run(ctx context.Context, m adapter.Manifest, c adapter.Context) error
}

// Seeds 在 main 前进后用 main 更新种子（D16、D23）。
type Seeds interface {
	Update(ctx context.Context, id space.ID) (seedapp.UpdateResult, error)
}

// RoundJobs 把一轮作为作业在后台执行。
type RoundJobs interface {
	// SubmitRound 把 run 提交为开发空间 id 的 round 作业并在后台执行，返回作业号。
	// 该开发空间有与一轮互斥的作业（如种子更新）正在进行时返回 *BusyError。
	SubmitRound(id space.ID, run func(ctx context.Context) (any, error)) (string, error)
	// AwaitJob 等待作业结束，返回它是否成功；ctx 先结束时返回 ctx 的错误。
	AwaitJob(ctx context.Context, jobID string) (bool, error)
}

// BusyError 表示开发空间中有与一轮互斥的作业正在进行，一轮要等它结束后才能提交。
type BusyError struct {
	JobID string
	Kind  string // 该作业的类型
}

func (e *BusyError) Error() string {
	return fmt.Sprintf("开发空间中有与一轮互斥的 %s 作业 %s 正在进行", e.Kind, e.JobID)
}
