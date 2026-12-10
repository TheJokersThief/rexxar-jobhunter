// The starred Jobs, Closed ones too.
import { Anchor, Group, NativeSelect, Text, Title } from "@mantine/core";
import { Link } from "react-router";
import { loadFailure } from "./errors";
import { Filters } from "./Filters";
import { JobSort } from "./gen/rexxar/job/v1/job_pb";
import { JobRows } from "./JobRows";
import { useJobsUrl } from "./jobsUrl";
import { LoadError } from "./LoadError";
import { TriageList } from "./TriageList";
import { useJobActions } from "./useJobActions";
import { useJobs } from "./useJobs";
import { useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";

export function ShortlistPage() {
  const url = useJobsUrl();
  const choice = useRuleSetChoice(url.params.get("rules") ?? "");
  const { sets, selected } = choice;
  const sort = url.params.get("sort") === "score" ? "score" : "starred";
  const jobs = useJobs({
    pageToken: url.trail.at(-1) ?? "",
    showClosed: false,
    showIgnored: false,
    showDisabledCompanies: false,
    sort: sort === "score" ? JobSort.SCORE : JobSort.STARRED,
    starredOnly: true,
    definition: undefined,
    ruleSetId: choice.selectedId,
    rules: selected?.ruleSet?.rules ?? [],
    enabled: !sets.isPending,
  });
  const response = jobs.data?.response;
  const actions = useJobActions(url, undefined, selected);
  useTitle("Shortlist");

  function list(
    onIgnore: (job: { id: bigint; title: string }, ignored: boolean) => void,
    onUnshortlist: (job: { id: bigint; title: string }) => void,
  ) {
    if (jobs.error) {
      return <LoadError message={loadFailure("Jobs", jobs.error)} onRetry={() => jobs.refetch()} />;
    }
    if (!response) return <Text c="dimmed">Loading Jobs…</Text>;
    if (response.jobs.length === 0) {
      if (url.trail.length > 0) return <Text>No Jobs on this page</Text>;
      return (
        <div>
          <Text fw={600}>Your Shortlist is empty</Text>
          <Text>
            Seen one you like? Choose "☆ Shortlist" and it waits for you here.{" "}
            <Anchor component={Link} to="/jobs" inherit>
              Browse all Jobs
            </Anchor>
          </Text>
        </div>
      );
    }
    return (
      <JobRows
        jobs={response.jobs}
        rules={response.ruleSetId !== 0n ? jobs.data?.rules : undefined}
        actions={actions}
        onIgnore={onIgnore}
        onUnshortlist={onUnshortlist}
      />
    );
  }

  return (
    <>
      <Group gap="md" mb="sm">
        <Title order={2}>Shortlist</Title>
        {response && (
          <Text size="sm" c="dimmed">
            {response.totalCount} jobs
          </Text>
        )}
        <Filters>
          <NativeSelect
            size="xs"
            aria-label="Sort"
            value={sort}
            onChange={(e) => url.setList("sort", e.currentTarget.value)}
            data={[
              { value: "starred", label: "Sort: newest shortlisted" },
              { value: "score", label: "Sort: score" },
            ]}
          />
        </Filters>
      </Group>
      <TriageList url={url} actions={actions} response={response}>
        {list}
      </TriageList>
    </>
  );
}
