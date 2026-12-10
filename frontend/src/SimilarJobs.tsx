import { useQuery } from "@connectrpc/connect-query";
import { Link, useLocation } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { QueryState } from "./QueryState";

export function SimilarJobs({ id }: { id: bigint }) {
  const { search } = useLocation();
  const query = useQuery(JobService.method.listSimilarJobs, { id });
  const jobs = query.data?.jobs ?? [];

  return (
    <section aria-label="More like this">
      <h3>More like this</h3>
      <QueryState what="similar Jobs" query={query} />
      {query.data?.pending && <p>This Job is not compared yet.</p>}
      {query.data && !query.data.pending && jobs.length === 0 && <p>No similar Jobs</p>}
      <ul>
        {jobs.map(({ job, similarity }) => (
          <li key={String(job?.id)}>
            <Link to={{ pathname: `/jobs/${job?.id}`, search }}>
              {job?.title || "Untitled posting"}
            </Link>{" "}
            ({job?.companyName}), similarity {similarity.toFixed(2)}
          </li>
        ))}
      </ul>
    </section>
  );
}
