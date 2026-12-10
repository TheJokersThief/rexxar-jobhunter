import { Alert, Box, Button, Fieldset, Group, Paper, Stack, TextInput, Title } from "@mantine/core";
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
    <Box component="aside" className="drawer" ref={ref} tabIndex={-1} aria-label="Rule Set editor">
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
          <Button
            style={{ alignSelf: "start" }}
            disabled={draft.rules.length >= 50}
            onClick={() => setRules([...draft.rules, newRule()])}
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
    </Box>
  );
}
