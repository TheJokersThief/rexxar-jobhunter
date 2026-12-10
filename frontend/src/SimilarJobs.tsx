import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Text, Title } from "@mantine/core";
import { Link, useLocation } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { QueryState } from "./QueryState";

export function SimilarJobs({ id }: { id: bigint }) {
  const { search, state } = useLocation();
  const query = useQuery(JobService.method.listSimilarJobs, { id });
  const jobs = query.data?.jobs ?? [];

  return (
    <section aria-label="More like this">
      <Title order={3} mb="xs">
        More like this
      </Title>
      <QueryState what="similar Jobs" query={query} />
      {query.data?.pending && <Text size="sm">This Job is not compared yet.</Text>}
      {query.data && !query.data.pending && jobs.length === 0 && (
        <Text size="sm">No similar Jobs</Text>
      )}
      <ul className="list">
        {jobs.map(({ job, similarity }) => (
          <li key={String(job?.id)}>
            <Anchor
              component={Link}
              to={{ pathname: `/jobs/${job?.id}`, search }}
              state={state}
              inherit
            >
              {job?.title || "Untitled posting"}
            </Anchor>{" "}
            ({job?.companyName}), similarity {similarity.toFixed(2)}
          </li>
        ))}
      </ul>
    </section>
  );
}
