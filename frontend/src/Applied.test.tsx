// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test } from "vitest";
import { AppliedButton } from "./AppliedButton";
import {
  JobSchema,
  JobService,
  JobSort,
  type ListJobsRequest,
  type SetJobAppliedRequest,
} from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { renderRoute, Theme } from "./testApp";

afterEach(cleanup);

test("the main navigation lists Applied after Shortlist", async () => {
  renderRoute("/applied", ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, { listJobs: () => ({}) });
  });
  const nav = await screen.findByRole("navigation", { name: "Main" });
  const links = Array.from(nav.querySelectorAll("a"));
  const names = links.map((a) => a.textContent);
  const shortlist = names.indexOf("Shortlist");
  expect(names[shortlist + 1]).toBe("Applied");
  expect(links[shortlist + 1].getAttribute("href")).toBe("/applied");
});

test("the Applied page lists the Applied Jobs, newest first", async () => {
  const requests: ListJobsRequest[] = [];
  renderRoute("/applied", ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: (r) => {
        requests.push(r);
        return {};
      },
    });
  });
  await screen.findByText("No Applied Jobs yet.");
  expect(requests.find((r) => r.appliedOnly)).toMatchObject({
    appliedOnly: true,
    sort: JobSort.APPLIED,
  });
  expect(document.title).toBe("Applied · Rexxar Jobhunter");
});

test("the button sends the change", async () => {
  const sent: SetJobAppliedRequest[] = [];
  const transport = createRouterTransport(({ service }) => {
    service(JobService, {
      setJobApplied: (r) => {
        sent.push(r);
        return {};
      },
    });
  });
  const job = create(JobSchema, { id: 7n, title: "SRE", applied: false });
  render(
    <TransportProvider transport={transport}>
      <QueryClientProvider client={new QueryClient()}>
        <Theme>
          <MemoryRouter>
            <AppliedButton job={job} />
          </MemoryRouter>
        </Theme>
      </QueryClientProvider>
    </TransportProvider>,
  );
  const button = screen.getByRole("button", { name: "Applied SRE" });
  expect(button.textContent).toBe("Mark applied");
  expect(button.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(button);
  await waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toMatchObject({ id: 7n, applied: true });
});
