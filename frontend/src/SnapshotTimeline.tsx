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
      <h3>Snapshot history</h3>
      {entries.length === 0 ? (
        <p>No Snapshots</p>
      ) : (
        <ol reversed>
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
