import type { JobsUrl } from "./jobsUrl";
import { rulesFromJson, useJobs } from "./useJobs";
import type { RuleSetChoice } from "./useRuleSetChoice";

function definitionOf(previewJson: string | undefined, creating: boolean) {
  if (previewJson) return rulesFromJson(previewJson);
  // A new Rule Set without Rules shows every Job, not the default.
  return creating ? [] : undefined;
}

// The Jobs of the list that the URL and the editor describe.
export function useJobList(url: JobsUrl, choice: RuleSetChoice, previewJson: string | undefined) {
  const { sets, selected, broken } = choice;
  const definition = definitionOf(previewJson, choice.creating);
  const jobs = useJobs({
    pageToken: url.trail.at(-1) ?? "",
    showClosed: url.shows("closed"),
    showIgnored: url.shows("ignored"),
    showDisabledCompanies: url.shows("disabled"),
    sort: url.jobSort,
    definition,
    ruleSetId: choice.selectedId,
    rules: definition ?? selected?.ruleSet?.rules ?? [],
    enabled: !sets.isPending && !broken,
  });
  const response = broken ? undefined : jobs.data?.response;
  const scored = !!jobs.data && (jobs.data.isDefinition || jobs.data.response.ruleSetId !== 0n);
  return { jobs, response, scored, rules: jobs.data?.rules ?? [] };
}

export type JobList = ReturnType<typeof useJobList>;
