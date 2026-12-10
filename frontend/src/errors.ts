// Errors in words for people.
import { Code, ConnectError } from "@connectrpc/connect";

// The messages that browsers give when a request gets no answer, and the answers
// of a proxy whose server is down.
const NO_ANSWER = /failed to fetch|networkerror|load failed|^HTTP 50[234]$/i;

export function unreachable(error: unknown) {
  const { code, rawMessage } = ConnectError.from(error);
  return (code === Code.Unknown || code === Code.Unavailable) && NO_ANSWER.test(rawMessage);
}

// Without the code that starts the message of a ConnectError.
export function errorText(error: unknown) {
  if (unreachable(error)) return "Cannot reach Rexxar. Is the server running?";
  return ConnectError.from(error).rawMessage;
}

export function loadFailure(what: string, error: unknown) {
  return unreachable(error) ? errorText(error) : `Cannot load ${what}: ${errorText(error)}`;
}
