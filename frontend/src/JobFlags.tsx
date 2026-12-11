import { useMutation } from "@connectrpc/connect-query";
import { Button, Text, Title } from "@mantine/core";
import { type JobRedFlag, JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { SeverityMark } from "./marks";
import { useRefresh } from "./useRefresh";

function FlagRow({ jobId, flag }: { jobId: bigint; flag: JobRedFlag }) {
  const onSuccess = useRefresh();
  const dismiss = useMutation(JobService.method.dismissRedFlag, { onSuccess });
  const undismiss = useMutation(JobService.method.undismissRedFlag, { onSuccess });
  const { id = "", severity = "", reason = "", evidence = "" } = flag.flag ?? {};
  const change = flag.dismissed ? undismiss : dismiss;
  const verb = flag.dismissed ? "Undismiss" : "Dismiss";

  return (
    <li>
      <SeverityMark component="strong" severity={severity} />: {reason}{" "}
      <Text component="q" c="dimmed" inherit>
        {evidence}
      </Text>{" "}
      (source: {flag.source}
      {flag.dismissed && ", dismissed"}){" "}
      <Button
        size="compact-xs"
        disabled={change.isPending}
        aria-label={`${verb} Red Flag: ${reason}`}
        onClick={() => change.mutate({ jobId, flagId: id })}
      >
        {verb}
      </Button>
      <MutationError error={change.error} />
    </li>
  );
}

export function JobFlags({ jobId, flags }: { jobId: bigint; flags: JobRedFlag[] }) {
  if (flags.length === 0) return null;
  return (
    <section aria-label="Red Flags">
      <Title order={3} mb="xs">
        Red Flags
      </Title>
      <ul className="list">
        {flags.map((flag) => (
          <FlagRow key={flag.flag?.id} jobId={jobId} flag={flag} />
        ))}
      </ul>
    </section>
  );
}
