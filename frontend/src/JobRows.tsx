import type { Job } from "./gen/rexxar/job/v1/job_pb";
import type { Rule } from "./gen/rexxar/rules/v1/rules_pb";
import { JobCard } from "./JobCard";
import type { JobActions } from "./useJobActions";

type Props = {
  jobs: Job[];
  // The Rules that gave the Scores. Undefined when no Rule Set applies.
  rules: Rule[] | undefined;
  actions: JobActions;
  onIgnore: (job: { id: bigint; title: string }, ignored: boolean) => void;
  onUnshortlist?: (job: { id: bigint; title: string }) => void;
};

export function JobRows({ jobs, rules, actions, onIgnore, onUnshortlist }: Props) {
  return (
    <div className="jobs">
      {jobs.map((job) => (
        <JobCard
          key={String(job.id)}
          job={job}
          rules={rules}
          busy={actions.busy}
          leaving={actions.leaving === job.id}
          error={actions.rowFailure?.id === job.id ? actions.rowFailure.message : undefined}
          onUnshortlist={() =>
            onUnshortlist?.({ id: job.id, title: job.title || "Untitled posting" })
          }
          onIgnore={(ignored) =>
            onIgnore({ id: job.id, title: job.title || "Untitled posting" }, ignored)
          }
        />
      ))}
    </div>
  );
}
