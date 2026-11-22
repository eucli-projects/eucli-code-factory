package httpapi

import (
	"context"

	"eucli-code-factory/internal/api"
	job "eucli-code-factory/internal/job/domain"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
	space "eucli-code-factory/internal/space/domain"
)

func (s *Server) EnqueueBranch(ctx context.Context, req api.EnqueueBranchRequestObject) (api.EnqueueBranchResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	q, err := s.scheduler.Enqueue(ctx, id, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	resp := api.Queued{Branch: q.Branch, Commit: q.Commit, Position: q.Position}
	if q.Priority {
		p := true
		resp.Priority = &p
	}
	return api.EnqueueBranch200JSONResponse(resp), nil
}

func (s *Server) QueueStatus(_ context.Context, req api.QueueStatusRequestObject) (api.QueueStatusResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	st, err := s.queue.Status(id)
	if err != nil {
		return nil, err
	}
	return api.QueueStatus200JSONResponse(queueStatus(st)), nil
}

func (s *Server) RunRound(_ context.Context, req api.RunRoundRequestObject) (api.RunRoundResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	jobID, err := s.scheduler.RunNow(id)
	if err != nil {
		return nil, err
	}
	j, err := s.jobs.Get(job.ID(jobID))
	if err != nil {
		return nil, err
	}
	resp, err := jobResponse(j)
	return api.RunRound202JSONResponse{JobJSONResponse: resp}, err
}

func queueStatus(st mergequeueapp.QueueStatus) api.QueueStatus {
	out := api.QueueStatus{Main: st.Main, Items: []api.QueueItem{}, Rounds: []api.RoundSummary{}, Rejections: []api.Rejection{}}
	for _, it := range st.Items {
		qi := api.QueueItem{Branch: it.Branch, Commit: it.Commit, Time: it.Time}
		if it.Priority {
			p := true
			qi.Priority = &p
		}
		out.Items = append(out.Items, qi)
	}
	for _, r := range st.Rounds {
		out.Rounds = append(out.Rounds, api.RoundSummary{Number: r.Number, Start: r.Start, End: r.End,
			DurationMs: r.DurationMs, MainBefore: r.MainBefore, MainAfter: r.MainAfter,
			Merged:   append([]string{}, r.Merged...),
			Rejected: branchReasons(r.Rejected), RetireFailures: branchReasons(r.RetireFailures)})
	}
	for _, rj := range st.Rejections {
		item := api.Rejection{Branch: rj.Branch, Round: rj.Round, Time: rj.Time, Reason: rj.Reason}
		if rj.Conflict {
			c := true
			item.Conflict = &c
		}
		out.Rejections = append(out.Rejections, item)
	}
	return out
}

func branchReasons(list []mergequeueapp.BranchReason) []api.BranchReason {
	out := make([]api.BranchReason, 0, len(list))
	for _, br := range list {
		out = append(out, api.BranchReason{Branch: br.Branch, Reason: br.Reason})
	}
	return out
}
