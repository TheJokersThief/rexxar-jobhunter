// The calls that change Jobs and Rule Sets. Only one runs at a time.
import { ConnectError } from "@connectrpc/connect";
import { callUnaryMethod, createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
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
    failure: action.error ? ConnectError.from(action.error).rawMessage : undefined,
    select: (value: string) => {
      action.reset();
      setList("rules", value);
    },
    save: () =>
      action.mutate(async () => {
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
      action.mutate(async () => {
        // Keeps this Rule Set selected when the URL named none.
        setList("rules", String(id));
        await callUnaryMethod(transport, RuleSetService.method.setDefaultRuleSet, { id });
        await reload();
      }),
    remove: (set: SavedRuleSet) => {
      if (!window.confirm(`Delete the Rule Set "${set.name}"?`)) return;
      action.mutate(async () => {
        await callUnaryMethod(transport, RuleSetService.method.deleteRuleSet, { id: set.id });
        dropDraft();
        setList("rules", undefined);
        await reload();
      });
    },
    setIgnored: (id: bigint, ignored: boolean) =>
      action.mutate(async () => {
        await callUnaryMethod(transport, JobService.method.setJobIgnored, { id, ignored });
        await reloadJobs();
      }),
    markSeen: (id: bigint) =>
      action.mutate(async () => {
        await callUnaryMethod(transport, RuleSetService.method.markRuleSetSeen, { id });
        await reload();
      }),
  };
}

export type JobActions = ReturnType<typeof useJobActions>;
