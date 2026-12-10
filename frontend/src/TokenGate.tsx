// Asks for the access token when the server wants one. The application stays
// mounted behind the question, so unsaved edits are not lost.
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
    <form
      className="shell"
      onSubmit={(event) => {
        // The browser must not send the form, which would reload the page.
        event.preventDefault();
        onSave(token.trim());
      }}
    >
      <p>This server needs an access token.</p>
      {wrong && <p role="alert">The server did not accept that token.</p>}
      {/* The input has no name, so the token can never go into a URL. */}
      <label>
        Access token{" "}
        <input
          type="password"
          autoComplete="current-password"
          required
          // A header can only carry printable ASCII.
          pattern="\s*[!-~]+\s*"
          title="Printable characters without spaces"
          value={token}
          onChange={(event) => setToken(event.target.value)}
        />
      </label>{" "}
      <button type="submit">Save</button>
    </form>
  );
}
