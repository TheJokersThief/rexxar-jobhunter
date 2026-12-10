// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { AssessService } from "./gen/rexxar/assess/v1/assess_pb";
import { GetJobResponseSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { browser, renderRoute, wideScreen } from "./testApp";

afterEach(cleanup);

const failed = [{ jobId: 7n, title: "Engineer", companyName: "Acme", error: "it was cut off" }];

// A backend with one Job. calls names the calls to AssessService.
function renderApp(path: string, assessmentEnabled: boolean, assessment?: object) {
  const calls: string[] = [];
  const job = { id: 7n, title: "Engineer" };
  renderRoute(path, ({ service }) => {
    // This replaces the status of renderRoute.
    service(SystemService, { getStatus: () => ({ assessmentEnabled }) });
    service(RuleSetService, {
      listRuleSets: () => ({ ruleSets: [{ id: 3n, name: "mine", isDefault: true }] }),
    });
    service(JobService, {
      listJobs: () => ({ jobs: [job] }),
      getJob: () => create(GetJobResponseSchema, { job }),
    });
    service(AssessService, {
      getOverview: () => {
        calls.push("overview");
        return { goals: "remote", runCap: 20, inputTokens: 1200n, outputTokens: 80n, failed };
      },
      setGoals: (r) => {
        calls.push(`goals ${r.goals}`);
        return {};
      },
      getAssessment: () => {
        calls.push("get");
        return { assessment };
      },
      assessJob: (r) => {
        calls.push(`assess ${r.jobId}`);
        return {};
      },
      assessRuleSet: (r) => {
        calls.push(`bulk ${r.ruleSetId}`);
        return { queued: 4 };
      },
    });
  });
  return calls;
}

// The status arrives after the first paint, so the checks for absence wait for
// the footer, which shows it.
const loaded = () => screen.findByText(/database is unreachable/);

test("the row shows the Fit when a run ends", async () => {
  const restore = wideScreen();
  let waiting = true;
  let fit = "";
  const job = { id: 7n, title: "Engineer" };
  renderRoute("/jobs", ({ service }) => {
    service(SystemService, { getStatus: () => ({ assessmentEnabled: true }) });
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: () => ({ jobs: [{ ...job, fit }] }),
      getJob: () => create(GetJobResponseSchema, { job }),
    });
    service(AssessService, {
      getAssessment: () => {
        const queued = waiting;
        // The run ends before the next time that the page asks.
        waiting = false;
        if (!queued) fit = "strong";
        return { queued };
      },
    });
  });

  expect(await screen.findByText(/Strong fit/, {}, { timeout: 4000 })).toBeDefined();
  restore();
}, 10_000);

test("without an LLM there is no screen, link, button or call", async () => {
  const calls = renderApp("/jobs/7", false);

  await screen.findByRole("heading", { name: "Engineer" });
  await loaded();

  expect(screen.queryByRole("link", { name: "Assess" })).toBeNull();
  expect(screen.queryByRole("button", { name: /Assess|Retry/ })).toBeNull();
  expect(screen.queryByText("Assessment")).toBeNull();
  expect(calls).toEqual([]);
});

test("without an LLM the Assess route leads to the Jobs", async () => {
  const calls = renderApp("/assess", false);

  await screen.findByRole("link", { name: "Engineer" });

  expect(browser.location).toBe("/");
  expect(calls).toEqual([]);
});

test("a Job without an Assessment can be assessed", async () => {
  const calls = renderApp("/jobs/7", true);

  fireEvent.click(await screen.findByRole("button", { name: "Assess" }));

  await waitFor(() => expect(calls).toContain("assess 7"));
});

test("a stale Assessment stays visible and says so", async () => {
  renderApp("/jobs/7", true, {
    fit: "weak",
    fitRationale: "Too much on-call.",
    workMode: "remote",
    workModeConfidence: 0.8,
    model: "some-model",
    stale: true,
  });

  expect(await screen.findByText(/Too much on-call\./)).toBeDefined();
  expect(screen.getByText(/Out of date/)).toBeDefined();
  expect(screen.getByText(/Remote \(confidence 80%\)/)).toBeDefined();
  expect(screen.getByRole("button", { name: "Assess again" })).toBeDefined();
});

test("a failed Assessment shows the reason and a retry", async () => {
  const calls = renderApp("/jobs/7", true, { failed: true, error: "it was cut off" });

  expect(await screen.findByText(/it was cut off/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));

  await waitFor(() => expect(calls).toContain("assess 7"));
});

test("the Assess screen edits the Goals, starts a run and retries a failure", async () => {
  const calls = renderApp("/assess", true);

  const goals = await screen.findByLabelText<HTMLTextAreaElement>("Goals");
  expect(goals.value).toBe("remote");
  fireEvent.change(goals, { target: { value: "small team" } });
  fireEvent.click(screen.getByRole("button", { name: "Save Goals" }));
  await waitFor(() => expect(calls).toContain("goals small team"));

  expect(document.body.textContent).toContain("1,200 input and 80 output tokens");
  expect(document.body.textContent).toContain("at most 20");
  fireEvent.change(screen.getByLabelText("Rule Set"), { target: { value: "3" } });
  fireEvent.click(screen.getByRole("button", { name: "Assess Jobs" }));
  expect(await screen.findByText("4 Jobs were queued.")).toBeDefined();
  expect(calls).toContain("bulk 3");

  fireEvent.click(screen.getByRole("button", { name: "Retry Engineer" }));
  await waitFor(() => expect(calls).toContain("assess 7"));
});

test("a refused run shows the reason without its code", async () => {
  renderRoute("/jobs/7", ({ service }) => {
    service(SystemService, { getStatus: () => ({ assessmentEnabled: true }) });
    service(JobService, {
      getJob: () => create(GetJobResponseSchema, { job: { id: 7n, title: "Engineer" } }),
    });
    service(AssessService, {
      getAssessment: () => ({}),
      assessJob: () => {
        throw new ConnectError("write your Goals first", Code.FailedPrecondition);
      },
    });
  });

  fireEvent.click(await screen.findByRole("button", { name: "Assess" }));

  expect((await screen.findByRole("alert")).textContent).toBe("write your Goals first");
});
