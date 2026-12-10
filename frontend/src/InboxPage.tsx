// The landing page: the New Jobs, best first.

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Anchor, Button, Group, Text, Title } from "@mantine/core";
import { useState } from "react";
import { Link, Navigate, useLocation } from "react-router";
import { loadFailure } from "./errors";
import { Filters } from "./Filters";
import { JobService, JobSort, type ListJobsResponse } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { Empty, RuleSetError } from "./JobResults";
import { JobRows } from "./JobRows";
import { type JobsUrl, useJobsUrl } from "./jobsUrl";
import { LoadError } from "./LoadError";
import { lookedToday } from "./lookedAt";
import { MutationError } from "./MutationError";
import { Mark } from "./marks";
import { RuleSetSelect } from "./TopBar";
import { TriageList } from "./TriageList";
import { type JobActions, useJobActions } from "./useJobActions";
import { useJobs } from "./useJobs";
import { useRefresh } from "./useRefresh";
import { type RuleSetChoice, useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";

// The URL names that only All Jobs reads. The list was once at "/", so such a
// link goes there.
const listOnly = ["sort", "closed", "ignored", "disabled"];

export function InboxRoute() {
  const { search } = useLocation();
  const params = new URLSearchParams(search);
  const old = listOnly.some((key) => params.has(key)) || params.get("rules") === "new";
  return old ? <Navigate to={{ pathname: "/jobs", search }} replace /> : <InboxPage />;
}

function UpToDate({ rules }: { rules: number }) {
  // An empty Inbox is also what a new user sees, who has no Jobs at all.
  const any = useQuery(JobService.method.listJobs, { pageSize: 1 });
  if (any.isPending) return <Text c="dimmed">Looking for new Jobs…</Text>;
  if (any.data?.totalCount === 0 && rules === 0) return <Empty paged={false} filtered={false} />;
  const looked = lookedToday();
  return (
    <div className="all-done">
      <Mark />
      <Title order={3}>You're up to date</Title>
      {looked > 0 && (
        <Text fw={600}>
          You looked at {looked} {looked === 1 ? "Job" : "Jobs"} today.
        </Text>
      )}
      <Text>Nice work. New Jobs show here after the next check of the boards.</Text>
      <Group gap="md">
        <Anchor component={Link} to="/shortlist">
          Shortlist
        </Anchor>
        <Anchor component={Link} to="/jobs">
          All Jobs
        </Anchor>
      </Group>
    </div>
  );
}

// "I'm done for now" marks the Jobs of the list as seen. Undo puts the earlier
// time back.
function useDone(url: JobsUrl) {
  const refresh = useRefresh();
  const [done, setDone] = useState<{ id: bigint; previous: Timestamp | undefined }>();
  const finish = useMutation(RuleSetService.method.markRuleSetSeen, {
    onSuccess: (response, request) => {
      setDone({ id: request.id ?? 0n, previous: response.previousViewedTime });
      // A later page has no Jobs left.
      url.resetPage();
      return refresh();
    },
  });
  const undo = useMutation(RuleSetService.method.markRuleSetSeen, {
    onSuccess: async () => {
      await refresh();
      setDone(undefined);
    },
  });
  return { done, finish, undo };
}

type ListProps = {
  url: JobsUrl;
  choice: RuleSetChoice;
  jobs: ReturnType<typeof useJobs>;
  actions: JobActions;
  onIgnore: (job: { id: bigint; title: string }, ignored: boolean) => void;
};

function InboxList({ url, choice, jobs, actions, onIgnore }: ListProps) {
  if (choice.broken) {
    return (
      <Text>
        The Rule Set does not load.{" "}
        <Anchor component={Link} to={{ pathname: "/jobs", search: url.params.toString() }}>
          Fix it on All Jobs
        </Anchor>
      </Text>
    );
  }
  if (jobs.error) {
    return <LoadError message={loadFailure("Jobs", jobs.error)} onRetry={() => jobs.refetch()} />;
  }
  if (!jobs.data) return <Text c="dimmed">Looking for new Jobs…</Text>;
  const { response, rules } = jobs.data;
  if (response.jobs.length === 0)
    return <NoNewJobs paged={url.trail.length > 0} rules={rules.length} />;
  return (
    <JobRows
      jobs={response.jobs}
      rules={response.ruleSetId !== 0n ? rules : undefined}
      actions={actions}
      onIgnore={onIgnore}
    />
  );
}

function NoNewJobs({ paged, rules }: { paged: boolean; rules: number }) {
  return paged ? <Empty paged filtered={false} /> : <UpToDate rules={rules} />;
}

function WithoutRuleSet() {
  return (
    <Text size="sm" c="dimmed" mb="sm">
      A Job is New for 3 days.{" "}
      <Anchor component={Link} to="/jobs?rules=new" inherit>
        Save a Rule Set
      </Anchor>{" "}
      to mark Jobs as seen yourself.
    </Text>
  );
}

function Done({ done, undo }: Pick<ReturnType<typeof useDone>, "done" | "undo">) {
  if (!done) return null;
  return (
    <Group gap="sm" mb="sm" role="status">
      <Text size="sm">Done for now. Marked as seen.</Text>
      <Button
        // The button that had the focus is gone.
        autoFocus
        size="compact-sm"
        variant="default"
        loading={undo.isPending}
        onClick={() => undo.mutate({ id: done.id, time: done.previous })}
      >
        Undo
      </Button>
    </Group>
  );
}

type HeaderProps = {
  choice: RuleSetChoice;
  actions: JobActions;
  response: ListJobsResponse | undefined;
  finish: ReturnType<typeof useDone>["finish"];
};

function InboxHeader({ choice, actions, response, finish }: HeaderProps) {
  const id = response?.ruleSetId;
  return (
    <Group gap="md" mb="sm">
      <Title order={2}>Inbox</Title>
      {response && (
        <Text size="sm" c="dimmed">
          {response.totalCount} new
        </Text>
      )}
      <Filters>
        <RuleSetSelect choice={choice} actions={actions} creatable={false} />
      </Filters>
      {!!id && response.jobs.length > 0 && (
        <Button
          ml="auto"
          size="compact-sm"
          loading={finish.isPending}
          onClick={() => finish.mutate({ id, time: response.listedTime })}
        >
          I'm done for now
        </Button>
      )}
    </Group>
  );
}

// The New Jobs of the chosen Rule Set, best first.
function useNewJobs(url: JobsUrl, choice: RuleSetChoice) {
  const { sets, selected, broken } = choice;
  const jobs = useJobs({
    pageToken: url.trail.at(-1) ?? "",
    showClosed: false,
    showIgnored: false,
    showDisabledCompanies: false,
    sort: JobSort.SCORE,
    newOnly: true,
    definition: undefined,
    ruleSetId: choice.selectedId,
    rules: selected?.ruleSet?.rules ?? [],
    enabled: !sets.isPending && !broken,
  });
  const response = broken ? undefined : jobs.data?.response;
  return { jobs, response };
}

function InboxPage() {
  const url = useJobsUrl();
  const choice = useRuleSetChoice(url.params.get("rules") ?? "");
  const { sets, selected } = choice;
  const { jobs, response } = useNewJobs(url, choice);
  const actions = useJobActions(url, undefined, selected);
  const { done, finish, undo } = useDone(url);
  useTitle("Inbox");

  return (
    <>
      <InboxHeader choice={choice} actions={actions} response={response} finish={finish} />
      {response?.ruleSetId === 0n && <WithoutRuleSet />}
      <Done done={done} undo={undo} />
      <MutationError error={finish.error ?? undo.error} />
      <RuleSetError sets={sets} jobs={jobs} />
      <TriageList url={url} actions={actions} response={response}>
        {(onIgnore) => (
          <InboxList url={url} choice={choice} jobs={jobs} actions={actions} onIgnore={onIgnore} />
        )}
      </TriageList>
    </>
  );
}
