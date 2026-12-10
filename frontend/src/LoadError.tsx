import { Alert, Button, Text } from "@mantine/core";

export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <Alert color="red" my="sm">
      <Text size="sm" mb="sm">
        {message}
      </Text>
      <Button color="red" variant="outline" onClick={onRetry}>
        Retry
      </Button>
    </Alert>
  );
}
