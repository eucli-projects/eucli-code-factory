package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

// QueueState 是合并队列的持久化形态，由基础设施层读写。
type QueueState struct {
	Main       string
	Items      []ItemState
	Rounds     []RoundState
	Rejections []RejectionState
}

// ItemState 是排队项的持久化形态。
type ItemState struct {
	Branch   string
	Commit   string
	Time     time.Time
	Priority bool
}

// RoundState 是轮次记录的持久化形态。
type RoundState struct {
	Number         int
	Start, End     time.Time
	MainBefore     string
	MainAfter      string
	Merged         []string
	Rejected       []BranchReasonState
	RetireFailures []BranchReasonState
}

// BranchReasonState 是分支及其原因的持久化形态。
type BranchReasonState struct {
	Branch   string
	Reason   string
	Conflict bool
}

// RejectionState 是分支最近一次退回结果的持久化形态。
type RejectionState struct {
	Branch   string
	Round    int
	Time     time.Time
	Reason   string
	Conflict bool
}

// State 导出合并队列的持久化形态；退回结果按分支名排列。
func (q *Queue) State() QueueState {
	s := QueueState{Main: q.main}
	for _, it := range q.items {
		s.Items = append(s.Items, ItemState{Branch: it.Branch.String(), Commit: it.Commit, Time: it.Time, Priority: it.Priority})
	}
	for _, r := range q.rounds {
		rs := RoundState{Number: r.Number, Start: r.Start, End: r.End, MainBefore: r.MainBefore, MainAfter: r.MainAfter,
			Rejected: reasonStates(r.Rejected), RetireFailures: reasonStates(r.RetireFailures)}
		for _, n := range r.Merged {
			rs.Merged = append(rs.Merged, n.String())
		}
		s.Rounds = append(s.Rounds, rs)
	}
	for _, key := range slices.Sorted(maps.Keys(q.rejections)) {
		rj := q.rejections[key]
		s.Rejections = append(s.Rejections, RejectionState{
			Branch: key, Round: rj.Round, Time: rj.Time, Reason: rj.Reason, Conflict: rj.Conflict,
		})
	}
	return s
}

func reasonStates(list []BranchReason) []BranchReasonState {
	var out []BranchReasonState
	for _, br := range list {
		out = append(out, BranchReasonState{Branch: br.Branch.String(), Reason: br.Reason, Conflict: br.Conflict})
	}
	return out
}

// RestoreQueue 从持久化形态恢复合并队列，并校验其中的全部约束。
func RestoreQueue(s QueueState) (*Queue, error) {
	q, err := restore(s)
	if err != nil {
		return nil, fmt.Errorf("合并队列状态损坏：%w", err)
	}
	return q, nil
}

func restore(s QueueState) (*Queue, error) {
	q, err := NewQueue(s.Main)
	if err != nil {
		return nil, err
	}
	for _, is := range s.Items {
		name, err := branch.ParseName(is.Branch)
		if err != nil {
			return nil, err
		}
		it := Item{Branch: name, Commit: is.Commit, Time: is.Time, Priority: is.Priority}
		if err := it.validate(); err != nil {
			return nil, err
		}
		if _, dup := q.Item(name); dup {
			return nil, fmt.Errorf("分支 %s 已在合并队列中，不能重复排队", name)
		}
		q.items = append(q.items, it)
	}

	if len(s.Rounds) > MaxRounds {
		return nil, fmt.Errorf("轮次记录有 %d 轮，超过保留上限 %d", len(s.Rounds), MaxRounds)
	}
	for i, rs := range s.Rounds {
		r, err := restoreRound(rs)
		if err != nil {
			return nil, err
		}
		if err := r.validate(); err != nil {
			return nil, err
		}
		if i > 0 {
			prev := q.rounds[i-1]
			if r.Number != prev.Number+1 {
				return nil, fmt.Errorf("第 %d 轮之后应为第 %d 轮，实际是第 %d 轮", prev.Number, prev.Number+1, r.Number)
			}
			if r.MainBefore != prev.MainAfter {
				return nil, fmt.Errorf("第 %d 轮开始时的 main %s 与第 %d 轮结束时的 %s 不一致", r.Number, r.MainBefore, prev.Number, prev.MainAfter)
			}
		}
		q.rounds = append(q.rounds, r)
	}
	if n := len(q.rounds); n > 0 && q.rounds[n-1].MainAfter != q.main {
		last := q.rounds[n-1]
		return nil, fmt.Errorf("记录的 main %s 与第 %d 轮结束时的 %s 不一致", q.main, last.Number, last.MainAfter)
	}

	lastRound := q.NextRound() - 1
	for _, rs := range s.Rejections {
		name, err := branch.ParseName(rs.Branch)
		if err != nil {
			return nil, err
		}
		if _, dup := q.rejections[rs.Branch]; dup {
			return nil, fmt.Errorf("分支 %s 有多条退回结果", rs.Branch)
		}
		if rs.Round < 1 || rs.Round > lastRound {
			return nil, fmt.Errorf("分支 %s 的退回结果属于第 %d 轮，超出已有轮次 1–%d", name, rs.Round, lastRound)
		}
		if rs.Time.IsZero() || strings.TrimSpace(rs.Reason) == "" {
			return nil, fmt.Errorf("分支 %s 的退回结果缺少时间或原因", name)
		}
		q.rejections[rs.Branch] = Rejection{Round: rs.Round, Time: rs.Time, Reason: rs.Reason, Conflict: rs.Conflict}
	}
	return q, nil
}

func restoreRound(rs RoundState) (Round, error) {
	r := Round{Number: rs.Number, Start: rs.Start, End: rs.End, MainBefore: rs.MainBefore, MainAfter: rs.MainAfter}
	for _, s := range rs.Merged {
		name, err := branch.ParseName(s)
		if err != nil {
			return Round{}, fmt.Errorf("第 %d 轮：%w", rs.Number, err)
		}
		r.Merged = append(r.Merged, name)
	}
	var err error
	if r.Rejected, err = restoreReasons(rs.Number, rs.Rejected); err != nil {
		return Round{}, err
	}
	if r.RetireFailures, err = restoreReasons(rs.Number, rs.RetireFailures); err != nil {
		return Round{}, err
	}
	return r, nil
}

func restoreReasons(round int, list []BranchReasonState) ([]BranchReason, error) {
	var out []BranchReason
	for _, s := range list {
		name, err := branch.ParseName(s.Branch)
		if err != nil {
			return nil, fmt.Errorf("第 %d 轮：%w", round, err)
		}
		out = append(out, BranchReason{Branch: name, Reason: s.Reason, Conflict: s.Conflict})
	}
	return out, nil
}
