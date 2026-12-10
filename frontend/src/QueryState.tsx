// The loading and error states of one query. Old data stays visible when a
// later load fails.
import { Code, ConnectError } from "@connectrpc/connect";
import { Text } from "@mantine/core";
import { loadFailure } from "./errors";
import { LoadError } from "./LoadError";

type Props = {
  what: string;
  query: { data: unknown; error: Error | null; refetch: () => unknown };
  // What to say when the server does not have it.
  missing?: string;
};

export function QueryState({ what, query, missing }: Props) {
  if (query.error) {
    if (missing && ConnectError.from(query.error).code === Code.NotFound) {
      return <Text role="alert">{missing}</Text>;
    }
    return <LoadError message={loadFailure(what, query.error)} onRetry={() => query.refetch()} />;
  }
  return query.data === undefined ? <Text c="dimmed">Loading {what}…</Text> : null;
}
