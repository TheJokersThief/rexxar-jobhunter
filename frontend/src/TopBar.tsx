import { Button, Checkbox, Group, NativeSelect, Text, Title } from "@mantine/core";
import type { Ref } from "react";
import type { JobsUrl } from "./jobsUrl";
import type { JobActions } from "./useJobActions";
import type { RuleSetChoice } from "./useRuleSetChoice";

// The URL names of the hide toggles. Each one is "1" when its Jobs show.
const toggles = [
  ["closed", "closed"],
  ["ignored", "ignored"],
  ["disabled", "disabled Companies"],
] as const;

function RuleSetSelect({ choice, actions }: { choice: RuleSetChoice; actions: JobActions }) {
  const { list, creating, selected, selectedId } = choice;
  if (list.length === 0 && !creating) return null;
  return (
    <NativeSelect
      size="xs"
      aria-label="Rule Set"
      // A switch would unlock the editor while its save still runs.
      disabled={actions.busy}
      value={creating ? "new" : String(selectedId ?? "")}
      onChange={(e) => actions.select(e.currentTarget.value)}
    >
      {!creating && !selected && <option value={String(selectedId ?? "")}>None</option>}
      {list.map((set) => (
        <option key={String(set.id)} value={String(set.id)}>
          {set.name}
          {set.isDefault ? " (default)" : ""}
        </option>
      ))}
      <option value="new">New Rule Set (unsaved)</option>
    </NativeSelect>
  );
}

function ListControls({ url }: { url: JobsUrl }) {
  return (
    <>
      <NativeSelect
        size="xs"
        aria-label="Sort"
        value={url.sort}
        onChange={(e) => url.setList("sort", e.currentTarget.value)}
        data={[
          { value: "score", label: "Sort: score" },
          { value: "age", label: "Sort: newest" },
          { value: "title", label: "Sort: title" },
        ]}
      />
      <Group gap="sm" role="group" aria-label="Show">
        <Text size="xs" c="dimmed">
          Show
        </Text>
        {toggles.map(([key, label]) => (
          <Checkbox
            key={key}
            size="xs"
            label={label}
            checked={url.shows(key)}
            onChange={(e) => url.setList(key, e.currentTarget.checked ? "1" : undefined)}
          />
        ))}
      </Group>
    </>
  );
}

type Props = {
  url: JobsUrl;
  choice: RuleSetChoice;
  actions: JobActions;
  total: number | undefined;
  dirty: boolean;
  updating: boolean;
  // The saved Rule Set of the visible results, when they can be marked as seen.
  seeable: bigint | undefined;
  opener: Ref<HTMLButtonElement>;
  open: boolean;
  onToggle: () => void;
};

export function TopBar(props: Props) {
  const { choice, actions, total, seeable } = props;
  return (
    <Group gap="md" mb="sm">
      <Title order={2}>Jobs</Title>
      {total !== undefined && (
        <Text size="sm" c="dimmed">
          {total} jobs
        </Text>
      )}
      <RuleSetSelect choice={choice} actions={actions} />
      <ListControls url={props.url} />
      {props.dirty && <Text size="sm">Unsaved changes</Text>}
      {props.updating && (
        <Text size="sm" c="dimmed">
          Updating…
        </Text>
      )}
      <Group gap="sm" ml="auto">
        {seeable !== undefined && (
          <Button
            size="compact-sm"
            variant="default"
            disabled={actions.busy}
            onClick={() => actions.markSeen(seeable)}
          >
            Mark all seen
          </Button>
        )}
        <Button
          size="compact-sm"
          variant="default"
          ref={props.opener}
          aria-expanded={props.open}
          disabled={!choice.editable}
          onClick={props.onToggle}
        >
          Edit rules
        </Button>
      </Group>
    </Group>
  );
}
