import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Card, Text, Title } from "@mantine/core";
import { useRef } from "react";
import { Link, Navigate } from "react-router";
import { type Cluster, JobService, type ListClustersResponse } from "./gen/rexxar/job/v1/job_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { Pages } from "./JobResults";
import { useJobsUrl } from "./jobsUrl";
import { openRow } from "./openRow";
import { QueryState } from "./QueryState";
import { useTitle } from "./useTitle";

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
    <Card component="article" withBorder padding="sm" className="cluster">
      <Title order={3}>{cluster.terms.join(", ") || "No distinctive words"}</Title>
      <Text size="xs" c="dimmed" mb="xs">
        {cluster.size} Jobs
        {cluster.appliedCount > 0 && `, ${cluster.appliedCount} applied`}
      </Text>
      <ul className="list">
        {cluster.jobs.map((job) => (
          // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard opens the Job with the title link
          <li key={String(job.id)} className="row" onClick={openRow}>
            <Anchor component={Link} to={`/jobs/${job.id}`} inherit>
              {job.title || "Untitled posting"}
            </Anchor>{" "}
            ({job.companyName})
          </li>
        ))}
      </ul>
      {more > 0 && (
        <Text size="xs" c="dimmed">
          and {more} more
        </Text>
      )}
    </Card>
  );
}

function Summary({ data }: { data: ListClustersResponse }) {
  const left = data.jobCount - data.comparedCount;
  return (
    <>
      <Text size="sm" mb="sm">
        {data.clusteredCount} of {data.jobCount} Jobs are in {data.totalClusterCount} clusters.
        {left > 0 && ` ${left} Jobs were not compared.`}
        {data.computedTime && ` Computed ${timestampDate(data.computedTime).toLocaleString()}.`}
      </Text>
      {data.outdated && (
        <Text size="sm" c="orange" mb="sm">
          The default Rule Set changed. New clusters are not computed yet.
        </Text>
      )}
      {data.totalClusterCount === 0 && (
        <Text size="sm">No Jobs are similar enough to make a cluster.</Text>
      )}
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
  const list = useRef<HTMLElement>(null);
  useTitle("Clusters");

  return (
    <section ref={list} tabIndex={-1} aria-label="Cluster list">
      <Title order={2} mb="sm">
        Clusters
      </Title>
      <QueryState what="clusters" query={query} />
      {data?.pending && (
        <Text size="sm">
          No clusters are computed yet. The server computes them after the Jobs are embedded, which
          can take some time.
        </Text>
      )}
      {data && !data.pending && <Summary data={data} />}
      <div className="cards">
        {data?.clusters.map((cluster) => (
          // A cluster has no id, and no two share a Job.
          <ClusterCard key={`${cluster.terms.join()} ${cluster.jobs[0]?.id}`} cluster={cluster} />
        ))}
      </div>
      <Pages url={url} next={data?.nextPageToken || undefined} list={list} />
    </section>
  );
}
