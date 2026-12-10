import { createConnectQueryKey, useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { when, workModes } from "./format";
import { type Assessment, AssessService } from "./gen/rexxar/assess/v1/assess_pb";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";

function Outcome({ assessment }: { assessment: Assessment }) {
  const { fit, fitRationale, workMode, workModeConfidence, model, inputTokens, outputTokens } =
    assessment;
  // A first run that failed has no result.
  if (!fit) return null;
  return (
    <>
      {assessment.stale && (
        <p>Out of date: the Job, the Goals, the model or the prompt changed since this run.</p>
      )}
      <p>
        Fit: <strong>{fit}</strong>. {fitRationale}
      </p>
      <p>
        Work mode: {workModes[workMode] ?? "Unknown"} (confidence{" "}
        {Math.round(workModeConfidence * 100)}%)
      </p>
      <p>
        {model}, {String(inputTokens)} input and {String(outputTokens)} output tokens,{" "}
        {when(assessment.assessedTime)}
      </p>
    </>
  );
}

// The Job shows the Red Flags and the work mode of a run, so it loads again when
// the run ends.
function useReloadJobAfterRun(queued: boolean) {
  const queryClient = useQueryClient();
  const waited = useRef(false);
  useEffect(() => {
    if (waited.current && !queued) {
      void queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: JobService.method.getJob,
          cardinality: "finite",
        }),
      });
    }
    waited.current = queued;
  }, [queued, queryClient]);
}

function actionName(assessment: Assessment | undefined) {
  if (!assessment) return "Assess";
  return assessment.failed ? "Retry" : "Assess again";
}

export function JobAssessment({ jobId }: { jobId: bigint }) {
  const query = useQuery(
    AssessService.method.getAssessment,
    { jobId },
    { refetchInterval: (q) => (q.state.data?.queued ? 2000 : false) },
  );
  const assess = useMutation(AssessService.method.assessJob, { onSuccess: useRefresh() });
  const queued = query.data?.queued === true;
  const assessment = query.data?.assessment;
  useReloadJobAfterRun(queued);

  return (
    <section aria-label="Assessment">
      <h3>Assessment</h3>
      <QueryState what="the Assessment" query={query} />
      {assessment?.failed && <p role="alert">Failed: {assessment.error}</p>}
      {assessment && <Outcome assessment={assessment} />}
      {queued && <p>Waiting for the model…</p>}
      {query.data && !queued && (
        <button type="button" disabled={assess.isPending} onClick={() => assess.mutate({ jobId })}>
          {actionName(assessment)}
        </button>
      )}
      <MutationError error={assess.error} />
    </section>
  );
}
