import { useQuery } from "@connectrpc/connect-query";
import { Link, useLocation, useParams } from "react-router";
import { type GetJobResponse, type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { JobCategories } from "./JobCategories";
import { JobFields } from "./JobFields";
import { JobFlags } from "./JobFlags";
import { PostingLink } from "./PostingLink";
import { QueryState } from "./QueryState";
import { SnapshotTimeline } from "./SnapshotTimeline";

function Detail({ job, detail }: { job: Job; detail: GetJobResponse }) {
  const title = job.title || "Untitled posting";
  return (
    <article>
      <h2>{title}</h2>
      <PostingLink url={job.url} title={title} />
      <JobFields job={job} />
      <JobCategories job={job} categories={detail.categories} />
      <JobFlags jobId={job.id} flags={detail.redFlags} />
      <SnapshotTimeline snapshots={detail.snapshots} />
      <section aria-label="Description">
        <h3>Description</h3>
        <div className="description">{detail.description || "No description"}</div>
      </section>
    </article>
  );
}

function LoadedJob({ id }: { id: bigint }) {
  const query = useQuery(JobService.method.getJob, { id });
  const job = query.data?.job;
  return (
    <>
      <QueryState what="the Job" query={query} />
      {job && query.data && <Detail job={job} detail={query.data} />}
    </>
  );
}

export function JobDetailPage() {
  const { id = "" } = useParams();
  // The query string is the state of the list that the Job was opened from.
  const { search } = useLocation();
  return (
    <>
      <Link to={{ pathname: "/", search }}>Back to Jobs</Link>
      {/^\d{1,18}$/.test(id) ? <LoadedJob key={id} id={BigInt(id)} /> : <p>No such Job</p>}
    </>
  );
}
