import { Text } from "@mantine/core";
import { errorText } from "./errors";

export function MutationError({ error }: { error: Error | null }) {
  return (
    error && (
      <Text role="alert" size="xs" c="red">
        {errorText(error)}
      </Text>
    )
  );
}
