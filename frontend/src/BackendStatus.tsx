import { useQuery } from "@connectrpc/connect-query";
import { Group, Text } from "@mantine/core";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

// A server can go down, and come back, while the page is open.
const REFRESH_MS = 10_000;

// Says something only when something is wrong.
export function BackendStatus() {
  const { data, error } = useQuery(
    SystemService.method.getStatus,
    {},
    { refetchInterval: REFRESH_MS },
  );
  const problem = error
    ? "Not connected"
    : data && !data.databaseReachable
      ? "The database is unreachable"
      : undefined;

  return (
    <Group gap="xs" wrap="nowrap" aria-live="polite">
      {problem && (
        <>
          <span className="dot" aria-hidden="true" />
          <Text size="xs" c="red">
            {problem}
          </Text>
        </>
      )}
    </Group>
  );
}
