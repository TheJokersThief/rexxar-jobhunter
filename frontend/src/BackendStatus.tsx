import { useQuery } from "@connectrpc/connect-query";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

export function BackendStatus() {
  const { data, error } = useQuery(SystemService.method.getStatus);

  if (error) return <small>Backend unavailable: {error.message}</small>;
  if (!data) return <small>Checking the backend…</small>;
  const database = data.databaseReachable
    ? `reachable, schema ${data.schemaVersion}`
    : "unreachable";
  return (
    <small>
      Backend {data.version} · database {database}
    </small>
  );
}
