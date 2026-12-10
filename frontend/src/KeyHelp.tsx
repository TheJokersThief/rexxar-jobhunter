import { Button, Group, Text } from "@mantine/core";

const keys = [
  ["j / k", "Next or previous Job"],
  ["s", "Shortlist, or remove"],
  ["x", "Not for me, or bring back"],
  ["u", "Undo"],
  ["o", "Open the original posting"],
  ["?", "Show these keys"],
] as const;

type Props = { open: boolean; onToggle: () => void };

// Not a modal: the list stays in use, and Escape or the button closes it.
export function KeyHelp({ open, onToggle }: Props) {
  return (
    <>
      <Group gap="sm" mt="sm">
        <Text size="xs" c="dimmed">
          j/k move · s shortlist · x not for me · u undo
        </Text>
        <Button size="compact-xs" aria-expanded={open} onClick={onToggle}>
          Keys (?)
        </Button>
      </Group>
      {open && (
        <div role="dialog" aria-label="Keyboard keys" className="keys">
          <dl>
            {keys.map(([key, what]) => (
              <div key={key}>
                <dt>
                  <kbd>{key}</kbd>
                </dt>
                <dd>{what}</dd>
              </div>
            ))}
          </dl>
          <Button size="compact-sm" onClick={onToggle}>
            Close
          </Button>
        </div>
      )}
    </>
  );
}
