// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { JobSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { renderRoute } from "./testApp";

afterEach(cleanup);

const job = (fields: MessageInitShape<typeof JobSchema> = {}) =>
  create(JobSchema, { id: 7n, title: "SRE", companyName: "Acme", ...fields });

// A backend that lists the given Job and records the changes.
function backend(listed: ReturnType<typeof job>) {
  const calls: string[] = [];
  const routes = ({ service }: Parameters<Parameters<typeof renderRoute>[1]>[0]) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: () => ({ jobs: [listed], totalCount: 1 }),
      getJob: () => ({ job: listed }),
      setJobApplied: (r) => {
        calls.push(`applied:${r.applied}`);
        return {};
      },
      setJobStarred: (r) => {
        calls.push(`starred:${r.starred}`);
        return {};
      },
    });
  };
  return { routes, calls };
}

test("a Job that is Applied shows a badge on its card", async () => {
  renderRoute("/jobs", backend(job({ applied: true })).routes);
  await screen.findByRole("link", { name: "SRE" });
  expect(screen.getAllByText("Applied").length).toBeGreaterThan(0);
  expect(screen.getByText("Applied", { selector: ".mantine-Badge-label" })).toBeTruthy();
});

test("the card has the button, and undo of an Applied mark restores the star", async () => {
  const { routes, calls } = backend(job({ starred: true }));
  renderRoute("/shortlist", routes);
  fireEvent.click(await screen.findByRole("button", { name: "Applied SRE" }));
  await screen.findByText('Marked "SRE" Applied.');
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(calls).toEqual(["applied:true", "applied:false", "starred:true"]));
});

test("unmarking Applied sends no Shortlist change, not even on Undo", async () => {
  const { routes, calls } = backend(job({ starred: true, applied: true }));
  renderRoute("/jobs", routes);
  fireEvent.click(await screen.findByRole("button", { name: "Applied SRE" }));
  await screen.findByText('Removed "SRE" from Applied.');
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(calls).toEqual(["applied:false", "applied:true"]));
});

test("the Job page has the button and the same Undo", async () => {
  const { routes, calls } = backend(job({ starred: true }));
  renderRoute("/jobs/7", routes);
  fireEvent.click(await screen.findByRole("button", { name: "Applied SRE" }));
  await screen.findByText('Marked "SRE" Applied.');
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(calls).toEqual(["applied:true", "applied:false", "starred:true"]));
});
