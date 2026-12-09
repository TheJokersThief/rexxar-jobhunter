import { useQuery } from "@connectrpc/connect-query";
import { Link, useSearchParams } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { JobCard } from "./JobCard";

const ADD_COMPANY = `curl -X POST http://127.0.0.1:8080/rexxar.company.v1.CompanyService/AddCompany \\
  -H 'Content-Type: application/json' \\
  -d '{"url": "https://boards.greenhouse.io/<slug>"}'`;

export function JobsPage() {
  const [params] = useSearchParams();
  // Page tokens are opaque and point only forward. The URL keeps the token of
  // each page up to this one, so Previous also works after a reload.
  const trail = params.getAll("page");
  const { data, error, refetch } = useQuery(JobService.method.listJobs, {
    pageToken: trail.at(-1) ?? "",
  });
  const next = data?.nextPageToken;

  return (
    <>
      <h2>Jobs</h2>
      {error ? (
        <div role="alert">
          <p>Cannot load Jobs: {error.message}</p>
          <button type="button" onClick={() => refetch()}>
            Retry
          </button>
        </div>
      ) : !data ? (
        <p>Loading Jobs…</p>
      ) : data.jobs.length > 0 ? (
        <div className="cards">
          {data.jobs.map((job) => (
            <JobCard key={String(job.id)} job={job} />
          ))}
        </div>
      ) : trail.length > 0 ? (
        <p>No Jobs on this page</p>
      ) : (
        <div className="empty">
          <p>No Jobs yet</p>
          <p>
            Add a Company with a Greenhouse, Lever or Ashby job board. Its Jobs show here after the
            first Poll; reload the page to see them.
          </p>
          <pre>{ADD_COMPANY}</pre>
        </div>
      )}
      <nav aria-label="Pages">
        {trail.length > 0 && <Link to={{ search: pageSearch(trail.slice(0, -1)) }}>Previous</Link>}
        {next && <Link to={{ search: pageSearch([...trail, next]) }}>Next</Link>}
      </nav>
    </>
  );
}

function pageSearch(trail: string[]) {
  return new URLSearchParams(trail.map((token) => ["page", token])).toString();
}
