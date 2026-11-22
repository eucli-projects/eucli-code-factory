package store

import (
	"path/filepath"
	"time"

	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	space "eucli-code-factory/internal/space/domain"
)

// QueueFile 是合并队列状态文件名，位于 .eucli-dev-space/registry/。
const QueueFile = "queue.json"

func queuePath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.RegistryDir, QueueFile)
}

type queueJSON struct {
	Main       string          `json:"main"`
	Items      []queueItemJSON `json:"items"`
	Rounds     []roundJSON     `json:"rounds"`
	Rejections []rejectionJSON `json:"rejections"`
}

type queueItemJSON struct {
	Branch   string    `json:"branch"`
	Commit   string    `json:"commit"`
	Time     time.Time `json:"time"`
	Priority bool      `json:"priority,omitempty"`
}

type roundJSON struct {
	Number         int                `json:"number"`
	Start          time.Time          `json:"start"`
	End            time.Time          `json:"end"`
	MainBefore     string             `json:"mainBefore"`
	MainAfter      string             `json:"mainAfter"`
	Merged         []string           `json:"merged"`
	Rejected       []branchReasonJSON `json:"rejected"`
	RetireFailures []branchReasonJSON `json:"retireFailures"`
}

type branchReasonJSON struct {
	Branch   string `json:"branch"`
	Reason   string `json:"reason"`
	Conflict bool   `json:"conflict,omitempty"`
}

type rejectionJSON struct {
	Branch   string    `json:"branch"`
	Round    int       `json:"round"`
	Time     time.Time `json:"time"`
	Reason   string    `json:"reason"`
	Conflict bool      `json:"conflict,omitempty"`
}

// LoadQueue 读取合并队列状态，并校验其中的全部约束。
func (SpaceFiles) LoadQueue(root string) (*mergequeue.Queue, error) {
	var j queueJSON
	if err := readJSON(queuePath(root), &j); err != nil {
		return nil, err
	}
	s := mergequeue.QueueState{Main: j.Main}
	for _, it := range j.Items {
		s.Items = append(s.Items, mergequeue.ItemState{Branch: it.Branch, Commit: it.Commit, Time: it.Time, Priority: it.Priority})
	}
	for _, r := range j.Rounds {
		s.Rounds = append(s.Rounds, mergequeue.RoundState{
			Number: r.Number, Start: r.Start, End: r.End, MainBefore: r.MainBefore, MainAfter: r.MainAfter,
			Merged: r.Merged, Rejected: reasonStates(r.Rejected), RetireFailures: reasonStates(r.RetireFailures),
		})
	}
	for _, rj := range j.Rejections {
		s.Rejections = append(s.Rejections, mergequeue.RejectionState{
			Branch: rj.Branch, Round: rj.Round, Time: rj.Time, Reason: rj.Reason, Conflict: rj.Conflict,
		})
	}
	return mergequeue.RestoreQueue(s)
}

// SaveQueue 写入合并队列状态。
func (SpaceFiles) SaveQueue(root string, q *mergequeue.Queue) error {
	s := q.State()
	j := queueJSON{Main: s.Main, Items: []queueItemJSON{}, Rounds: []roundJSON{}, Rejections: []rejectionJSON{}}
	for _, it := range s.Items {
		j.Items = append(j.Items, queueItemJSON{Branch: it.Branch, Commit: it.Commit, Time: it.Time, Priority: it.Priority})
	}
	for _, r := range s.Rounds {
		j.Rounds = append(j.Rounds, roundJSON{
			Number: r.Number, Start: r.Start, End: r.End, MainBefore: r.MainBefore, MainAfter: r.MainAfter,
			Merged: append([]string{}, r.Merged...), Rejected: reasonJSONs(r.Rejected), RetireFailures: reasonJSONs(r.RetireFailures),
		})
	}
	for _, rj := range s.Rejections {
		j.Rejections = append(j.Rejections, rejectionJSON{
			Branch: rj.Branch, Round: rj.Round, Time: rj.Time, Reason: rj.Reason, Conflict: rj.Conflict,
		})
	}
	return writeJSON(queuePath(root), j)
}

func reasonStates(list []branchReasonJSON) []mergequeue.BranchReasonState {
	var out []mergequeue.BranchReasonState
	for _, br := range list {
		out = append(out, mergequeue.BranchReasonState{Branch: br.Branch, Reason: br.Reason, Conflict: br.Conflict})
	}
	return out
}

func reasonJSONs(list []mergequeue.BranchReasonState) []branchReasonJSON {
	out := []branchReasonJSON{}
	for _, br := range list {
		out = append(out, branchReasonJSON{Branch: br.Branch, Reason: br.Reason, Conflict: br.Conflict})
	}
	return out
}
