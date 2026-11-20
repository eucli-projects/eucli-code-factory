package main

import (
	"context"
	"errors"

	"eucli-code-factory/internal/infra/git"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
)

// queueGit 把 git 客户端适配为合并队列所需的 git 能力：合并冲突以冲突文件列表返回，而不是错误。
type queueGit struct {
	*git.Client
}

var _ mergequeueapp.Git = queueGit{}

// Merge 执行 merge --no-ff；发生冲突时返回冲突文件，此时合并已中止。
func (g queueGit) Merge(ctx context.Context, dir, commit, message string) (string, []string, error) {
	head, err := g.Client.Merge(ctx, dir, commit, message)
	var conflict *git.MergeConflictError
	if errors.As(err, &conflict) {
		return "", conflict.Files, nil
	}
	return head, nil, err
}
