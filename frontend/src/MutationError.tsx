import { ConnectError } from "@connectrpc/connect";

// The message of a ConnectError starts with its code, which says nothing to a user.
export function MutationError({ error }: { error: Error | null }) {
  return error && <p role="alert">{ConnectError.from(error).rawMessage}</p>;
}
