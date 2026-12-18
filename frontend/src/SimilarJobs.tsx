import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Text } from "@mantine/core";
import { Link, useLocation } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { detailsOf } from "./JobCard";
import { openRow } from "./openRow";
import { QueryState } from "./QueryState";

export function SimilarJobs({ id }: { id: bigint }) {
  const { search, state } = useLocation();
  const query = useQuery(JobService.method.listSimilarJobs, { id });
  const jobs = query.data?.jobs ?? [];

  return (
    <section aria-label="Similar Jobs">
      <QueryState what="similar Jobs" query={query} />
      {query.data?.pending && <Text size="sm">This Job is not compared yet.</Text>}
      {query.data && !query.data.pending && jobs.length === 0 && (
        <Text size="sm">No similar Jobs</Text>
      )}
      <ul className="list">
        {jobs.map(({ job }) => (
          // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard opens the Job with the title link
          <li key={String(job?.id)} className="row" onClick={openRow}>
            <Anchor
              component={Link}
              to={{ pathname: `/jobs/${job?.id}`, search }}
              state={state}
              inherit
            >
              {job?.title || "Untitled posting"}
            </Anchor>{" "}
            ({job?.companyName}){" "}
            {job && (
              <Text span size="sm" c="dimmed">
                {detailsOf(job).join(" · ")}
              </Text>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
