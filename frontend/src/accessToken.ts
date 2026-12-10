// The shared access token of the server: kept in this browser, sent in a header
// with each call, and asked for again when the server rejects a call.
import { Code, ConnectError, type Interceptor } from "@connectrpc/connect";

export const tokenKey = "rexxar.accessToken";

// "needed": a call had no token. "wrong": the server rejected the token.
type Problem = "needed" | "wrong" | undefined;

export function createAccess() {
  // Holds the token while the page is open, if the browser refuses storage.
  let unstored = "";
  let problem: Problem;
  const listeners = new Set<() => void>();

  function read() {
    try {
      return localStorage.getItem(tokenKey) ?? unstored;
    } catch {
      return unstored;
    }
  }
  function report(next: Problem) {
    problem = next;
    for (const listener of listeners) listener();
  }

  const interceptor: Interceptor = (next) => async (request) => {
    const sent = read();
    if (sent) request.header.set("Authorization", `Bearer ${sent}`);
    try {
      return await next(request);
    } catch (error) {
      // A late answer to a call with an old token says nothing about the new one.
      if (ConnectError.from(error).code === Code.Unauthenticated && sent === read()) {
        report(sent ? "wrong" : "needed");
      }
      throw error;
    }
  };

  return {
    interceptor,
    problem: () => problem,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    save(token: string) {
      unstored = token;
      try {
        localStorage.setItem(tokenKey, token);
      } catch {
        // The token then lasts until the page closes.
      }
      report(undefined);
    },
  };
}

export type Access = ReturnType<typeof createAccess>;
