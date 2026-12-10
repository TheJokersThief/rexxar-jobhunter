import { useMutation } from "@connectrpc/connect-query";
import { Button } from "@mantine/core";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { useRefresh } from "./useRefresh";

// Puts a Job on the Shortlist, which the similarity Rule also compares with.
export function StarButton({ job }: { job: Job }) {
  const onSuccess = useRefresh();
  const change = useMutation(JobService.method.setJobStarred, { onSuccess });

  return (
    <>
      <Button
        size="compact-xs"
        variant="subtle"
        color={job.starred ? undefined : "gray"}
        disabled={change.isPending}
        aria-pressed={job.starred}
        aria-label={`Shortlist ${job.title || "Untitled posting"}`}
        onClick={() => change.mutate({ id: job.id, starred: !job.starred })}
      >
        {job.starred ? "★ Shortlisted" : "☆ Shortlist"}
      </Button>
      <MutationError error={change.error} />
    </>
  );
}
