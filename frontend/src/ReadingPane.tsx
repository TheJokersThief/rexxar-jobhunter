import type { Job } from "./gen/rexxar/job/v1/job_pb";
import { JobDecide } from "./JobDecide";
import { JobView } from "./JobView";
import { QueryState } from "./QueryState";
import { useJobDetail } from "./useJobDetail";

type Props = {
  id: bigint;
  unsaved: boolean;
  busy: boolean;
  onIgnore: (job: Job, ignored: boolean) => void;
  onStar: (job: Job, starred: boolean) => void;
};

export function ReadingPane({ id, unsaved, busy, onIgnore, onStar }: Props) {
  const query = useJobDetail(id);
  const job = query.data?.job;
  return (
    <aside className="pane" aria-label="Reading pane">
      <QueryState what="the Job" query={query} missing="This job no longer exists." />
      {job && query.data && (
        <JobView
          job={job}
          detail={query.data}
          unsaved={unsaved}
          actions={
            <JobDecide
              job={job}
              busy={busy}
              onIgnore={(ignored) => onIgnore(job, ignored)}
              onStar={(starred) => onStar(job, starred)}
            />
          }
        />
      )}
    </aside>
  );
}
