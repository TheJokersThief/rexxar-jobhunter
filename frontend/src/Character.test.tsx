// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import type { ConnectRouter } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { type JobSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleKind, RuleSchema } from "./gen/rexxar/rules/v1/rules_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { lookedToday, recordLooked } from "./lookedAt";
import { strength } from "./ScoreMark";
import { renderRoute } from "./testApp";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const weight = (points: number) => create(RuleSchema, { kind: RuleKind.WEIGHT, weight: points });

test("rates a Score against what the weight Rules can give", () => {
  const rules = [weight(30), weight(10), weight(-50)];
  expect([0, -5, 10, 20, 30, 40].map((score) => strength(score, rules))).toEqual([
    0, 0, 1, 2, 3, 3,
  ]);
  expect(strength(10, [])).toBe(0);
});

test("counts each looked at Job once, for today only", () => {
  const monday = new Date(2026, 0, 5, 9);
  recordLooked([1n, 2n], monday);
  recordLooked([2n], monday);
  expect(lookedToday(monday)).toBe(2);
  expect(lookedToday(new Date(2026, 0, 6, 9))).toBe(0);
});

function jobs(...fields: MessageInitShape<typeof JobSchema>[]) {
  return ({ service }: ConnectRouter) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: () => ({
        jobs: fields.map((f, i) => ({
          id: BigInt(i + 1),
          title: "Engineer",
          companyName: "acme",
          ...f,
        })),
        totalCount: fields.length,
      }),
    });
  };
}

const salaryFlag = {
  id: "competitive-salary",
  severity: "warn",
  reason: "Calls the salary competitive but gives no range",
  evidence: "a competitive salary",
};

test("says that a salary is not listed instead of warning of it", async () => {
  renderRoute("/jobs", jobs({ redFlags: [salaryFlag] }));

  const card = await screen.findByRole("article");
  expect(card.textContent).toContain("Salary not listed");
  expect(within(card).queryByRole("list", { name: "Red Flags" })).toBeNull();
});

test("shows a Red Flag as severity and reason, without the quote", async () => {
  renderRoute(
    "/jobs",
    jobs({
      redFlags: [{ id: "long-hours", severity: "high", reason: "Long hours", evidence: "nights" }],
    }),
  );

  const card = await screen.findByRole("article");
  const flags = within(card).getByRole("list", { name: "Red Flags" });
  expect(flags.textContent).toBe("high: Long hours");
});

test("shows the Fit of an assessed Job and the initial of the Company", async () => {
  renderRoute("/jobs", jobs({ fit: "strong" }, {}));

  const [assessed, other] = await screen.findAllByRole("article");
  expect(assessed?.textContent).toContain("Strong fit");
  expect(other?.textContent).not.toContain("fit");
  expect(assessed?.querySelector(".initial")?.textContent).toBe("A");
});

test("says at the end of the Inbox how many Jobs the user looked at", async () => {
  let done = false;
  recordLooked([7n, 8n]);
  renderRoute("/", ({ service }) => {
    service(RuleSetService, {
      listRuleSets: () => ({
        ruleSets: [{ id: 4n, name: "mine", isDefault: true, ruleSet: {} }],
      }),
      markRuleSetSeen: () => {
        done = true;
        return {};
      },
    });
    service(JobService, {
      listJobs: (r) => ({
        jobs: done ? [] : [{ id: 1n }, { id: 2n }],
        // The count of all Jobs, which is not the count of the New ones.
        totalCount: done && r.pageSize !== 1 ? 0 : 2,
        ruleSetId: 4n,
      }),
      getJob: () => ({}),
    });
  });

  fireEvent.click(await screen.findByRole("button", { name: "I'm done for now" }));

  await waitFor(() => expect(screen.getByText("You looked at 2 Jobs today.")).toBeDefined());
});
