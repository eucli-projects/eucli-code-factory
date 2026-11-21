package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eucli-code-factory/internal/api"
	jobapp "eucli-code-factory/internal/job/app"
	job "eucli-code-factory/internal/job/domain"
	seedapp "eucli-code-factory/internal/seed/app"
)

const testSpace = "0123456789abcdef"

// memJobs 在内存中保存作业记录。
type memJobs struct{ jobs []job.Job }

func (m *memJobs) LoadJobs() ([]job.Job, error)  { return m.jobs, nil }
func (m *memJobs) SaveJobs(list []job.Job) error { m.jobs = list; return nil }

func serve(t *testing.T, s *Server, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	key := NewKey([32]byte{7, 8, 9})
	h, err := s.Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(api.VersionHeader, api.APIVersion)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSeedRoutesRejectBadSpaceID(t *testing.T) {
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/v1/spaces/bad-id/seeds"},
		{http.MethodPost, "/v1/spaces/bad-id/seeds/update"},
		{http.MethodPost, "/v1/spaces/bad-id/seeds/rebuild"},
	} {
		rec := serve(t, &Server{}, c.method, c.path)
		var e api.Error
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &e) != nil || !strings.Contains(e.Error, "bad-id") {
			t.Errorf("%s %s：不合法的开发空间 ID 应返回 400 并说明原因，实际 %d：%s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

func TestUpdateSeedsConflictsWithRound(t *testing.T) {
	n := 0
	jobs, err := jobapp.NewManager(&memJobs{}, job.Limits{MaxBuilds: 1}, time.Now, func() (job.ID, error) {
		n++
		return job.NewID([job.IDBytes]byte{byte(n)}), nil
	}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer jobs.Shutdown()
	release := make(chan struct{})
	round, err := jobs.Submit(job.KindRound, testSpace, "", func(ctx context.Context) (any, error) {
		<-release
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer close(release)

	for _, path := range []string{"/v1/spaces/" + testSpace + "/seeds/update", "/v1/spaces/" + testSpace + "/seeds/rebuild"} {
		rec := serve(t, &Server{jobs: jobs}, http.MethodPost, path)
		var e api.Error
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &e) != nil ||
			!strings.Contains(e.Error, string(round.ID)) || !strings.Contains(e.Error, "seed") {
			t.Fatalf("%s：同一开发空间有进行中的一轮时应拒绝种子作业，实际 %d：%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestSeedListConversion(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	got := seedList([]seedapp.SeedInfo{{
		Number: 2, SchemaVersion: 5, SeedVersion: "v2", Mode: "rebuild", DataDigest: strings.Repeat("d", 64), MainCommit: "c1", Created: t0,
	}})
	if len(got) != 1 || got[0].Number != 2 || got[0].SchemaVersion != 5 || got[0].SeedVersion == nil || *got[0].SeedVersion != "v2" ||
		got[0].Mode != api.Rebuild || got[0].DataDigest != strings.Repeat("d", 64) || got[0].MainCommit != "c1" || !got[0].Created.Equal(t0) {
		t.Fatalf("种子转换不对：%+v", got)
	}
	empty, err := json.Marshal(seedList(nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(empty) != "[]" {
		t.Errorf("没有种子时应输出 []：%s", empty)
	}
}
