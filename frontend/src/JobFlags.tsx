import { useMutation } from "@connectrpc/connect-query";
import { type JobRedFlag, JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { useRefresh } from "./useRefresh";

function FlagRow({ jobId, flag }: { jobId: bigint; flag: JobRedFlag }) {
  const onSuccess = useRefresh();
  const dismiss = useMutation(JobService.method.dismissRedFlag, { onSuccess });
  const undismiss = useMutation(JobService.method.undismissRedFlag, { onSuccess });
  const { id = "", severity = "", reason = "", evidence = "" } = flag.flag ?? {};
  const change = flag.dismissed ? undismiss : dismiss;
  const verb = flag.dismissed ? "Undismiss" : "Dismiss";

  return (
    <li className={`flag-${severity}`}>
      <strong>{severity}</strong>: {reason} <q>{evidence}</q> (source: {flag.source}
      {flag.dismissed && ", dismissed"}){" "}
      <button
        type="button"
        disabled={change.isPending}
        aria-label={`${verb} Red Flag: ${reason}`}
        onClick={() => change.mutate({ jobId, flagId: id })}
      >
        {verb}
      </button>
      <MutationError error={change.error} />
    </li>
  );
}

export function JobFlags({ jobId, flags }: { jobId: bigint; flags: JobRedFlag[] }) {
  return (
    <section aria-label="Red Flags">
      <h3>Red Flags</h3>
      {flags.length === 0 ? (
        <p>No Red Flags</p>
      ) : (
        <ul>
          {flags.map((flag) => (
            <FlagRow key={flag.flag?.id} jobId={jobId} flag={flag} />
          ))}
        </ul>
      )}
    </section>
  );
}
