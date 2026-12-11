// One Rule of the editor: a one-line summary that expands to its inputs.
import { useId } from "react";
import { RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { RuleFields } from "./RuleFields";
import { type DraftRule, describeDraft } from "./ruleDraft";

type Props = {
  rule: DraftRule;
  error: string | undefined;
  open: boolean;
  onToggle: (open: boolean) => void;
  onChange: (rule: DraftRule) => void;
  onRemove: () => void;
};

function effect({ kind, weight }: DraftRule) {
  if (kind === RuleKind.REQUIRE) return "require";
  if (kind === RuleKind.EXCLUDE) return "exclude";
  return Number(weight) > 0 ? `+${Number(weight)}` : weight || "weight";
}

export function RuleRow({ rule, error, open, onToggle, onChange, onRemove }: Props) {
  const body = useId();
  // An error is never hidden.
  const expanded = open || error !== undefined;
  const name = rule.name.trim();
  const matches = describeDraft(rule);
  return (
    <li className="rule">
      <button
        type="button"
        className="rule-summary"
        aria-expanded={expanded}
        aria-controls={expanded ? body : undefined}
        aria-disabled={error !== undefined || undefined}
        title={[effect(rule), name, matches].filter(Boolean).join(" · ")}
        onClick={() => error === undefined && onToggle(!open)}
      >
        <svg viewBox="0 0 8 8" width="8" height="8" aria-hidden="true">
          <path d="M2 0l4 4-4 4z" fill="currentColor" />
        </svg>
        <span className={error === undefined ? "rule-line" : "rule-line invalid"}>
          {/* The spaces keep the parts apart for a screen reader. */}
          <b className="points">{effect(rule)}</b> {name && <b>{name}</b>} <span>{matches}</span>
        </span>
      </button>
      {expanded && (
        <div id={body}>
          <RuleFields
            label={name || matches}
            rule={rule}
            error={error}
            onChange={onChange}
            onRemove={onRemove}
          />
        </div>
      )}
    </li>
  );
}
