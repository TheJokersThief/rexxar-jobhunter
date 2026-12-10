// The loading and error states of one query. Old data stays visible when a
// later load fails.
import { Text } from "@mantine/core";
import { LoadError } from "./LoadError";

type Props = {
  what: string;
  query: { data: unknown; error: { message: string } | null; refetch: () => unknown };
};

export function QueryState({ what, query }: Props) {
  if (query.error) {
    return (
      <LoadError
        message={`Cannot load ${what}: ${query.error.message}`}
        onRetry={() => query.refetch()}
      />
    );
  }
  return query.data === undefined ? <Text c="dimmed">Loading {what}…</Text> : null;
}
