// @vitest-environment jsdom
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider, useQuery } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { createAccess, tokenKey } from "./accessToken";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { TokenGate } from "./TokenGate";
import { Theme } from "./testApp";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// Renders the App against a backend that wants the token, and returns the
// Authorization headers that it received.
function renderGuarded() {
  const headers: (string | null)[] = [];
  const access = createAccess();
  const guard = (header: string | null) => {
    headers.push(header);
    if (header !== "Bearer s3cret") {
      throw new ConnectError("this server needs the access token", Code.Unauthenticated);
    }
  };
  const transport = createRouterTransport(
    (router) => {
      router.service(SystemService, {
        getStatus: (_, context) => {
          guard(context.requestHeader.get("Authorization"));
          return { version: "v-test" };
        },
      });
      router.service(JobService, {
        listJobs: (_, context) => {
          guard(context.requestHeader.get("Authorization"));
          return {};
        },
      });
      router.service(RuleSetService, {
        listRuleSets: (_, context) => {
          guard(context.requestHeader.get("Authorization"));
          return {};
        },
      });
    },
    { transport: { interceptors: [access.interceptor] } },
  );
  render(
    <TransportProvider transport={transport}>
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <MemoryRouter>
          <TokenGate access={access}>
            <App />
          </TokenGate>
        </MemoryRouter>
      </QueryClientProvider>
    </TransportProvider>,
    { wrapper: Theme },
  );
  return headers;
}

function enter(token: string) {
  fireEvent.change(screen.getByLabelText("Access token"), { target: { value: token } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
}

test("asks for the token, keeps it, and loads the data", async () => {
  const headers = renderGuarded();

  await screen.findByLabelText("Access token");
  expect(screen.queryByRole("navigation", { name: "Main" })).toBeNull();
  expect(headers).toContain(null);
  enter(" s3cret ");

  expect(await screen.findByText("No Jobs yet")).toBeDefined();
  expect(await screen.findByText("The database is unreachable")).toBeDefined();
  expect(screen.queryByLabelText("Access token")).toBeNull();
  expect(screen.getByRole("navigation", { name: "Main" })).toBeDefined();
  expect(localStorage.getItem(tokenKey)).toBe("s3cret");
});

test("asks again when the server rejects the token", async () => {
  renderGuarded();

  await screen.findByLabelText("Access token");
  enter("wrong");

  expect((await screen.findByRole("alert")).textContent).toContain("did not accept");
  enter("s3cret");
  expect(await screen.findByText("No Jobs yet")).toBeDefined();
  expect(screen.queryByLabelText("Access token")).toBeNull();
});

// An editor that exists only while its query has data.
function Editor() {
  const status = useQuery(SystemService.method.getStatus);
  return status.data ? <input aria-label="Draft" /> : null;
}

test("keeps unsaved edits when the token changes", async () => {
  let wanted = "Bearer old";
  localStorage.setItem(tokenKey, "old");
  const access = createAccess();
  const transport = createRouterTransport(
    (router) => {
      router.service(SystemService, {
        getStatus: async (_, context) => {
          // A slow answer, so that a query without data gets to the screen.
          await new Promise((resolve) => setTimeout(resolve, 20));
          if (context.requestHeader.get("Authorization") !== wanted) {
            throw new ConnectError("no", Code.Unauthenticated);
          }
          return {};
        },
      });
    },
    { transport: { interceptors: [access.interceptor] } },
  );
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>
        <TokenGate access={access}>
          <Editor />
        </TokenGate>
      </QueryClientProvider>
    </TransportProvider>,
    { wrapper: Theme },
  );
  fireEvent.change(await screen.findByLabelText("Draft"), { target: { value: "unsaved" } });

  wanted = "Bearer s3cret";
  await act(() => queryClient.invalidateQueries());
  await screen.findByLabelText("Access token");
  enter("s3cret");

  await waitFor(() => expect(queryClient.isFetching()).toBe(0));
  expect((screen.getByLabelText("Draft") as HTMLInputElement).value).toBe("unsaved");
});

test("sends a stored token and does not ask", async () => {
  localStorage.setItem(tokenKey, "s3cret");
  const headers = renderGuarded();

  expect(await screen.findByText("No Jobs yet")).toBeDefined();
  expect(screen.queryByLabelText("Access token")).toBeNull();
  expect(headers.every((header) => header === "Bearer s3cret")).toBe(true);
});
