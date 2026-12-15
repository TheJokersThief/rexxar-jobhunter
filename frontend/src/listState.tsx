import { Text } from "@mantine/core";
import type { ReactNode } from "react";
import { loadFailure } from "./errors";
import { LoadError } from "./LoadError";

// What a Job list shows before it has rows: the load error, the wait, or the empty
// page. It is null when there are rows to show. The empty text of the first page
// is the page's own.
export function listState(
  jobs: { error: unknown; refetch: () => unknown },
  response: { jobs: unknown[] } | undefined,
  onLaterPage: boolean,
  empty: ReactNode,
): ReactNode {
  if (jobs.error) {
    return <LoadError message={loadFailure("Jobs", jobs.error)} onRetry={() => jobs.refetch()} />;
  }
  if (!response) return <Text c="dimmed">Loading Jobs…</Text>;
  if (response.jobs.length > 0) return null;
  return onLaterPage ? <Text>No Jobs on this page</Text> : empty;
}
