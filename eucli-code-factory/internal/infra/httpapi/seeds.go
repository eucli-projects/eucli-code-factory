package httpapi

import (
	"context"

	"eucli-code-factory/internal/api"
	job "eucli-code-factory/internal/job/domain"
	seedapp "eucli-code-factory/internal/seed/app"
	space "eucli-code-factory/internal/space/domain"
)

func (s *Server) ListSeeds(_ context.Context, req api.ListSeedsRequestObject) (api.ListSeedsResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	list, err := s.seeds.List(id)
	if err != nil {
		return nil, err
	}
	return api.ListSeeds200JSONResponse(seedList(list)), nil
}

// UpdateSeeds 把种子更新提交为开发空间上的 seed 作业，与同一开发空间的 round 作业互斥。
func (s *Server) UpdateSeeds(_ context.Context, req api.UpdateSeedsRequestObject) (api.UpdateSeedsResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	j, err := s.jobs.Submit(job.KindSeed, id.String(), "", func(ctx context.Context) (any, error) {
		return s.seeds.Update(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	resp, err := jobResponse(j)
	return api.UpdateSeeds202JSONResponse{JobJSONResponse: resp}, err
}

// RebuildSeeds 把种子从零重铸提交为开发空间上的 seed 作业，与同一开发空间的 round 及 seed 作业互斥。
func (s *Server) RebuildSeeds(_ context.Context, req api.RebuildSeedsRequestObject) (api.RebuildSeedsResponseObject, error) {
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	j, err := s.jobs.Submit(job.KindSeed, id.String(), "", func(ctx context.Context) (any, error) {
		return s.seeds.Rebuild(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	resp, err := jobResponse(j)
	return api.RebuildSeeds202JSONResponse{JobJSONResponse: resp}, err
}

func seedList(list []seedapp.SeedInfo) []api.Seed {
	out := make([]api.Seed, 0, len(list))
	for _, sd := range list {
		item := api.Seed{
			Number:        sd.Number,
			SchemaVersion: sd.SchemaVersion,
			Mode:          api.SeedMode(sd.Mode),
			DataDigest:    sd.DataDigest,
			MainCommit:    sd.MainCommit,
			Created:       sd.Created,
		}
		if sd.SeedVersion != "" {
			v := sd.SeedVersion
			item.SeedVersion = &v
		}
		out = append(out, item)
	}
	return out
}
