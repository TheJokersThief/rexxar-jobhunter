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
    <label>
      Rule Set{" "}
      <select
        // A switch would unlock the editor while its save still runs.
        disabled={actions.busy}
        value={creating ? "new" : String(selectedId ?? "")}
        onChange={(e) => actions.select(e.target.value)}
      >
        {!creating && !selected && <option value={String(selectedId ?? "")}>None</option>}
        {list.map((set) => (
          <option key={String(set.id)} value={String(set.id)}>
            {set.name}
            {set.isDefault ? " (default)" : ""}
          </option>
        ))}
        <option value="new">New Rule Set (unsaved)</option>
      </select>
    </label>
  );
}

function ListControls({ url }: { url: JobsUrl }) {
  return (
    <>
      <fieldset className="rule-row toggles">
        <legend>Show</legend>
        {toggles.map(([key, label]) => (
          <label key={key}>
            <input
              type="checkbox"
              checked={url.shows(key)}
              onChange={(e) => url.setList(key, e.target.checked ? "1" : undefined)}
            />{" "}
            {label}
          </label>
        ))}
      </fieldset>
      <label>
        Sort{" "}
        <select value={url.sort} onChange={(e) => url.setList("sort", e.target.value)}>
          <option value="score">score</option>
          <option value="age">newest</option>
          <option value="title">title</option>
        </select>
      </label>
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
    <div className="top-bar">
      <h2>Jobs</h2>
      <RuleSetSelect choice={choice} actions={actions} />
      {total !== undefined && <span>{total} jobs</span>}
      <ListControls url={props.url} />
      {props.dirty && <span>Unsaved changes</span>}
      {props.updating && <span>Updating…</span>}
      {seeable !== undefined && (
        <button
          type="button"
          className="push-right"
          disabled={actions.busy}
          onClick={() => actions.markSeen(seeable)}
        >
          Mark all seen
        </button>
      )}
      <button
        type="button"
        className={seeable === undefined ? "push-right" : undefined}
        ref={props.opener}
        aria-expanded={props.open}
        disabled={!choice.editable}
        onClick={props.onToggle}
      >
        Edit rules
      </button>
    </div>
  );
}
