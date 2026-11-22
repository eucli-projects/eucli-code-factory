package main

import (
	"context"
	"errors"

	jobapp "eucli-code-factory/internal/job/app"
	job "eucli-code-factory/internal/job/domain"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
	space "eucli-code-factory/internal/space/domain"
)

// roundJobs 把作业管理适配为合并队列提交一轮所需的能力：一轮是开发空间上的 round 作业，对象为空。
type roundJobs struct {
	jobs *jobapp.Manager
}

var _ mergequeueapp.RoundJobs = roundJobs{}

// SubmitRound 把 run 提交为 round 作业。与进行中的作业冲突（如同一开发空间的 round 作业）时返回 *mergequeueapp.BusyError。
func (r roundJobs) SubmitRound(id space.ID, run func(ctx context.Context) (any, error)) (string, error) {
	j, err := r.jobs.Submit(job.KindRound, id.String(), "", run)
	var conflict *job.ConflictError
	if errors.As(err, &conflict) {
		return "", &mergequeueapp.BusyError{JobID: string(conflict.Active.ID), Kind: string(conflict.Active.Kind)}
	}
	if err != nil {
		return "", err
	}
	return string(j.ID), nil
}

// AwaitJob 等待作业结束，返回它是否成功。
func (r roundJobs) AwaitJob(ctx context.Context, jobID string) (bool, error) {
	j, err := r.jobs.Await(ctx, job.ID(jobID))
	if err != nil {
		return false, err
	}
	return j.State == job.StateSucceeded, nil
}
