import { Button, Group, Notification, Text } from "@mantine/core";
import type { Ref } from "react";

type Props = {
  ref?: Ref<HTMLDivElement>;
  job: { id: bigint; title: string } | undefined;
  // What happened to the Job.
  message?: (title: string) => string;
  busy: boolean;
  onUndo: (job: { id: bigint; title: string }) => void;
  onClose: () => void;
};

const ignored = (title: string) => `Marked "${title}" not for me.`;

export function IgnoredToast({ ref, job, message = ignored, busy, onUndo, onClose }: Props) {
  return (
    // Always on the page: screen readers announce only changes of a live region.
    <div aria-live="polite" aria-atomic="true" className="toast" ref={ref}>
      {job && (
        <Notification
          // The Notification is an "alert" by default, which interrupts.
          role="none"
          withBorder
          closeButtonProps={{ "aria-label": "Close" }}
          onClose={onClose}
        >
          <Group gap="sm" wrap="nowrap">
            <Text size="sm">{message(job.title)}</Text>
            <Button size="compact-sm" disabled={busy} onClick={() => onUndo(job)}>
              Undo
            </Button>
          </Group>
        </Notification>
      )}
    </div>
  );
}
