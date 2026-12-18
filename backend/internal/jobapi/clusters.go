package jobapi

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const (
	// The Jobs that a cluster shows, and the number to read for them, because
	// some can be hidden by now.
	shownMembers = 5
	readMembers  = 2 * shownMembers
)

func (s *service) ListClusters(
	ctx context.Context,
	req *connect.Request[jobv1.ListClustersRequest],
) (*connect.Response[jobv1.ListClustersResponse], error) {
	if err := s.needsEmbeddings(); err != nil {
		return nil, err
	}
	size, err := api.PageSize(req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	offset, err := api.ParsePageToken(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	pending := &jobv1.ListClustersResponse{Pending: true}
	if s.clusters == nil {
		return respond(pending)
	}
	snapshot, ok, err := s.clusters.Current(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "list clusters", err)
	}
	if !ok {
		return respond(pending)
	}
	if snapshot.Broken {
		return nil, ruleSetDoesNotLoad()
	}

	start := int(min(offset, int64(len(snapshot.Clusters))))
	applied, err := s.db.AppliedTimes(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "list clusters", err)
	}
	ranked := rankByApplied(snapshot.Clusters, applied)
	page := ranked[start:min(start+size, len(ranked))]
	clustered := 0
	for _, c := range snapshot.Clusters {
		clustered += len(c.Jobs)
	}
	res := &jobv1.ListClustersResponse{
		Outdated:          snapshot.Outdated,
		ComputedTime:      timestamppb.New(snapshot.Computed),
		TotalClusterCount: count(len(snapshot.Clusters)),
		JobCount:          count(snapshot.Total),
		ComparedCount:     count(snapshot.Compared),
		ClusteredCount:    count(clustered),
	}
	if start+size < len(snapshot.Clusters) {
		res.NextPageToken = api.PageToken(int64(start + size))
	}
	if res.Clusters, err = s.clusterProtos(ctx, page); err != nil {
		return nil, api.Internal(ctx, "list clusters", err)
	}
	return respond(res)
}

type rankedCluster struct {
	cluster.Cluster
	applied int
}

// rankByApplied puts the clusters with the most applied Jobs first. Equal
// clusters keep their order. The snapshot is shared, so it is not sorted.
func rankByApplied(clusters []cluster.Cluster, applied map[int64]time.Time) []rankedCluster {
	out := make([]rankedCluster, len(clusters))
	for i, c := range clusters {
		out[i].Cluster = c
		for _, id := range c.Jobs {
			if _, ok := applied[id]; ok {
				out[i].applied++
			}
		}
	}
	slices.SortStableFunc(out, func(a, b rankedCluster) int { return cmp.Compare(b.applied, a.applied) })
	return out
}

// count fits a number of things into a response.
func count(n int) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < 0 {
		return 0
	}
	return int32(n)
}

func (s *service) clusterProtos(ctx context.Context, page []rankedCluster) ([]*jobv1.Cluster, error) {
	var ids []int64
	for _, c := range page {
		ids = append(ids, c.Jobs[:min(readMembers, len(c.Jobs))]...)
	}
	jobs, err := s.db.JobsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]store.ListedJob, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	out := make([]*jobv1.Cluster, len(page))
	for i, c := range page {
		out[i] = &jobv1.Cluster{Terms: c.Terms, Size: count(len(c.Jobs)), AppliedCount: count(c.applied)}
		for _, id := range c.Jobs {
			j, ok := byID[id]
			if !ok || j.Closed || j.Ignored || j.CompanyDisabled {
				continue
			}
			if out[i].Jobs = append(out[i].Jobs, toProto(j)); len(out[i].Jobs) == shownMembers {
				break
			}
		}
	}
	return out, nil
}
