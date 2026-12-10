import { ConnectError } from "@connectrpc/connect";
import { Text } from "@mantine/core";

// The message of a ConnectError starts with its code, which says nothing to a user.
export function MutationError({ error }: { error: Error | null }) {
  return (
    error && (
      <Text role="alert" size="xs" c="red">
        {ConnectError.from(error).rawMessage}
      </Text>
    )
  );
}
