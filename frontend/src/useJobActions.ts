// The calls that change Jobs and Rule Sets. Only one runs at a time.
import { callUnaryMethod, createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { errorText } from "./errors";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService, type SavedRuleSet } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import type { JobsUrl } from "./jobsUrl";
import type { RuleDraft } from "./useRuleDraft";

export function useJobActions(url: JobsUrl, editor: RuleDraft, selected: SavedRuleSet | undefined) {
  const { setList } = url;
  const { dropDraft } = editor;
  const transport = useTransport();
  const queryClient = useQueryClient();
  const action = useMutation({ mutationFn: (run: () => Promise<unknown>) => run() });
  // The Job of the last action, when it was on one Job. Its row shows the error.
  const [target, setTarget] = useState<bigint>();
  const [ignored, setIgnoredJob] = useState<{ id: bigint; title: string }>();
  const run = (call: () => Promise<unknown>) => {
    setTarget(undefined);
    action.mutate(call);
  };
  const reloadJobs = () =>
    queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: JobService.method.listJobs,
        cardinality: "finite",
      }),
    });
  const reload = () => {
    void reloadJobs();
    return queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: RuleSetService.method.listRuleSets,
        cardinality: "finite",
      }),
    });
  };

  return {
    busy: action.isPending,
    failure: action.error && target === undefined ? errorText(action.error) : undefined,
    rowFailure:
      action.error && target !== undefined
        ? { id: target, message: errorText(action.error) }
        : undefined,
    // The Job that was ignored last, which can be brought back.
    ignored,
    dismissIgnored: () => setIgnoredJob(undefined),
    select: (value: string) => {
      action.reset();
      setList("rules", value);
    },
    save: () =>
      run(async () => {
        const ruleSet = { name: editor.name, schemaVersion: 1, rules: editor.valid };
        if (selected) {
          await callUnaryMethod(transport, RuleSetService.method.updateRuleSet, {
            id: selected.id,
            ruleSet,
          });
          await reload();
          dropDraft();
        } else {
          const created = await callUnaryMethod(transport, RuleSetService.method.createRuleSet, {
            ruleSet,
          });
          await reload();
          dropDraft();
          setList("rules", String(created.ruleSet?.id));
        }
      }),
    setDefault: (id: bigint) =>
      run(async () => {
        // Keeps this Rule Set selected when the URL named none.
        setList("rules", String(id));
        await callUnaryMethod(transport, RuleSetService.method.setDefaultRuleSet, { id });
        await reload();
      }),
    remove: (set: SavedRuleSet) => {
      if (!window.confirm(`Delete the Rule Set "${set.name}"?`)) return;
      run(async () => {
        await callUnaryMethod(transport, RuleSetService.method.deleteRuleSet, { id: set.id });
        dropDraft();
        setList("rules", undefined);
        await reload();
      });
    },
    // The promise ends when the list is new, also after a failure.
    setIgnored: (job: { id: bigint; title: string }, value: boolean) => {
      const { id, title } = job;
      setTarget(id);
      return action
        .mutateAsync(async () => {
          await callUnaryMethod(transport, JobService.method.setJobIgnored, { id, ignored: value });
          // An Un-ignore of another Job keeps the offer to undo.
          setIgnoredJob((last) => (value ? { id, title } : last?.id === id ? undefined : last));
          await reloadJobs();
        })
        .catch(() => {});
    },
    markSeen: (id: bigint) =>
      run(async () => {
        await callUnaryMethod(transport, RuleSetService.method.markRuleSetSeen, { id });
        await reload();
      }),
  };
}

export type JobActions = ReturnType<typeof useJobActions>;
