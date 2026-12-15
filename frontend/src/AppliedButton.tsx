import { useMutation } from "@connectrpc/connect-query";
import { Button } from "@mantine/core";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { useRefresh } from "./useRefresh";

// Marks that you applied to a Job. An Applied Job leaves the Inbox and the Shortlist.
type Props = { job: Job; onChanged?: (applied: boolean) => void };

export function AppliedButton({ job, onChanged }: Props) {
  const refresh = useRefresh();
  const change = useMutation(JobService.method.setJobApplied, {
    // This runs also when the row of the button is gone.
    onSuccess: async (_, request) => {
      await refresh();
      onChanged?.(request.applied ?? false);
    },
  });

  return (
    <>
      <Button
        size="compact-xs"
        variant="subtle"
        color={job.applied ? undefined : "gray"}
        disabled={change.isPending}
        aria-pressed={job.applied}
        aria-label={`Applied ${job.title || "Untitled posting"}`}
        onClick={() => change.mutate({ id: job.id, applied: !job.applied })}
      >
        {job.applied ? "✓ Applied" : "Mark applied"}
      </Button>
      <MutationError error={change.error} />
    </>
  );
}
