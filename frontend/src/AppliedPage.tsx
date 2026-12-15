// The Jobs that you applied to, the newest first.
import { Group, Text, Title } from "@mantine/core";
import { JobSort } from "./gen/rexxar/job/v1/job_pb";
import { JobRows } from "./JobRows";
import { useJobsUrl } from "./jobsUrl";
import { ListCount } from "./ListCount";
import { listState } from "./listState";
import { TriageList } from "./TriageList";
import { useJobActions } from "./useJobActions";
import { useJobs } from "./useJobs";
import { useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";

export function AppliedPage() {
  const url = useJobsUrl();
  const choice = useRuleSetChoice(url.params.get("rules") ?? "");
  const { sets, selected } = choice;
  const jobs = useJobs({
    pageToken: url.trail.at(-1) ?? "",
    showClosed: false,
    showIgnored: false,
    showDisabledCompanies: false,
    sort: JobSort.APPLIED,
    appliedOnly: true,
    definition: undefined,
    ruleSetId: choice.selectedId,
    rules: selected?.ruleSet?.rules ?? [],
    enabled: !sets.isPending,
  });
  const response = jobs.data?.response;
  const actions = useJobActions(url, undefined, selected);
  useTitle("Applied");

  function list(onIgnore: (job: { id: bigint; title: string }, ignored: boolean) => void) {
    const state = listState(
      jobs,
      response,
      url.trail.length > 0,
      <Text c="dimmed">No Applied Jobs yet.</Text>,
    );
    if (state || !response) return state;
    return (
      <JobRows
        jobs={response.jobs}
        rules={response.ruleSetId !== 0n ? jobs.data?.rules : undefined}
        actions={actions}
        onIgnore={onIgnore}
      />
    );
  }

  return (
    <>
      <Group gap="md" mb="sm">
        <Title order={2}>Applied</Title>
        {response && <ListCount count={response.totalCount} unit="jobs" />}
      </Group>
      <TriageList url={url} actions={actions} response={response}>
        {list}
      </TriageList>
    </>
  );
}
