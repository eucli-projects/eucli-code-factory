package app

import (
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	space "eucli-code-factory/internal/space/domain"
)

// StatusRounds 是状态中显示的最近轮次数。
const StatusRounds = 10

// BranchReason 是一个分支及其原因。
type BranchReason struct {
	Branch string `json:"branch"`
	Reason string `json:"reason"`
}

// RoundSummary 是一轮的摘要。
type RoundSummary struct {
	Number         int            `json:"number"`
	Start          time.Time      `json:"start"`
	End            time.Time      `json:"end"`
	DurationMs     int64          `json:"durationMs"`
	MainBefore     string         `json:"mainBefore"`
	MainAfter      string         `json:"mainAfter"`
	Merged         []string       `json:"merged"`
	Rejected       []BranchReason `json:"rejected"`
	RetireFailures []BranchReason `json:"retireFailures"`
}

func summarizeRound(r mergequeue.Round) RoundSummary {
	return RoundSummary{Number: r.Number, Start: r.Start, End: r.End, DurationMs: r.Duration().Milliseconds(),
		MainBefore: r.MainBefore, MainAfter: r.MainAfter, Merged: names(r.Merged),
		Rejected: reasons(r.Rejected), RetireFailures: reasons(r.RetireFailures)}
}

func names(list []branch.Name) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = n.String()
	}
	return out
}

func reasons(list []mergequeue.BranchReason) []BranchReason {
	out := make([]BranchReason, len(list))
	for i, br := range list {
		out[i] = BranchReason{Branch: br.Branch.String(), Reason: br.Reason}
	}
	return out
}

// QueueItem 是一个排队项。
type QueueItem struct {
	Branch   string    `json:"branch"`
	Commit   string    `json:"commit"`
	Time     time.Time `json:"time"`
	Priority bool      `json:"priority,omitempty"`
}

// Rejection 是分支最近一次被退回的结果。
type Rejection struct {
	Branch   string    `json:"branch"`
	Round    int       `json:"round"`
	Time     time.Time `json:"time"`
	Reason   string    `json:"reason"`
	Conflict bool      `json:"conflict,omitempty"`
}

// QueueStatus 是合并队列的状态。
type QueueStatus struct {
	Main       string         `json:"main"`       // 合并队列记录的 main 提交号
	Items      []QueueItem    `json:"items"`      // 按排队先后排列
	Rounds     []RoundSummary `json:"rounds"`     // 最近 StatusRounds 轮，按轮次号递增排列
	Rejections []Rejection    `json:"rejections"` // 各分支最近一次退回结果，按分支名排列
}

// Pending 判断合并队列中是否有排队的分支。
func (s *Service) Pending(id space.ID) (bool, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return false, err
	}
	q, err := s.d.Queues.LoadQueue(sp.Layout.Root())
	if err != nil {
		return false, err
	}
	return len(q.Items()) > 0, nil
}

// Status 返回合并队列的状态。
func (s *Service) Status(id space.ID) (QueueStatus, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return QueueStatus{}, err
	}
	q, err := s.d.Queues.LoadQueue(sp.Layout.Root())
	if err != nil {
		return QueueStatus{}, err
	}
	st := QueueStatus{Main: q.Main(), Items: []QueueItem{}, Rounds: []RoundSummary{}, Rejections: []Rejection{}}
	for _, it := range q.Items() {
		st.Items = append(st.Items, QueueItem{Branch: it.Branch.String(), Commit: it.Commit, Time: it.Time, Priority: it.Priority})
	}
	rounds := q.Rounds()
	for _, r := range rounds[max(0, len(rounds)-StatusRounds):] {
		st.Rounds = append(st.Rounds, summarizeRound(r))
	}
	for _, rj := range q.State().Rejections {
		st.Rejections = append(st.Rejections, Rejection{
			Branch: rj.Branch, Round: rj.Round, Time: rj.Time, Reason: rj.Reason, Conflict: rj.Conflict,
		})
	}
	return st, nil
}
