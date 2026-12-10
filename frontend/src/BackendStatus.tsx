import { useQuery } from "@connectrpc/connect-query";
import { Group, Text } from "@mantine/core";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

export function BackendStatus() {
  const { data, error } = useQuery(SystemService.method.getStatus);
  const database = data?.databaseReachable
    ? `reachable, schema ${data.schemaVersion}`
    : "unreachable";
  const text = error
    ? `Backend unavailable: ${error.message}`
    : data
      ? `Backend ${data.version} · database ${database}`
      : "Checking the backend…";
  const state = error || (data && !data.databaseReachable) ? "bad" : data ? "ok" : "";

  return (
    <Group gap="xs" wrap="nowrap">
      <span className={`dot ${state}`} aria-hidden="true" />
      <Text size="xs" c="dimmed">
        {text}
      </Text>
    </Group>
  );
}
