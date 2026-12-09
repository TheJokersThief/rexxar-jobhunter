import { type ReactNode, useEffect, useRef } from "react";
import { RuleFields } from "./RuleFields";
import { type DraftRule, newRule } from "./ruleDraft";

export type Draft = { name: string; rules: DraftRule[] };

type Props = {
  draft: Draft;
  // Why each Rule is not complete, in the order of the Rules.
  errors: (string | undefined)[];
  nameError: string | undefined;
  busy: boolean;
  dirty: boolean;
  // Undefined for a Rule Set that is not saved yet.
  saved: { isDefault: boolean } | undefined;
  // The match count and the top Job.
  preview: ReactNode;
  failure: string | undefined;
  onChange: (draft: Draft) => void;
  onSave: () => void;
  onDiscard: () => void;
  onNew: () => void;
  onSetDefault: () => void;
  onDelete: () => void;
  onClose: () => void;
};

export function RuleSetDrawer(props: Props) {
  const { draft, errors, onChange, onClose, saved } = props;
  const ref = useRef<HTMLElement>(null);
  const setRules = (rules: DraftRule[]) => onChange({ ...draft, rules });
  const invalid = errors.some(Boolean);

  useEffect(() => ref.current?.focus(), []);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <aside className="drawer" ref={ref} tabIndex={-1} aria-label="Rule Set editor">
      <div className="rule-row drawer-head">
        <h3>Rules</h3>
        <button type="button" onClick={onClose}>
          Close
        </button>
      </div>
      <div role="status" className="preview">
        {props.preview}
      </div>
      <fieldset className="plain" disabled={props.busy}>
        <label className="stacked">
          Name
          <input
            value={draft.name}
            onChange={(e) => onChange({ ...draft, name: e.target.value })}
          />
        </label>
        {props.dirty && props.nameError && <p className="rule-error">{props.nameError}</p>}
        {draft.rules.map((rule, i) => (
          <RuleFields
            key={rule.id}
            number={i + 1}
            rule={rule}
            error={errors[i]}
            onChange={(next) => setRules(draft.rules.map((r, k) => (k === i ? next : r)))}
            onRemove={() => setRules(draft.rules.filter((_, k) => k !== i))}
          />
        ))}
        <button
          type="button"
          className="add-rule"
          disabled={draft.rules.length >= 50}
          onClick={() => setRules([...draft.rules, newRule()])}
        >
          Add Rule
        </button>
        <div className="rule-row">
          <button
            type="button"
            disabled={!props.dirty || invalid || props.nameError !== undefined}
            onClick={props.onSave}
          >
            Save
          </button>
          <button type="button" disabled={!props.dirty} onClick={props.onDiscard}>
            Discard changes
          </button>
        </div>
        <div className="rule-row">
          <button type="button" onClick={props.onNew}>
            New Rule Set
          </button>
          {saved && (
            <>
              <button type="button" disabled={saved.isDefault} onClick={props.onSetDefault}>
                {saved.isDefault ? "Is the default" : "Set as default"}
              </button>
              <button type="button" onClick={props.onDelete}>
                Delete Rule Set
              </button>
            </>
          )}
        </div>
      </fieldset>
      {props.failure && <p role="alert">{props.failure}</p>}
    </aside>
  );
}
