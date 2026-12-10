import { Alert, Anchor, Button, Group, Text } from "@mantine/core";
import type { MouseEvent, RefObject } from "react";
import { Link } from "react-router";
import { loadFailure, unreachable } from "./errors";
import { JobCard } from "./JobCard";
import { type JobsUrl, pageSearch } from "./jobsUrl";
import { LoadError } from "./LoadError";
import type { JobActions } from "./useJobActions";
import type { JobList } from "./useJobList";
import type { RuleSetChoice } from "./useRuleSetChoice";

export function RuleSetError({
  sets,
  jobs,
}: {
  sets: RuleSetChoice["sets"];
  jobs: JobList["jobs"];
}) {
  if (!sets.error) return null;
  // A server that is down also fails the Jobs, whose error says it once.
  if (unreachable(sets.error) && (!jobs.data || jobs.error)) return null;
  return (
    <LoadError message={loadFailure("Rule Sets", sets.error)} onRetry={() => sets.refetch()} />
  );
}

type Props = {
  url: JobsUrl;
  choice: RuleSetChoice;
  list: JobList;
  actions: JobActions;
  onIgnore: (job: { id: bigint; title: string }, ignored: boolean) => void;
};

function Empty({ paged, filtered }: { paged: boolean; filtered: boolean }) {
  if (paged) return <Text>No Jobs on this page</Text>;
  if (filtered) return <Text>No Jobs match these Rules</Text>;
  return (
    <div>
      <Text fw={600}>No Jobs yet</Text>
      <Text>
        <Anchor component={Link} to="/companies" inherit>
          Add a Company
        </Anchor>{" "}
        with a Greenhouse, Lever or Ashby job board. Its Jobs show here after the first Poll; reload
        the page to see them.
      </Text>
    </div>
  );
}

export function JobResults({ url, choice, list, actions, onIgnore }: Props) {
  const { selected, broken } = choice;
  const { jobs, response, scored, rules } = list;
  if (broken && selected) {
    return (
      <Alert color="red">
        <Text size="sm" mb="sm">
          The Rule Set "{selected.name}" does not load: {broken}
        </Text>
        <Button
          size="compact-sm"
          color="red"
          disabled={actions.busy}
          onClick={() => actions.remove(selected)}
        >
          Delete Rule Set
        </Button>
      </Alert>
    );
  }
  if (jobs.error) {
    return (
      <LoadError
        message={loadFailure("Jobs", jobs.error)}
        onRetry={() => {
          if (choice.sets.error) void choice.sets.refetch();
          void jobs.refetch();
        }}
      />
    );
  }
  if (!response) return <Text c="dimmed">Loading Jobs…</Text>;
  if (response.jobs.length === 0) {
    return <Empty paged={url.trail.length > 0} filtered={rules.length > 0} />;
  }
  return (
    <div className="jobs">
      {response.jobs.map((job) => (
        <JobCard
          key={String(job.id)}
          job={job}
          rules={scored ? rules : undefined}
          busy={actions.busy}
          error={actions.rowFailure?.id === job.id ? actions.rowFailure.message : undefined}
          onIgnore={(ignored) =>
            onIgnore({ id: job.id, title: job.title || "Untitled posting" }, ignored)
          }
        />
      ))}
    </div>
  );
}

type PagesProps = {
  url: JobsUrl;
  next: string | undefined;
  // The list that the pages are of. Another page starts at its top.
  list: RefObject<HTMLElement | null>;
};

function toTop(event: MouseEvent, list: HTMLElement | null) {
  // These open the page in another tab or window.
  if (event.metaKey || event.ctrlKey || event.shiftKey) return;
  list?.focus({ preventScroll: true });
  list?.scrollIntoView();
}

export function Pages({ url, next, list }: PagesProps) {
  const { params, trail } = url;
  return (
    <Group component="nav" aria-label="Pages" gap="sm" mt="sm">
      {trail.length > 0 && (
        <Button
          component={Link}
          size="compact-sm"
          variant="default"
          onClick={(event: MouseEvent) => toTop(event, list.current)}
          to={{ search: pageSearch(params, trail.slice(0, -1)) }}
        >
          Previous
        </Button>
      )}
      {next && (
        <Button
          component={Link}
          size="compact-sm"
          variant="default"
          onClick={(event: MouseEvent) => toTop(event, list.current)}
          to={{ search: pageSearch(params, [...trail, next]) }}
        >
          Next
        </Button>
      )}
    </Group>
  );
}
