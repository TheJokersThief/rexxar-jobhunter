import { Alert, Anchor, Button, Group, Text } from "@mantine/core";
import { Link } from "react-router";
import { JobCard } from "./JobCard";
import { type JobsUrl, pageSearch } from "./jobsUrl";
import { LoadError } from "./LoadError";
import type { JobActions } from "./useJobActions";
import type { JobList } from "./useJobList";
import type { RuleSetChoice } from "./useRuleSetChoice";

export function RuleSetError({ sets }: { sets: RuleSetChoice["sets"] }) {
  if (!sets.error) return null;
  return (
    <LoadError
      message={`Cannot load Rule Sets: ${sets.error.message}`}
      onRetry={() => sets.refetch()}
    />
  );
}

type Props = {
  url: JobsUrl;
  choice: RuleSetChoice;
  list: JobList;
  actions: JobActions;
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

export function JobResults({ url, choice, list, actions }: Props) {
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
        message={`Cannot load Jobs: ${jobs.error.message}`}
        onRetry={() => jobs.refetch()}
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
          onIgnore={(ignored) => actions.setIgnored(job.id, ignored)}
        />
      ))}
    </div>
  );
}

export function Pages({ url, next }: { url: JobsUrl; next: string | undefined }) {
  const { params, trail } = url;
  return (
    <Group component="nav" aria-label="Pages" gap="sm" mt="sm">
      {trail.length > 0 && (
        <Button
          component={Link}
          size="compact-sm"
          variant="default"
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
          to={{ search: pageSearch(params, [...trail, next]) }}
        >
          Next
        </Button>
      )}
    </Group>
  );
}
