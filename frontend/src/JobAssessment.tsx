import { createConnectQueryKey, useMutation, useQuery } from "@connectrpc/connect-query";
import { Badge, Button, Stack, Text, Title } from "@mantine/core";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { EvaStatusPlate } from "./evangelion/status-plate";
import { when, workModes } from "./format";
import { type Assessment, AssessService } from "./gen/rexxar/assess/v1/assess_pb";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { useLook } from "./look";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";

// The Fit word of the model.
function FitVerdict({ fit }: { fit: string }) {
  const [look] = useLook();
  if (look === "standard") return <Badge component="strong">{fit}</Badge>;
  const tone = fit === "strong" ? "ok" : fit === "ok" ? "warn" : "neutral";
  return <EvaStatusPlate tone={tone} label={fit} />;
}

function Outcome({ assessment }: { assessment: Assessment }) {
  const { fit, fitRationale, workMode, workModeConfidence, model, inputTokens, outputTokens } =
    assessment;
  // A first run that failed has no result.
  if (!fit) return null;
  return (
    <>
      {assessment.stale && (
        <Text size="sm" c="orange">
          Out of date: the Job, the Goals, the model or the prompt changed since this run.
        </Text>
      )}
      <Text size="sm">
        Fit: <FitVerdict fit={fit} />. {fitRationale}
      </Text>
      <Text size="sm">
        Work mode: {workModes[workMode] ?? "Unknown"} (confidence{" "}
        {Math.round(workModeConfidence * 100)}%)
      </Text>
      <Text size="xs" c="dimmed">
        {model}, {String(inputTokens)} input and {String(outputTokens)} output tokens,{" "}
        {when(assessment.assessedTime)}
      </Text>
    </>
  );
}

// The Job shows the Red Flags and the work mode of a run, and a row of the list
// shows its Fit too, so both load again when the run ends.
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
      void queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: JobService.method.listJobs,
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
    <Stack component="section" aria-label="Assessment" gap="xs" align="start">
      <Title order={3}>Assessment</Title>
      <QueryState what="the Assessment" query={query} />
      {assessment?.failed && (
        <Text role="alert" size="sm" c="red">
          Failed: {assessment.error}
        </Text>
      )}
      {assessment && <Outcome assessment={assessment} />}
      {queued && (
        <Text size="sm" c="dimmed">
          Waiting for the model…
        </Text>
      )}
      {query.data && !queued && (
        <Button disabled={assess.isPending} onClick={() => assess.mutate({ jobId })}>
          {actionName(assessment)}
        </Button>
      )}
      <MutationError error={assess.error} />
    </Stack>
  );
}
