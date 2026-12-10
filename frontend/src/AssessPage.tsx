import { useMutation, useQuery } from "@connectrpc/connect-query";
import { type SubmitEvent, useState } from "react";
import { Link, Navigate } from "react-router";
import { AssessService, type FailedAssessment } from "./gen/rexxar/assess/v1/assess_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";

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
    <form onSubmit={submit}>
      <p>
        <label>
          Goals
          <br />
          <textarea
            rows={10}
            cols={80}
            maxLength={8000}
            value={goals}
            onChange={(e) => setGoals(e.target.value)}
          />
        </label>
      </p>
      <button type="submit" disabled={save.isPending}>
        Save Goals
      </button>
      <MutationError error={save.error} />
    </form>
  );
}

function Run({ cap, waiting }: { cap: number; waiting: number }) {
  const sets = useQuery(RuleSetService.method.listRuleSets);
  // "0" is the default Rule Set.
  const [ruleSet, setRuleSet] = useState("0");
  const run = useMutation(AssessService.method.assessRuleSet, { onSuccess: useRefresh() });
  return (
    <section aria-label="Run">
      <h3>Assess many Jobs</h3>
      <p>
        Queues the Jobs that pass the Rule Set and have no current Assessment, the best first, at
        most {cap} at a time. {waiting} wait now.
      </p>
      <label>
        Rule Set{" "}
        <select value={ruleSet} onChange={(e) => setRuleSet(e.target.value)}>
          <option value="0">The default</option>
          {sets.data?.ruleSets.map((set) => (
            <option key={String(set.id)} value={String(set.id)}>
              {set.name}
            </option>
          ))}
        </select>
      </label>{" "}
      <button
        type="button"
        disabled={run.isPending}
        onClick={() => run.mutate({ ruleSetId: BigInt(ruleSet) })}
      >
        Assess Jobs
      </button>
      {run.data && <p>{run.data.queued} Jobs were queued.</p>}
      <MutationError error={run.error} />
    </section>
  );
}

function FailedRow({ failed }: { failed: FailedAssessment }) {
  const title = failed.title || "Untitled posting";
  const retry = useMutation(AssessService.method.assessJob, { onSuccess: useRefresh() });
  return (
    <li>
      <Link to={`/jobs/${failed.jobId}`}>{title}</Link> ({failed.companyName}): {failed.error}{" "}
      <button
        type="button"
        disabled={retry.isPending}
        aria-label={`Retry ${title}`}
        onClick={() => retry.mutate({ jobId: failed.jobId })}
      >
        Retry
      </button>
      <MutationError error={retry.error} />
    </li>
  );
}

function AssessPage() {
  const query = useQuery(
    AssessService.method.getOverview,
    {},
    { refetchInterval: (q) => (q.state.data?.waiting ? 5000 : false) },
  );
  const data = query.data;
  return (
    <>
      <h2>Assess</h2>
      <QueryState what="the Assessments" query={query} />
      {data && (
        <>
          <GoalsForm saved={data.goals} />
          <Run cap={data.runCap} waiting={data.waiting} />
          <p>
            All runs used {data.inputTokens.toLocaleString("en-US")} input and{" "}
            {data.outputTokens.toLocaleString("en-US")} output tokens.
          </p>
          {data.failed.length > 0 && (
            <section aria-label="Failed Assessments">
              <h3>Failed Assessments</h3>
              <ul>
                {data.failed.map((failed) => (
                  <FailedRow key={String(failed.jobId)} failed={failed} />
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </>
  );
}
