import { Text, Title } from "@mantine/core";
import { when } from "./format";
import type { SnapshotEntry } from "./gen/rexxar/job/v1/job_pb";

function changes(entry: SnapshotEntry, first: boolean) {
  if (entry.changedFields.length > 0) return `Changed: ${entry.changedFields.join(", ")}`;
  return first ? "First Snapshot" : "No change in a field that the app reads";
}

// The entries come oldest first and show newest first.
export function SnapshotTimeline({ snapshots }: { snapshots: SnapshotEntry[] }) {
  const entries = snapshots.map((entry, i) => ({ entry, i })).reverse();
  return (
    <section aria-label="Snapshot history">
      <Title order={3} mb="xs">
        Snapshot history
      </Title>
      {entries.length === 0 ? (
        <Text size="sm">No Snapshots</Text>
      ) : (
        <ol reversed className="list">
          {entries.map(({ entry, i }) => (
            <li key={i}>
              {when(entry.fetchedTime)}: {changes(entry, i === 0)}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
