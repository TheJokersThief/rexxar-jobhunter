package jobapi

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/embed"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const maxSimilar = 10

func (s *service) needsEmbeddings() error {
	if s.model == "" {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("embeddings are off"))
	}
	return nil
}

func (s *service) SetJobStarred(
	ctx context.Context,
	req *connect.Request[jobv1.SetJobStarredRequest],
) (*connect.Response[jobv1.SetJobStarredResponse], error) {
	if err := s.needsEmbeddings(); err != nil {
		return nil, err
	}
	if err := s.checkJob(ctx, req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.SetJobStarred(ctx, req.Msg.GetId(), req.Msg.GetStarred()); err != nil {
		return nil, api.Internal(ctx, "set job starred", err)
	}
	return respond(&jobv1.SetJobStarredResponse{})
}

type neighbor struct {
	id         int64
	similarity float64
}

func (s *service) ListSimilarJobs(
	ctx context.Context,
	req *connect.Request[jobv1.ListSimilarJobsRequest],
) (*connect.Response[jobv1.ListSimilarJobsResponse], error) {
	if err := s.needsEmbeddings(); err != nil {
		return nil, err
	}
	id := req.Msg.GetId()
	if err := s.checkJob(ctx, id); err != nil {
		return nil, err
	}
	from, err := s.db.Vector(ctx, s.model, id)
	if errors.Is(err, store.ErrNotFound) {
		return respond(&jobv1.ListSimilarJobsResponse{Pending: true})
	}
	if err != nil {
		return nil, api.Internal(ctx, "list similar jobs", err)
	}
	res, err := s.nearest(ctx, id, from)
	if err != nil {
		return nil, api.Internal(ctx, "list similar jobs", err)
	}
	return respond(res)
}

// nearest compares from with every Job that the list shows by default.
func (s *service) nearest(ctx context.Context, id int64, from []float32) (*jobv1.ListSimilarJobsResponse, error) {
	var near []neighbor
	err := s.db.EachVector(ctx, s.model, store.JobFilter{}, func(other int64, v []float32) {
		if other != id {
			near = append(near, neighbor{id: other, similarity: embed.Cosine(from, v)})
		}
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(near, func(a, b neighbor) int {
		return cmp.Or(cmp.Compare(b.similarity, a.similarity), cmp.Compare(b.id, a.id))
	})
	near = near[:min(maxSimilar, len(near))]
	ids := make([]int64, len(near))
	similarity := make(map[int64]float64, len(near))
	for i, n := range near {
		ids[i], similarity[n.id] = n.id, n.similarity
	}
	jobs, err := s.db.JobsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := &jobv1.ListSimilarJobsResponse{}
	for _, j := range jobs {
		res.Jobs = append(res.Jobs, &jobv1.SimilarJob{Job: toProto(j), Similarity: similarity[j.ID]})
	}
	return res, nil
}

// addSimilarity gives each Job its highest similarity to a starred Job, when a
// Rule asks for it. Without embeddings the value stays unknown.
func (s *service) addSimilarity(ctx context.Context, set *rulesv1.RuleSet, filter store.JobFilter, jobs []rules.Job) error {
	asked := slices.ContainsFunc(set.GetRules(), func(r *rulesv1.Rule) bool { return r.GetSimilarToStarred() != nil })
	if s.model == "" || !asked {
		return nil
	}
	stars, starred, err := s.db.StarredVectors(ctx, s.model)
	if err != nil {
		return err
	}
	// With no star, no Job is similar to one.
	if stars == 0 {
		for i := range jobs {
			jobs[i].Similarity = new(float64)
		}
		return nil
	}
	// The starred Jobs have no vector yet.
	if len(starred) == 0 {
		return nil
	}
	highest := map[int64]float64{}
	err = s.db.EachVector(ctx, s.model, filter, func(id int64, v []float32) {
		best := embed.Cosine(v, starred[0])
		for _, star := range starred[1:] {
			best = max(best, embed.Cosine(v, star))
		}
		highest[id] = best
	})
	if err != nil {
		return err
	}
	for i := range jobs {
		if best, ok := highest[jobs[i].ID]; ok {
			jobs[i].Similarity = &best
		}
	}
	return nil
}
