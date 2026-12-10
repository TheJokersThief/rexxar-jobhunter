// The calls that change Jobs and Rule Sets. Only one runs at a time.
import { callUnaryMethod, createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { errorText } from "./errors";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService, type SavedRuleSet } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import type { JobsUrl } from "./jobsUrl";
import type { RuleDraft } from "./useRuleDraft";

export function useJobActions(
  url: JobsUrl,
  editor: RuleDraft | undefined,
  selected: SavedRuleSet | undefined,
) {
  const { setList } = url;
  const transport = useTransport();
  const queryClient = useQueryClient();
  const action = useMutation({ mutationFn: (run: () => Promise<unknown>) => run() });
  // The Job of the last action, when it was on one Job. Its row shows the error.
  const [target, setTarget] = useState<bigint>();
  // The Job that is being ignored.
  const [leaving, setLeaving] = useState<bigint>();
  const [ignored, setIgnoredJob] = useState<{ id: bigint; title: string }>();
  const run = (call: () => Promise<unknown>) => {
    setTarget(undefined);
    setLeaving(undefined);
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
    leaving: action.isPending ? leaving : undefined,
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
        if (!editor) return;
        const ruleSet = { name: editor.name, schemaVersion: 1, rules: editor.valid };
        if (selected) {
          await callUnaryMethod(transport, RuleSetService.method.updateRuleSet, {
            id: selected.id,
            ruleSet,
          });
          await reload();
          editor.dropDraft();
        } else {
          const created = await callUnaryMethod(transport, RuleSetService.method.createRuleSet, {
            ruleSet,
          });
          await reload();
          editor.dropDraft();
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
        editor?.dropDraft();
        setList("rules", undefined);
        await reload();
      });
    },
    // The promise ends when the list is new, also after a failure, and says if
    // the change was made.
    setIgnored: (job: { id: bigint; title: string }, value: boolean) => {
      const { id, title } = job;
      setTarget(id);
      setLeaving(value ? id : undefined);
      return action
        .mutateAsync(async () => {
          await callUnaryMethod(transport, JobService.method.setJobIgnored, { id, ignored: value });
          // An Un-ignore of another Job keeps the offer to undo.
          setIgnoredJob((last) => (value ? { id, title } : last?.id === id ? undefined : last));
          // The reading pane shows the Job too.
          void queryClient.invalidateQueries({
            queryKey: createConnectQueryKey({
              schema: JobService.method.getJob,
              cardinality: "finite",
            }),
          });
          await reloadJobs();
        })
        .then(
          () => true,
          () => false,
        );
    },
  };
}

export type JobActions = ReturnType<typeof useJobActions>;
