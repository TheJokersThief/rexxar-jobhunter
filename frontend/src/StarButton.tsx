import { useMutation } from "@connectrpc/connect-query";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { useEmbeddings } from "./useEmbeddings";
import { useRefresh } from "./useRefresh";

// Marks a Job as interesting, which the similarity Rule compares with. It
// shows nothing without embeddings.
export function StarButton({ job }: { job: Job }) {
  const onSuccess = useRefresh();
  const change = useMutation(JobService.method.setJobStarred, { onSuccess });
  const embeddings = useEmbeddings();
  const verb = job.starred ? "Unstar" : "Star";
  if (!embeddings) return null;

  return (
    <>
      <button
        type="button"
        className="card-action"
        disabled={change.isPending}
        aria-pressed={job.starred}
        aria-label={`${verb} ${job.title || "Untitled posting"}`}
        onClick={() => change.mutate({ id: job.id, starred: !job.starred })}
      >
        {job.starred ? "★ Starred" : "☆ Star"}
      </button>
      <MutationError error={change.error} />
    </>
  );
}
