// Asks for the access token when the server wants one. The application stays
// mounted behind the question, so unsaved edits are not lost.
import { Button, Group, Stack, Text, TextInput } from "@mantine/core";
import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState, useSyncExternalStore } from "react";
import type { Access } from "./accessToken";

export function TokenGate({ access, children }: { access: Access; children: ReactNode }) {
  const problem = useSyncExternalStore(access.subscribe, access.problem);
  const queryClient = useQueryClient();

  function save(token: string) {
    access.save(token);
    // Not resetQueries: that drops the data, which unmounts the editors.
    void queryClient.invalidateQueries();
  }

  return (
    <>
      {problem && <TokenPrompt wrong={problem === "wrong"} onSave={save} />}
      <div hidden={problem !== undefined}>{children}</div>
    </>
  );
}

function TokenPrompt({ wrong, onSave }: { wrong: boolean; onSave: (token: string) => void }) {
  const [token, setToken] = useState("");
  return (
    <Stack
      component="form"
      gap="sm"
      p="lg"
      maw={420}
      onSubmit={(event) => {
        // The browser must not send the form, which would reload the page.
        event.preventDefault();
        onSave(token.trim());
      }}
    >
      <Text>This server needs an access token.</Text>
      {wrong && (
        <Text role="alert" size="sm" c="red">
          The server did not accept that token.
        </Text>
      )}
      {/* The input has no name, so the token can never go into a URL. */}
      <Group gap="sm" align="end" wrap="nowrap">
        <TextInput
          label="Access token"
          flex={1}
          type="password"
          autoComplete="current-password"
          required
          withAsterisk={false}
          // A header can only carry printable ASCII.
          pattern="\s*[!-~]+\s*"
          title="Printable characters without spaces"
          value={token}
          onChange={(event) => setToken(event.currentTarget.value)}
        />
        <Button type="submit" variant="filled" size="xs">
          Save
        </Button>
      </Group>
    </Stack>
  );
}
