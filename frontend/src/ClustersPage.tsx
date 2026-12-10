import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { Link, Navigate } from "react-router";
import { type Cluster, JobService, type ListClustersResponse } from "./gen/rexxar/job/v1/job_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { Pages } from "./JobResults";
import { useJobsUrl } from "./jobsUrl";
import { QueryState } from "./QueryState";

// The screen of a server without embeddings does not exist. The route waits for
// the status, so that a reload with embeddings on stays here.
export function ClustersRoute() {
  const status = useQuery(SystemService.method.getStatus);
  if (!status.data) return <QueryState what="the status" query={status} />;
  return status.data.embeddingsEnabled ? <ClustersPage /> : <Navigate to="/" replace />;
}

function ClusterCard({ cluster }: { cluster: Cluster }) {
  const more = cluster.size - cluster.jobs.length;
  return (
    <article className="card">
      <h3>{cluster.terms.join(", ") || "No distinctive words"}</h3>
      <p>{cluster.size} Jobs</p>
      <ul>
        {cluster.jobs.map((job) => (
          <li key={String(job.id)}>
            <Link to={`/jobs/${job.id}`}>{job.title || "Untitled posting"}</Link> ({job.companyName}
            )
          </li>
        ))}
      </ul>
      {more > 0 && <p>and {more} more</p>}
    </article>
  );
}

function Summary({ data }: { data: ListClustersResponse }) {
  const left = data.jobCount - data.comparedCount;
  return (
    <>
      <p>
        {data.clusteredCount} of {data.jobCount} Jobs are in {data.totalClusterCount} clusters.
        {left > 0 && ` ${left} Jobs were not compared.`}
        {data.computedTime && ` Computed ${timestampDate(data.computedTime).toLocaleString()}.`}
      </p>
      {data.outdated && <p>The default Rule Set changed. New clusters are not computed yet.</p>}
      {data.totalClusterCount === 0 && <p>No Jobs are similar enough to make a cluster.</p>}
    </>
  );
}

function ClustersPage() {
  const url = useJobsUrl();
  const query = useQuery(
    JobService.method.listClusters,
    { pageToken: url.trail.at(-1) ?? "" },
    // The server computes in the background.
    { refetchInterval: 30_000 },
  );
  const data = query.data;

  return (
    <section>
      <h2>Clusters</h2>
      <QueryState what="clusters" query={query} />
      {data?.pending && (
        <p>
          No clusters are computed yet. The server computes them after the Jobs are embedded, which
          can take some time.
        </p>
      )}
      {data && !data.pending && <Summary data={data} />}
      <div className="cards">
        {data?.clusters.map((cluster) => (
          // A cluster has no id, and no two share a Job.
          <ClusterCard key={`${cluster.terms.join()} ${cluster.jobs[0]?.id}`} cluster={cluster} />
        ))}
      </div>
      <Pages url={url} next={data?.nextPageToken || undefined} />
    </section>
  );
}
