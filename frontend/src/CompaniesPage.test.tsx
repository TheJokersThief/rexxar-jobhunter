// @vitest-environment jsdom
import { timestampNow } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { AtsKind, CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { browser, renderRoute } from "./testApp";

afterEach(cleanup);

type Options = {
  failure?: ConnectError;
  previewFailure?: ConnectError;
  empty?: boolean;
  exists?: boolean;
  disabled?: boolean;
  queued?: number;
  gate?: Promise<void>;
};

function renderApp({
  failure,
  previewFailure,
  empty,
  exists,
  disabled,
  queued = 1,
  gate,
}: Options = {}) {
  const acme = {
    id: 3n,
    name: "Acme",
    atsKind: AtsKind.LEVER,
    slug: "acme",
    enabled: !disabled,
    maturity: "",
    pollStatus: {
      lastPollTime: timestampNow(),
      lastError: "<b>boom</b>",
      consecutiveFailures: 2,
    },
  };
  const companies: (Omit<typeof acme, "pollStatus"> & Partial<typeof acme>)[] = empty ? [] : [acme];
  const calls: unknown[] = [];
  const write = (request: object) => {
    calls.push(request);
    if (failure) throw failure;
  };
  renderRoute("/companies", ({ service }) => {
    service(CompanyService, {
      listCompanies: () => ({ companies }),
      previewCompany: (r) => {
        calls.push(r);
        if (previewFailure) throw previewFailure;
        return {
          atsKind: AtsKind.LEVER,
          slug: "globex",
          postingsFound: 12,
          titles: ["<b>Engineer</b>", "Designer"],
          alreadyExists: exists,
        };
      },
      addCompany: (r) => {
        write(r);
        const company = { ...acme, id: 4n, name: "Globex", pollStatus: undefined };
        companies.push(company);
        return { company, postingsFound: 12 };
      },
      setCompanyEnabled: (r) => {
        write(r);
        acme.enabled = r.enabled;
        return {};
      },
      pollCompany: async (r) => {
        write(r);
        await gate;
        return { queued };
      },
      pollAllCompanies: async (r) => {
        write(r);
        await gate;
        return { queued };
      },
      setCompanyMaturity: (r) => {
        write(r);
        acme.maturity = r.maturity;
        return {};
      },
    });
  });
  return calls;
}

// A server answer that waits until open is called.
function held() {
  let open = () => {};
  const gate = new Promise<void>((resolve) => {
    open = resolve;
  });
  return { gate, open };
}

const enabled = () => screen.getByLabelText<HTMLInputElement>("Enabled: Acme");
const maturity = () => screen.getByLabelText<HTMLSelectElement>("Maturity of Acme");
const url = () => screen.getByLabelText<HTMLInputElement>("Job board URL");

const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
const confirm = () => screen.findByRole("button", { name: "Confirm and add" });

function preview() {
  fireEvent.change(url(), { target: { value: "https://jobs.lever.co/globex" } });
  fireEvent.click(button("Preview"));
}

async function add() {
  preview();
  fireEvent.click(await confirm());
}

test("lists Companies with their Poll status as text", async () => {
  renderApp();

  const row = await screen.findByRole("row", { name: /^Acme/ });
  expect(row.textContent).toContain("Lever: acme");
  expect(row.textContent).toContain("Last success Never");
  expect(row.textContent).toContain("Failed 2 times: <b>boom</b>");
});

test("says when there are no Companies", async () => {
  renderApp({ empty: true });

  expect(await screen.findByText("No Companies yet")).toBeDefined();
});

test("previews a board, then adds it on confirm", async () => {
  const calls = renderApp();
  await screen.findByRole("row", { name: /^Acme/ });

  preview();

  expect(await screen.findByText("<b>Engineer</b>")).toBeDefined();
  expect(screen.getByRole("status").textContent).toContain("Lever: globex, 12 postings found");
  expect(screen.queryByRole("row", { name: /^Globex/ })).toBeNull();
  expect(calls).toHaveLength(1);
  fireEvent.click(button("Confirm and add"));

  expect(await screen.findByText("Added Globex: 12 postings found")).toBeDefined();
  expect(calls[1]).toMatchObject({ url: "https://jobs.lever.co/globex", name: "" });
  expect((await screen.findByRole("row", { name: /^Globex/ })).textContent).toContain(
    "Not polled yet",
  );
  expect(url().value).toBe("");
});

test("drops the preview when the input changes", async () => {
  renderApp();
  preview();
  await confirm();

  fireEvent.change(url(), { target: { value: "https://jobs.lever.co/other" } });

  expect(screen.queryByRole("button", { name: "Confirm and add" })).toBeNull();
});

test("does not add a board that was added before", async () => {
  renderApp({ exists: true });
  preview();

  expect(await screen.findByText("This job board was added before")).toBeDefined();
  expect(screen.queryByRole("button", { name: "Confirm and add" })).toBeNull();
});

test("takes the ATS and slug by hand", async () => {
  const calls = renderApp();
  fireEvent.click(screen.getByLabelText("Enter the ATS and slug by hand"));
  fireEvent.change(screen.getByLabelText("ATS"), { target: { value: String(AtsKind.ASHBY) } });
  fireEvent.change(screen.getByLabelText("Slug"), { target: { value: "globex" } });
  fireEvent.click(button("Preview"));
  fireEvent.click(await confirm());

  await screen.findByText("Added Globex: 12 postings found");
  const input = { atsKind: AtsKind.ASHBY, slug: "globex", url: "" };
  expect(calls).toMatchObject([input, input]);
});

test("says why a preview fails", async () => {
  renderApp({ previewFailure: new ConnectError("no job board exists", Code.NotFound) });

  preview();

  expect((await screen.findByRole("alert")).textContent).toContain("no job board exists");
});

test("disables a Company and sets its maturity", async () => {
  const calls = renderApp();
  await screen.findByRole("row", { name: /^Acme/ });

  fireEvent.click(enabled());
  await waitFor(() => expect(enabled().checked).toBe(false));
  fireEvent.change(maturity(), { target: { value: "scale-up" } });
  await waitFor(() => expect(maturity().value).toBe("scale-up"));

  expect(calls).toMatchObject([
    { id: 3n, enabled: false },
    { id: 3n, maturity: "scale-up" },
  ]);
});

test.each([
  ["add", add],
  ["disable", () => fireEvent.click(enabled())],
  ["poll one", () => fireEvent.click(button("Poll now: Acme"))],
  ["poll all", () => fireEvent.click(button("Poll all now"))],
  ["maturity", () => fireEvent.change(maturity(), { target: { value: "startup" } })],
])("says why %s fails", async (_, change) => {
  renderApp({ failure: new ConnectError("this job board was added before", Code.AlreadyExists) });
  await screen.findByRole("row", { name: /^Acme/ });

  change();

  expect((await screen.findByRole("alert")).textContent).toContain("added before");
});

test.each([
  [0, "Queued 0 Polls: all are already due or running"],
  [1, "Queued 1 Poll"],
  [12, "Queued 12 Polls"],
])("says that it queued %i Polls of all Companies", async (queued, text) => {
  const { gate, open } = held();
  const calls = renderApp({ queued, gate });
  await screen.findByRole("row", { name: /^Acme/ });

  fireEvent.click(button("Poll all now"));
  await waitFor(() => expect(button("Poll all now").disabled).toBe(true));
  fireEvent.click(button("Poll all now"));
  open();

  expect(await screen.findByText(text)).toBeDefined();
  expect(calls).toHaveLength(1);
});

test.each([
  [1, "Poll queued"],
  [0, "A Poll is already due or running"],
])("polls one Company once (%i queued)", async (queued, text) => {
  const { gate, open } = held();
  const calls = renderApp({ queued, gate });
  await screen.findByRole("row", { name: /^Acme/ });

  fireEvent.click(button("Poll now: Acme"));
  await waitFor(() => expect(button("Poll now: Acme").disabled).toBe(true));
  fireEvent.click(button("Poll now: Acme"));
  open();

  expect(await screen.findByText(text)).toBeDefined();
  expect(calls).toMatchObject([{ id: 3n }]);
});

test("does not offer to poll a disabled Company", async () => {
  renderApp({ disabled: true });
  await screen.findByRole("row", { name: /^Acme/ });

  expect(screen.queryByRole("button", { name: "Poll now: Acme" })).toBeNull();
});

test("shows why Companies do not load", async () => {
  renderRoute("/companies", ({ service }) => {
    service(CompanyService, {
      listCompanies: () => {
        throw new ConnectError("down", Code.Unavailable);
      },
    });
  });

  expect((await screen.findByRole("alert")).textContent).toContain("Cannot load Companies");
});

test("moves between the screens", async () => {
  renderApp();

  fireEvent.click(screen.getByRole("link", { name: "System" }));
  expect(browser.location).toBe("/pipeline");
  fireEvent.click(screen.getByRole("link", { name: "Companies" }));
  expect(browser.location).toBe("/companies");
  fireEvent.click(screen.getByRole("link", { name: "All Jobs" }));
  expect(browser.location).toBe("/jobs");
});
