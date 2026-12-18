// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { GetJobResponseSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { renderRoute } from "./testApp";

afterEach(cleanup);

// A backend with one Job and one saved Rule Set. calls names the calls that
// only embeddings allow.
function renderApp(path: string, embeddingsEnabled: boolean, saved = false) {
  const calls: string[] = [];
  const state = { starred: false };
  const job = () => ({ id: 7n, title: "Engineer", starred: state.starred });
  const rule = {
    kind: 3,
    weight: 5,
    criterion: { case: "similarToStarred" as const, value: { minSimilarity: 0.9 } },
  };
  renderRoute(path, ({ service }) => {
    // This replaces the status of renderRoute.
    service(SystemService, { getStatus: () => ({ embeddingsEnabled }) });
    service(RuleSetService, {
      listRuleSets: () => ({
        ruleSets: saved
          ? [{ id: 1n, name: "mine", isDefault: true, ruleSet: { rules: [rule] } }]
          : [],
      }),
    });
    service(JobService, {
      listJobs: () => ({ jobs: [job()] }),
      getJob: () => create(GetJobResponseSchema, { job: job() }),
      setJobStarred: (r) => {
        calls.push(`star ${r.starred}`);
        state.starred = r.starred;
        return {};
      },
      listSimilarJobs: () => {
        calls.push("similar");
        return {
          jobs: [
            {
              job: {
                id: 8n,
                title: "Developer",
                department: "Engineering",
                locations: ["Ireland"],
              },
              similarity: 0.912,
            },
          ],
        };
      },
    });
  });
  return calls;
}

const types = () =>
  [...screen.getByLabelText<HTMLSelectElement>("Type").options].map((o) => o.textContent);

// The status arrives after the first paint, so the checks for absence wait for
// the footer, which shows it.
const loaded = () => screen.findByText(/database is unreachable/);

test("without embeddings, a Job can be shortlisted but has no similar Jobs", async () => {
  const calls = renderApp("/jobs/7", false);

  await screen.findByRole("heading", { name: "Engineer" });
  await loaded();

  fireEvent.click(screen.getByRole("button", { name: "Shortlist Engineer" }));
  await waitFor(() => expect(calls).toEqual(["star true"]));
  expect(screen.queryByText("Similar Jobs")).toBeNull();
});

test("without embeddings, the list has the Shortlist button and the editor no similarity", async () => {
  renderApp("/jobs?rules=new", false);

  await screen.findByRole("link", { name: "Engineer" });
  await loaded();
  fireEvent.click(screen.getByRole("button", { name: "Edit rules" }));
  fireEvent.click(await screen.findByRole("button", { name: "Add Rule" }));

  expect(screen.getByRole("button", { name: "Shortlist Engineer" })).toBeDefined();
  expect(types()).not.toContain("similar to shortlisted");
});

test("without embeddings, a saved similarity Rule stays and says why it is idle", async () => {
  renderApp("/jobs", false, true);

  await screen.findByRole("link", { name: "Engineer" });
  await loaded();
  fireEvent.click(screen.getByRole("button", { name: "Edit rules" }));
  fireEvent.click(screen.getByRole("button", { name: /similar to shortlisted/ }));

  expect(await screen.findByText(/Embeddings are off/)).toBeDefined();
  expect(screen.getByLabelText<HTMLSelectElement>("Type").value).toBe("similarToStarred");
  expect(screen.getByLabelText<HTMLInputElement>("Minimum similarity, up to 1").value).toBe("0.9");
});

test("with embeddings, a Job can be shortlisted and shows similar Jobs", async () => {
  const calls = renderApp("/jobs/7", true);

  const button = await screen.findByRole("button", { name: "Shortlist Engineer" });
  fireEvent.click(button);
  await waitFor(() => expect(button.getAttribute("aria-pressed")).toBe("true"));
  expect(calls).toContain("star true");
  expect(calls).not.toContain("similar");
  fireEvent.click(screen.getByText("Similar Jobs"));
  await screen.findByRole("link", { name: "Developer" });
  expect(screen.getByRole("link", { name: "Developer" }).getAttribute("href")).toBe("/jobs/8");
  expect(document.body.textContent).toContain("Engineering · Ireland");
});

test("with embeddings, the editor offers the similarity Rule", async () => {
  renderApp("/jobs?rules=new", true);

  await screen.findByRole("button", { name: "Shortlist Engineer" });
  fireEvent.click(screen.getByRole("button", { name: "Edit rules" }));
  fireEvent.click(await screen.findByRole("button", { name: "Add Rule" }));

  expect(types()).toContain("similar to shortlisted");
});
