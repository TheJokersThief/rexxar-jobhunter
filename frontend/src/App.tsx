import type { Client } from "@connectrpc/connect";
import { useEffect, useState } from "react";
import type { GetStatusResponse, SystemService } from "./gen/rexxar/system/v1/system_pb";

type State =
  | { kind: "loading" }
  | { kind: "ready"; status: GetStatusResponse }
  | { kind: "failed"; message: string };

export function App({ client }: { client: Client<typeof SystemService> }) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    client.getStatus({}, { signal: controller.signal }).then(
      (status) => {
        if (!controller.signal.aborted) setState({ kind: "ready", status });
      },
      (error: Error) => {
        if (!controller.signal.aborted) setState({ kind: "failed", message: error.message });
      },
    );
    return () => controller.abort();
  }, [client]);

  return (
    <main>
      <h1>Rexxar Jobhunter</h1>
      {state.kind === "loading" && <p>Checking the backend…</p>}
      {state.kind === "failed" && <p role="alert">Backend unavailable: {state.message}</p>}
      {state.kind === "ready" && (
        <dl>
          <dt>Version</dt>
          <dd>{state.status.version}</dd>
          <dt>Database</dt>
          <dd>
            {state.status.databaseReachable
              ? `reachable, schema ${state.status.schemaVersion}`
              : "unreachable"}
          </dd>
        </dl>
      )}
    </main>
  );
}
