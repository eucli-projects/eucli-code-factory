package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

// MaxRounds 是保留的轮次记录数量。
const MaxRounds = 50

// BranchReason 是一个分支及其原因，用于退回与退役失败。
type BranchReason struct {
	Branch   branch.Name
	Reason   string
	Conflict bool // 是否因叠加冲突被退回
}

// Round 是一轮合并的记录。
type Round struct {
	Number         int // 从 1 起递增
	Start, End     time.Time
	MainBefore     string         // 本轮开始时 main 的提交号
	MainAfter      string         // 本轮结束时 main 的提交号；没有分支进入 main 时与 MainBefore 相同
	Merged         []branch.Name  // 进入 main 的分支，按叠加顺序
	Rejected       []BranchReason // 退回的分支及原因
	RetireFailures []BranchReason // 进入 main 后退役失败的分支及原因
}

// Duration 返回本轮耗时。
func (r Round) Duration() time.Duration { return r.End.Sub(r.Start) }

func (r Round) clone() Round {
	r.Merged = append([]branch.Name(nil), r.Merged...)
	r.Rejected = append([]BranchReason(nil), r.Rejected...)
	r.RetireFailures = append([]BranchReason(nil), r.RetireFailures...)
	return r
}

// processed 返回本轮处理过的分支：进入 main 的与退回的。
func (r Round) processed() []branch.Name {
	out := append([]branch.Name(nil), r.Merged...)
	for _, rj := range r.Rejected {
		out = append(out, rj.Branch)
	}
	return out
}

func (r Round) validate() error {
	if err := r.check(); err != nil {
		return fmt.Errorf("第 %d 轮的记录不合法：%w", r.Number, err)
	}
	return nil
}

func (r Round) check() error {
	if r.Number < 1 {
		return errors.New("轮次号应从 1 起")
	}
	if r.Start.IsZero() || r.End.IsZero() {
		return errors.New("缺少开始或结束时间")
	}
	if r.End.Before(r.Start) {
		return errors.New("结束时间早于开始时间")
	}
	if err := branch.ValidateCommit(r.MainBefore); err != nil {
		return fmt.Errorf("main 前提交号：%w", err)
	}
	if err := branch.ValidateCommit(r.MainAfter); err != nil {
		return fmt.Errorf("main 后提交号：%w", err)
	}
	if (len(r.Merged) == 0) != (r.MainAfter == r.MainBefore) {
		return errors.New("main 应当在且仅在有分支进入时前进")
	}
	if len(r.processed()) == 0 {
		return errors.New("一轮至少处理一个分支")
	}
	seen := map[string]bool{}
	for _, n := range r.processed() {
		if seen[n.String()] {
			return fmt.Errorf("分支 %s 出现多次", n)
		}
		seen[n.String()] = true
	}
	merged := map[string]bool{}
	for _, n := range r.Merged {
		merged[n.String()] = true
	}
	for _, rj := range r.Rejected {
		if strings.TrimSpace(rj.Reason) == "" {
			return fmt.Errorf("退回的分支 %s 缺少原因", rj.Branch)
		}
	}
	failed := map[string]bool{}
	for _, f := range r.RetireFailures {
		if !merged[f.Branch.String()] {
			return fmt.Errorf("退役失败的分支 %s 不在进入 main 的分支中", f.Branch)
		}
		if failed[f.Branch.String()] {
			return fmt.Errorf("退役失败的分支 %s 出现多次", f.Branch)
		}
		if strings.TrimSpace(f.Reason) == "" {
			return fmt.Errorf("退役失败的分支 %s 缺少原因", f.Branch)
		}
		failed[f.Branch.String()] = true
	}
	return nil
}

// NextRound 返回下一轮的轮次号。
func (q *Queue) NextRound() int {
	if len(q.rounds) == 0 {
		return 1
	}
	return q.rounds[len(q.rounds)-1].Number + 1
}

// Rounds 返回保留的轮次记录，按轮次号递增排列。
func (q *Queue) Rounds() []Round {
	out := make([]Round, len(q.rounds))
	for i, r := range q.rounds {
		out[i] = r.clone()
	}
	return out
}

// RecordRound 写入一轮的结果：本轮处理过的分支移出队列，main 前进到 MainAfter，
// 记录被退回分支的最近一次退回结果，只保留最近 MaxRounds 轮。
func (q *Queue) RecordRound(r Round) error {
	if next := q.NextRound(); r.Number != next {
		return fmt.Errorf("第 %d 轮的记录不合法：下一轮应为第 %d 轮", r.Number, next)
	}
	if err := r.validate(); err != nil {
		return err
	}
	if r.MainBefore != q.main {
		return fmt.Errorf("第 %d 轮开始时 main 位于 %s，与合并队列记录的 %s 不符", r.Number, r.MainBefore, q.main)
	}
	for _, n := range r.processed() {
		if _, ok := q.Item(n); !ok {
			return fmt.Errorf("第 %d 轮处理的分支 %s 不在合并队列中", r.Number, n)
		}
	}

	for _, n := range r.processed() {
		q.removeItem(n.String())
	}
	for _, n := range r.Merged {
		delete(q.rejections, n.String())
	}
	for _, rj := range r.Rejected {
		q.rejections[rj.Branch.String()] = Rejection{Round: r.Number, Time: r.End, Reason: rj.Reason, Conflict: rj.Conflict}
	}
	q.main = r.MainAfter
	q.rounds = append(q.rounds, r.clone())
	if extra := len(q.rounds) - MaxRounds; extra > 0 {
		q.rounds = append([]Round(nil), q.rounds[extra:]...)
	}
	return nil
}
