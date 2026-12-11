// The unsaved edits of the chosen Rule Set, their checks and their preview.
import { type Dispatch, type SetStateAction, useEffect, useMemo, useState } from "react";
import type { Rule } from "./gen/rexxar/rules/v1/rules_pb";
import type { SavedRuleSet } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import type { Draft } from "./RuleSetDrawer";
import { bytes, type DraftRule, toDraft, toRule } from "./ruleDraft";
import { rulesJson } from "./useJobs";

const DEBOUNCE_MS = 400;

// The ids of saved Rules follow their position, so a reload keeps the inputs.
function savedDraft(set: SavedRuleSet | undefined): Draft {
  const rules = set?.ruleSet?.rules ?? [];
  return {
    name: set?.name ?? "",
    rules: rules.map((rule, i) => ({ ...toDraft(rule), id: `saved-${i}` })),
  };
}

// The id only identifies an input row, so it is not an edit.
const content = (rules: DraftRule[]) => JSON.stringify(rules.map(({ id: _, ...rule }) => rule));

// What can change the results: all but the names of the Rules.
export const matching = (rules: DraftRule[]) =>
  content(rules.map((rule) => ({ ...rule, name: "" })));

function checkName(name: string) {
  if (!name) return "Enter a name to save.";
  if (bytes(name) > 100) return "The name is too long.";
}

function check(draft: Draft) {
  const built = draft.rules.map(toRule);
  const errors = built.map((rule) => (typeof rule === "string" ? rule : undefined));
  const valid = built.filter((rule): rule is Rule => typeof rule !== "string");
  const name = draft.name.trim();
  return {
    errors,
    valid,
    complete: valid.length === built.length,
    name,
    nameError: checkName(name),
  };
}

function usePreview(draftKey: string, wanted: string | undefined, rulesDirty: boolean) {
  // A draft that is already dirty on mount previews at once, so a return from
  // another screen does not show the saved Rules first.
  const [preview, setPreview] = useState(() =>
    wanted === undefined ? undefined : { draftKey, json: wanted },
  );
  useEffect(() => {
    if (!rulesDirty) setPreview(undefined);
    if (wanted === undefined) return;
    const timer = setTimeout(() => setPreview({ draftKey, json: wanted }), DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [draftKey, wanted, rulesDirty]);
  return {
    previewJson: rulesDirty && preview?.draftKey === draftKey ? preview.json : undefined,
    clearPreview: () => setPreview(undefined),
  };
}

// Unsaved edits are kept for each Rule Set, so a switch loses nothing.
export type Drafts = [Record<string, Draft>, Dispatch<SetStateAction<Record<string, Draft>>>];

export function useRuleDraft(
  selected: SavedRuleSet | undefined,
  draftKey: string,
  [drafts, setDrafts]: Drafts,
) {
  const saved = useMemo(() => savedDraft(selected), [selected]);
  const draft = drafts[draftKey] ?? saved;
  const rulesDirty = matching(draft.rules) !== matching(saved.rules);
  const dirty = draft.name !== saved.name || content(draft.rules) !== content(saved.rules);
  const checked = check(draft);

  // An incomplete Rule keeps the last preview.
  const wanted = rulesDirty && checked.complete ? rulesJson(checked.valid) : undefined;
  const { previewJson, clearPreview } = usePreview(draftKey, wanted, rulesDirty);

  return {
    ...checked,
    draft,
    dirty,
    wanted,
    previewJson,
    setDraft: (value: Draft) => setDrafts((all) => ({ ...all, [draftKey]: value })),
    dropDraft: () => {
      setDrafts(({ [draftKey]: _, ...rest }) => rest);
      clearPreview();
    },
  };
}

export type RuleDraft = ReturnType<typeof useRuleDraft>;
