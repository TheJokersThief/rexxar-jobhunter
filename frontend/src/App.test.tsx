// @vitest-environment jsdom
import { Code, ConnectError, createClient, createRouterTransport } from "@connectrpc/connect";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

afterEach(cleanup);

function renderWith(getStatus: () => { version: string; databaseReachable: boolean }) {
  const transport = createRouterTransport(({ service }) => {
    service(SystemService, { getStatus });
  });
  render(<App client={createClient(SystemService, transport)} />);
}

test("shows the backend status", async () => {
  renderWith(() => ({ version: "v-test", databaseReachable: true }));

  expect(await screen.findByText("v-test")).toBeDefined();
  expect(screen.getByText("reachable, schema 0")).toBeDefined();
});

test("shows an unreachable database", async () => {
  renderWith(() => ({ version: "v-test", databaseReachable: false }));

  expect(await screen.findByText("unreachable")).toBeDefined();
});

test("shows why the backend call failed", async () => {
  renderWith(() => {
    throw new ConnectError("down for maintenance", Code.Unavailable);
  });

  expect((await screen.findByRole("alert")).textContent).toContain("down for maintenance");
});
