import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Anchor, Button, Group, NativeSelect, Stack, Text, Textarea, Title } from "@mantine/core";
import { type SubmitEvent, useState } from "react";
import { Link, Navigate } from "react-router";
import { AssessService, type FailedAssessment } from "./gen/rexxar/assess/v1/assess_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { MutationError } from "./MutationError";
import { openRow } from "./openRow";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";
import { useTitle } from "./useTitle";

// The screen of a server without an LLM does not exist. The route waits for the
// status, so that a reload with an LLM stays here.
export function AssessRoute() {
  const status = useQuery(SystemService.method.getStatus);
  if (!status.data) return <QueryState what="the status" query={status} />;
  return status.data.assessmentEnabled ? <AssessPage /> : <Navigate to="/" replace />;
}

function GoalsForm({ saved }: { saved: string }) {
  const [goals, setGoals] = useState(saved);
  const save = useMutation(AssessService.method.setGoals, { onSuccess: useRefresh() });
  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    save.mutate({ goals });
  };
  return (
    <Stack component="form" onSubmit={submit} gap="sm" align="start" maw={720}>
      <Textarea
        w="100%"
        label="Goals"
        rows={10}
        maxLength={8000}
        value={goals}
        onChange={(e) => setGoals(e.currentTarget.value)}
      />
      <Button type="submit" variant="filled" disabled={save.isPending}>
        Save Goals
      </Button>
      <MutationError error={save.error} />
    </Stack>
  );
}

function Run({ cap, waiting }: { cap: number; waiting: number }) {
  const sets = useQuery(RuleSetService.method.listRuleSets);
  // "0" is the default Rule Set.
  const [ruleSet, setRuleSet] = useState("0");
  const run = useMutation(AssessService.method.assessRuleSet, { onSuccess: useRefresh() });
  return (
    <Stack component="section" aria-label="Run" gap="xs" align="start">
      <Title order={3}>Assess many Jobs</Title>
      <Text size="sm">
        Queues the Jobs that pass the Rule Set and have no current Assessment, the best first, at
        most {cap} at a time. {waiting} wait now.
      </Text>
      <Group gap="sm" align="end">
        <NativeSelect
          label="Rule Set"
          value={ruleSet}
          onChange={(e) => setRuleSet(e.currentTarget.value)}
        >
          <option value="0">The default</option>
          {sets.data?.ruleSets.map((set) => (
            <option key={String(set.id)} value={String(set.id)}>
              {set.name}
            </option>
          ))}
        </NativeSelect>
        <Button disabled={run.isPending} onClick={() => run.mutate({ ruleSetId: BigInt(ruleSet) })}>
          Assess Jobs
        </Button>
      </Group>
      {run.data && <Text size="sm">{run.data.queued} Jobs were queued.</Text>}
      <MutationError error={run.error} />
    </Stack>
  );
}

function FailedRow({ failed }: { failed: FailedAssessment }) {
  const title = failed.title || "Untitled posting";
  const retry = useMutation(AssessService.method.assessJob, { onSuccess: useRefresh() });
  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard opens the Job with the title link
    <li className="row" onClick={openRow}>
      <Anchor component={Link} to={`/jobs/${failed.jobId}`} inherit>
        {title}
      </Anchor>{" "}
      ({failed.companyName}): {failed.error}{" "}
      <Button
        size="compact-xs"
        disabled={retry.isPending}
        aria-label={`Retry ${title}`}
        onClick={() => retry.mutate({ jobId: failed.jobId })}
      >
        Retry
      </Button>
      <MutationError error={retry.error} />
    </li>
  );
}

function AssessPage() {
  useTitle("Assess");
  const query = useQuery(
    AssessService.method.getOverview,
    {},
    { refetchInterval: (q) => (q.state.data?.waiting ? 5000 : false) },
  );
  const data = query.data;
  return (
    <>
      <Title order={2} mb="sm">
        Assess
      </Title>
      <QueryState what="the Assessments" query={query} />
      {data && (
        <Stack gap="lg">
          <GoalsForm saved={data.goals} />
          <Run cap={data.runCap} waiting={data.waiting} />
          <Text size="xs" c="dimmed">
            All runs used {data.inputTokens.toLocaleString("en-US")} input and{" "}
            {data.outputTokens.toLocaleString("en-US")} output tokens.
          </Text>
          {data.failed.length > 0 && (
            <section aria-label="Failed Assessments">
              <Title order={3} mb="xs">
                Failed Assessments
              </Title>
              <ul className="list">
                {data.failed.map((failed) => (
                  <FailedRow key={String(failed.jobId)} failed={failed} />
                ))}
              </ul>
            </section>
          )}
        </Stack>
      )}
    </>
  );
}
