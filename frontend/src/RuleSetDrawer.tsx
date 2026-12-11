import { Alert, Box, Button, Fieldset, Group, Paper, Stack, TextInput, Title } from "@mantine/core";
import { type CSSProperties, type ReactNode, useEffect, useRef, useState } from "react";
import { DrawerResizer } from "./DrawerResizer";
import { RuleRow } from "./RuleRow";
import { type DraftRule, newRule } from "./ruleDraft";
import { useDrawerWidth } from "./useDrawerWidth";

export type Draft = { name: string; rules: DraftRule[] };

type Props = {
  draft: Draft;
  // Identifies the Rule Set, so that an expanded Rule stays with its own set.
  draftKey: string;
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
  const width = useDrawerWidth();
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set<string>());
  const rowKey = (rule: DraftRule) => `${props.draftKey}:${rule.id}`;
  const setRowOpen = (key: string, expand: boolean) =>
    setOpen((all) => {
      const next = new Set(all);
      if (expand) next.add(key);
      else next.delete(key);
      return next;
    });
  const addRule = () => {
    const rule = newRule();
    setRowOpen(rowKey(rule), true);
    setRules([...draft.rules, rule]);
  };

  useEffect(() => ref.current?.focus(), []);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <Box
      component="aside"
      className="drawer"
      ref={ref}
      tabIndex={-1}
      aria-label="Rule Set editor"
      // The CSSOM sets this, which the Content-Security-Policy allows.
      style={{ "--drawer-width": `${width.value}px` } as CSSProperties}
    >
      <DrawerResizer {...width} />
      <div className="drawer-body">
        <Group justify="space-between" mb="sm">
          <Title order={3}>Rules</Title>
          <Button variant="subtle" color="gray" onClick={onClose}>
            Close
          </Button>
        </Group>
        <Paper role="status" className="preview" px="sm" py="xs" mb="sm" fz="sm">
          {props.preview}
        </Paper>
        <Fieldset variant="unstyled" disabled={props.busy}>
          <Stack gap="sm">
            <TextInput
              label="Name"
              value={draft.name}
              onChange={(e) => onChange({ ...draft, name: e.currentTarget.value })}
              error={props.dirty ? props.nameError : undefined}
            />
            <ul className="plain-list rules" aria-label="Rules">
              {draft.rules.map((rule, i) => (
                <RuleRow
                  key={rule.id}
                  rule={rule}
                  error={errors[i]}
                  open={open.has(rowKey(rule))}
                  onToggle={(expand) => setRowOpen(rowKey(rule), expand)}
                  onChange={(next) => {
                    // A fix of an error must not collapse the Rule under the user.
                    setRowOpen(rowKey(rule), true);
                    setRules(draft.rules.map((r, k) => (k === i ? next : r)));
                  }}
                  onRemove={() => setRules(draft.rules.filter((_, k) => k !== i))}
                />
              ))}
            </ul>
            <Button
              style={{ alignSelf: "start" }}
              disabled={draft.rules.length >= 50}
              onClick={addRule}
            >
              Add Rule
            </Button>
            <Group gap="sm">
              <Button
                variant="filled"
                disabled={!props.dirty || invalid || props.nameError !== undefined}
                onClick={props.onSave}
              >
                Save
              </Button>
              <Button disabled={!props.dirty} onClick={props.onDiscard}>
                Discard changes
              </Button>
            </Group>
            <Group gap="sm">
              <Button onClick={props.onNew}>New Rule Set</Button>
              {saved && (
                <>
                  <Button disabled={saved.isDefault} onClick={props.onSetDefault}>
                    {saved.isDefault ? "Is the default" : "Set as default"}
                  </Button>
                  <Button color="red" variant="light" onClick={props.onDelete}>
                    Delete Rule Set
                  </Button>
                </>
              )}
            </Group>
          </Stack>
        </Fieldset>
        {props.failure && (
          <Alert color="red" mt="sm">
            {props.failure}
          </Alert>
        )}
      </div>
    </Box>
  );
}
