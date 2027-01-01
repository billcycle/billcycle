// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Import, ImportStatus } from "@/features/data/api";
import CsvView from "@/features/data/CsvView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { csvImport, csvReady, customerColumns, standing } from "./imports";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date", "setTimeout", "clearTimeout"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = {
  ...sam,
  permissions: [...sam.permissions, "settings.server"],
  recent_until: "2026-12-31T00:00:00Z",
};

const Blank = { template: "<p>page</p>" };
let router: Router;
async function open(answers: Answers, at = "/settings/data/csv", me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/settings": { health: {}, sections: [] }, ...answers });
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...["general", "branding", "invoicing", "taxes", "payments", "autopay", "late-fees", "custom-fields"]
        .concat(["portal", "templates", "mail", "signin", "team", "roles", "server"])
        .map((s) => ({ path: `/settings/${s}`, name: `admin-settings-${s}`, component: Blank })),
      { path: "/settings", name: "admin-settings", component: Blank },
      { path: "/settings/data", name: "admin-settings-data", component: Blank },
      { path: "/settings/data/csv", name: "admin-settings-data-csv", component: CsvView },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/invoices", name: "admin-invoices", component: Blank },
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/products", name: "admin-products", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount(CsvView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// following answers each read of import 7 with what now holds, as the server goes on with it.
let now: Import;
const following = (): Answers => ({ "GET /admin/imports/7": () => json(now) });
// Where CSV files stand, as the page asks for it.
const STANDING = "GET /admin/imports?source=csv";

// tick lets a second go by, and the page ask again.
async function tick(): Promise<void> {
  await vi.advanceTimersByTimeAsync(1000);
  await flushPromises();
}

const stage = (w: VueWrapper) => w.get("[data-test=csv-steps]").attributes("data-stage");
const steps = (w: VueWrapper) =>
  w.findAll(".bc-steps li").map((li) => (li.classes("done") ? "done" : li.classes("now") ? "now" : "to come"));
const foot = (w: VueWrapper) => w.findAll(".bc-set-pad.border-top").at(-1)!;
const buttons = (w: VueWrapper) =>
  foot(w)
    .findAll("button, a.btn")
    .map((b) => b.text());
const button = (w: VueWrapper, text: string) => w.findAll("button").find((b) => b.text() === text)!;
const said = (w: VueWrapper, selector: string) => w.get(selector).text().replace(/\s+/g, " ");
const kind = (w: VueWrapper) => (w.get("[data-test=csv-file] select").element as HTMLSelectElement).value;
const box = (w: VueWrapper) =>
  w.findAll("[data-test=csv-file] .border.rounded-3 :where(.fw-semibold, .small, button)").map((e) => e.text());
const toasts = () => useToastsStore().items.map((i) => i.message);
const posted = () =>
  fetchMock.mock.calls.filter(([input, init]) => init?.method === "POST" && String(input).endsWith("/admin/imports"));
const form = (n = -1) => posted().at(n)![1]!.body as FormData;

// choose picks a file with the box's button, as the browser's chooser does.
async function choose(w: VueWrapper, file: File): Promise<void> {
  const input = w.get('input[type="file"]');
  Object.defineProperty(input.element, "files", { value: [file], configurable: true });
  await input.trigger("change");
  await flushPromises();
}
const csv = (name = "customers.csv") => new File(["Company,Email\n"], name, { type: "text/csv" });

describe("a CSV file's steps", () => {
  // Each status of a CSV file under way, the step it opens at, and what the foot offers.
  const cases: { status: ImportStatus; more?: Partial<Import>; stage: string; steps: string[]; foot: string[] }[] = [
    {
      status: "counting",
      more: { columns: [] },
      stage: "reading",
      steps: ["done", "now", "to come", "to come"],
      foot: [],
    },
    {
      status: "problems",
      more: {
        columns: [],
        result: {
          ...csvReady,
          problems: [{ file: "customers.csv", line: 0, id: "", text: "the file is not UTF-8." }],
        },
      },
      stage: "readProblems",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Back"],
    },
    {
      status: "failed",
      more: { columns: [], problem: "Something went wrong on the server while it read the file." },
      stage: "readFailed",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Back"],
    },
    {
      status: "counted",
      stage: "counted",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Do a dry run", "Back"],
    },
    { status: "waiting", stage: "waitingDry", steps: ["done", "done", "now", "to come"], foot: [] },
    {
      status: "problems",
      more: {
        result: {
          ...csvReady,
          problems: [{ file: "customers.csv", line: 3, id: "", text: "its email is not an email address." }],
        },
      },
      stage: "problems",
      steps: ["done", "done", "now", "to come"],
      foot: ["Back"],
    },
    {
      status: "failed",
      more: { problem: "BillCycle stopped while it ran. Nothing was written." },
      stage: "failed",
      steps: ["done", "done", "now", "to come"],
      foot: ["Do a dry run again", "Back"],
    },
    {
      status: "importing",
      more: { dry_run_key: "k1" },
      stage: "importing",
      steps: ["done", "done", "done", "now"],
      foot: [],
    },
  ];
  for (const c of cases) {
    it(`opens at ${c.stage} for a CSV file ${c.status}`, async () => {
      const imp = csvImport({ status: c.status, ...c.more });
      const w = await open({ [STANDING]: standing({ current: imp }), "GET /admin/imports/7": imp });
      expect(stage(w)).toBe(c.stage);
      expect(steps(w)).toEqual(c.steps);
      expect(c.foot.length > 0 ? buttons(w) : w.find("[data-test=run-line]").exists()).toEqual(
        c.foot.length > 0 ? c.foot : true,
      );
    });
  }

  it("says what stopped a run, and lists the problems found", async () => {
    const problems = await open({
      [STANDING]: standing({
        current: csvImport({
          status: "problems",
          result: {
            ...csvReady,
            problems: [{ file: "customers.csv", line: 3, id: "", text: "its email is not an email address." }],
          },
        }),
      }),
    });
    expect(problems.get("[data-test=problems]").text()).toBe(
      "customers.csv, line 3: its email is not an email address.",
    );
    problems.unmount();
    wrapper = null;
    const failed = await open({
      [STANDING]: standing({
        current: csvImport({ status: "failed", problem: "BillCycle stopped while it ran. Nothing was written." }),
      }),
    });
    expect(said(failed, "[data-test=stopped]")).toBe(
      "The import stopped. BillCycle stopped while it ran. Nothing was written.",
    );
  });

  it("opens at the first step when no CSV file is under way, or the last was undone", async () => {
    const w = await open({ [STANDING]: standing({ last: csvImport({ status: "undone" }) }) });
    expect(stage(w)).toBe("upload");
    expect(steps(w)).toEqual(["now", "to come", "to come", "to come"]);
    expect(w.findAll(".bc-steps li").map((li) => li.text())).toEqual([
      "1Choose the file",
      "2Match the columns",
      "3Dry run",
      "4Done",
    ]);
    expect(w.get("label").text()).toBe("What the file holds");
    expect(
      w
        .get("[data-test=csv-file] select")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Customers", "Invoices", "Payments", "Products"]);
    expect(kind(w)).toBe("customers");
    expect(box(w)).toEqual([
      "No file chosen yet",
      "A CSV file saved as UTF-8, with a first row of column names.",
      "Choose a file",
    ]);
    expect(w.get('input[type="file"]').attributes("accept")).toBe(".csv,text/csv");
    expect(buttons(w)).toEqual(["Back"]);
    expect(foot(w).get("span").text()).toBe("Asks you to sign in again first.");
    expect(asked(fetchMock)).toContain(STANDING);

    await button(w, "Back").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("says why the page could not be read", async () => {
    const w = await open({ [STANDING]: () => json({ code: "internal", error: "The server failed." }, 500) });
    expect(w.get(".alert-danger").text()).toBe("The server failed.");
    expect(w.find("[data-test=csv-steps]").exists()).toBe(false);
  });
});

describe("importing a CSV file", () => {
  it("uploads the file as the kind chosen, and shows its columns matched, as drawn", async () => {
    now = csvImport({ status: "counting", columns: [], found: [] });
    const w = await open({ [STANDING]: standing(), "POST /admin/imports": () => json(now, 202), ...following() });
    await choose(w, csv());
    expect(form().get("source")).toBe("csv");
    expect(form().get("holds")).toBe("customers");
    expect((form().get("file") as File).name).toBe("customers.csv");
    expect(stage(w)).toBe("reading");
    expect(w.get("[data-test=run-line]").text()).toBe("Reading the file…");

    now = csvImport();
    await tick();
    expect(stage(w)).toBe("counted");
    expect(steps(w)).toEqual(["done", "now", "to come", "to come"]);
    expect(box(w)).toEqual(["customers.csv", "40 rows, under a row of column names", "Choose another"]);
    expect(said(w, "h3")).toBe("Match the columns");
    expect(said(w, "[data-test=matched]")).toBe(
      "10 of 11 columns matched BillCycle's by their names. Check each one. A column set to Don't bring is left out.",
    );
    expect(w.findAll("[data-test=csv-columns] tbody tr")).toHaveLength(11);
    const selects = w.findAll<HTMLSelectElement>("[data-test=csv-columns] select");
    expect(selects.map((s) => s.element.value)).toEqual(customerColumns.map((c) => c.to));
    expect(said(w, "[data-test=existing] .fw-semibold")).toBe("When a row's email is already a customer's");
    expect(w.findAll("[data-test=existing] label").map((l) => l.text())).toEqual([
      "Leave that customer as it is, and skip the row",
      "Update that customer from the row",
    ]);
    expect(w.findAll<HTMLInputElement>("[data-test=existing] input").map((i) => i.element.checked)).toEqual([
      true,
      false,
    ]);
    expect(said(w, "[data-test=existing] .form-text")).toBe("Empty cells change nothing.");
    expect(buttons(w)).toEqual(["Do a dry run", "Back"]);
    expect(foot(w).get("span").text()).toBe("Works the whole file out, and writes nothing.");

    // Back from the matching goes to the overview, as drawn.
    await button(w, "Back").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("asks for the password before uploading, when it was not typed lately, and says why a file was refused", async () => {
    const w = await open(
      {
        [STANDING]: standing(),
        "POST /admin/imports": () => json({ code: "invalid", error: "That is not a CSV file." }, 400),
      },
      "/settings/data/csv",
      { ...admin, recent_until: "2026-12-09T11:00:00Z" },
    );
    const session = useAdminSessionStore();
    await choose(w, csv());
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await flushPromises();
    expect(posted()).toHaveLength(0);

    await choose(w, csv("notes.csv"));
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    expect(posted()).toHaveLength(1);
    expect(stage(w)).toBe("upload");
    expect(w.get(".alert-danger").text()).toBe("That is not a CSV file.");
    expect(w.get('input[type="file"]').attributes("aria-describedby")).toBe(w.get(".alert-danger").attributes("id"));
    expect(box(w)[0]).toBe("No file chosen yet");
  });

  it("does the dry run of the columns as matched, then the import, and says what it added and changed", async () => {
    now = csvImport();
    const w = await open({
      [STANDING]: standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => {
        now = csvImport({ status: "waiting", existing: "update" });
        return json(now, 202);
      },
      "POST /admin/imports/7/runs": () => {
        now = csvImport({ status: "waiting", existing: "update", result: csvReady, dry_run_key: "k1" });
        return json(now, 202);
      },
      ...following(),
    });
    // Fax goes to Phone, and a row whose customer BillCycle holds updates it.
    await w.findAll("[data-test=csv-columns] select")[10]!.setValue("phone");
    await w.findAll("[data-test=existing] input")[1]!.setValue(true);
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    const columns = [...customerColumns.slice(0, 10).map((c) => c.to), "phone"];
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({ columns, existing: "update" });
    expect(stage(w)).toBe("waitingDry");

    now = csvImport({
      status: "dry_running",
      existing: "update",
      progress: { phase: "writing", done: 40, total: 100 },
    });
    await tick();
    expect(w.get("[data-test=run-line]").text()).toBe("Doing the dry run: 40%.");
    now = csvImport({
      status: "ready",
      existing: "update",
      matched: columns,
      result: csvReady,
      dry_run_key: "k1",
      dry_run_at: "2026-12-08T14:05:00Z",
      dry_run_by: "Sam Ortiz",
      dry_run_ms: 3200,
    });
    await tick();
    expect(stage(w)).toBe("ready");
    expect(steps(w)).toEqual(["done", "done", "now", "to come"]);
    expect(w.get(".alert-success").text()).toBe("Ready, and nothing written yet.");
    expect(w.findAll(".row .border").map((c) => c.text())).toEqual(["New customers32", "Updated8"]);
    expect(buttons(w)).toEqual(["Import now", "Back"]);
    expect(foot(w).get("span").text()).toBe(
      "Takes about 4 seconds. Undo stays possible until what it writes changes, or something new is added to it.",
    );

    // Back: the table as the dry run left it, and on to it again.
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("counted");
    expect(w.findAll<HTMLSelectElement>("[data-test=csv-columns] select").map((s) => s.element.value)).toEqual(columns);
    expect(w.findAll<HTMLInputElement>("[data-test=existing] input").map((i) => i.element.checked)).toEqual([
      false,
      true,
    ]);

    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    now = csvImport({ status: "ready", existing: "update", matched: columns, result: csvReady, dry_run_key: "k1" });
    await tick();
    await button(w, "Import now").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/runs")).toEqual({ key: "k1" });
    expect(stage(w)).toBe("waitingImport");
    now = csvImport({
      status: "imported",
      existing: "update",
      matched: columns,
      result: csvReady,
      dry_run_key: "k1",
      imported_at: "2026-12-08T14:10:00Z",
      imported_by: "Sam Ortiz",
      took_ms: 2_000,
    });
    await tick();
    expect(stage(w)).toBe("imported");
    expect(steps(w)).toEqual(["done", "done", "done", "done"]);
    expect(said(w, "[data-test=imported]")).toBe("Imported in 2 seconds. 32 customers added and 8 updated.");
    expect(
      w
        .findAll(".list-group-item")
        .map((li) => [li.get(".fw-semibold").text(), li.get(".small").text(), li.get("a.btn").attributes("href")]),
    ).toEqual([
      ["Check the customers", "Those added, and those updated, are on Customers.", "/customers"],
      [
        "Import their invoices",
        "From a CSV file of invoices, each naming its customer by email or by name.",
        "/settings/data/csv?holds=invoices",
      ],
      [
        "Import another CSV file",
        "Customers, invoices, payments or products, one kind to a file.",
        "/settings/data/csv?holds=customers",
      ],
    ]);
    expect(buttons(w)).toEqual(["Undo the import"]);
    expect(foot(w).get("span").text()).toBe(
      "Removes what it added, and puts back what it changed, while none of it has changed since. Asks you to sign in again.",
    );
  });

  // Done names the list each kind's records are on, and the kind that comes after it.
  const nexts: { holds: string; result: Partial<typeof csvReady>; counts: string; next: [string, string][] }[] = [
    {
      holds: "invoices",
      result: { brought: [{ kind: "invoices", count: 1 }], updated: 0 },
      counts: "1 invoice added.",
      next: [
        ["Check the invoices", "/invoices"],
        ["Import their payments", "/settings/data/csv?holds=payments"],
        ["Import another CSV file", "/settings/data/csv?holds=invoices"],
      ],
    },
    {
      holds: "payments",
      result: { brought: [{ kind: "payments", count: 4 }], updated: 0 },
      counts: "4 payments added.",
      next: [
        ["Check the payments", "/payments"],
        ["Import another CSV file", "/settings/data/csv?holds=payments"],
      ],
    },
    {
      holds: "products",
      result: { brought: [], updated: 0, unchanged: 2, skipped: 1_200 },
      counts: "0 products added, 2 unchanged, and 1,200 skipped.",
      next: [
        ["Check the products", "/products"],
        ["Import another CSV file", "/settings/data/csv?holds=products"],
      ],
    },
  ];
  for (const n of nexts) {
    it(`says what a file of ${n.holds} did, and what comes next`, async () => {
      const w = await open({
        [STANDING]: standing({
          last: csvImport({
            holds: n.holds,
            status: "imported",
            result: { ...csvReady, ...n.result },
            took_ms: 0,
          }),
        }),
      });
      expect(said(w, "[data-test=imported]")).toBe(`Imported in less than a second. ${n.counts}`);
      expect(
        w.findAll(".list-group-item").map((li) => [li.get(".fw-semibold").text(), li.get("a.btn").attributes("href")]),
      ).toEqual(n.next);
    });
  }

  it("undoes the import, and begins again", async () => {
    now = csvImport({ status: "imported", result: csvReady, took_ms: 72_000 });
    const w = await open({
      [STANDING]: standing({ last: now }),
      "POST /admin/imports/7/reversals": () => {
        now = csvImport({ status: "undoing", result: csvReady });
        return json(now, 202);
      },
      ...following(),
    });
    expect(said(w, "[data-test=imported]")).toBe("Imported in 1 minute 12 seconds. 32 customers added and 8 updated.");
    await button(w, "Undo the import").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/imports/7/reversals");
    expect(stage(w)).toBe("undoing");
    now = csvImport({ status: "undone", result: csvReady });
    await tick();
    expect(stage(w)).toBe("upload");
    expect(toasts()).toEqual(["The import was undone."]);
    expect(box(w)[0]).toBe("No file chosen yet");
  });

  it("says that an import was undone when that was over before the answer came", async () => {
    const w = await open({
      [STANDING]: standing({ last: csvImport({ status: "imported", result: csvReady, took_ms: 900 }) }),
      "POST /admin/imports/7/reversals": () => json(csvImport({ status: "undone", result: csvReady }), 202),
    });
    await button(w, "Undo the import").trigger("click");
    await flushPromises();
    expect(stage(w)).toBe("upload");
    expect(toasts()).toEqual(["The import was undone."]);
  });

  it("says why an import cannot be undone", async () => {
    const w = await open({
      [STANDING]: standing({
        last: csvImport({
          status: "imported",
          result: csvReady,
          refusal: "a customer has changed since",
        }),
      }),
    });
    expect(w.find("[data-test=no-undo]").text()).toBe("Undo is no longer possible: a customer has changed since.");
    expect(buttons(w)).toEqual([]);
  });

  it("begins again at the first step with the kind the address asks for, and forgets it once the file is taken", async () => {
    now = csvImport({ holds: "products", status: "counting", columns: [], found: [] });
    const w = await open(
      {
        [STANDING]: standing({ last: csvImport({ status: "imported", result: csvReady }) }),
        "POST /admin/imports": () => json(now, 202),
        ...following(),
      },
      "/settings/data/csv?holds=products",
    );
    expect(stage(w)).toBe("upload");
    expect(kind(w)).toBe("products");
    await choose(w, csv("products.csv"));
    expect(form().get("holds")).toBe("products");
    expect(router.currentRoute.value.fullPath).toBe("/settings/data/csv");

    // Done's next step asks for a kind again, and the page begins again with it.
    now = csvImport({ status: "imported", result: csvReady });
    await tick();
    await router.push("/settings/data/csv?holds=invoices");
    await flushPromises();
    expect(stage(w)).toBe("upload");
    expect(kind(w)).toBe("invoices");
    // A kind the page does not know is not followed.
    await router.push("/settings/data/csv?holds=quotes");
    await flushPromises();
    expect(kind(w)).toBe("invoices");
  });

  it("reads the file again as another kind, or asks for it again once the page has forgotten it", async () => {
    now = csvImport({ status: "counting", columns: [], found: [] });
    const w = await open({
      [STANDING]: standing(),
      "POST /admin/imports": () => json(now, 202),
      ...following(),
    });
    // At the first step, the kind is only chosen.
    await w.get("[data-test=csv-file] select").setValue("invoices");
    expect(posted()).toHaveLength(0);
    await w.get("[data-test=csv-file] select").setValue("customers");
    await choose(w, csv());
    now = csvImport();
    await tick();
    expect(stage(w)).toBe("counted");

    now = csvImport({ holds: "products", status: "counting", columns: [], found: [] });
    await w.get("[data-test=csv-file] select").setValue("products");
    await flushPromises();
    expect(posted()).toHaveLength(2);
    expect(form().get("holds")).toBe("products");
    expect((form().get("file") as File).name).toBe("customers.csv");
    now = csvImport({
      holds: "products",
      columns: [
        { name: "SKU", first: "MIT-SEAT", to: "sku" },
        { name: "Product", first: "Managed IT, per seat", to: "name" },
      ],
      targets: ["name", "sku", "kind", "description", "unit", "price", "currency", "taxable"],
      fields: [],
    });
    await tick();
    expect(said(w, "[data-test=existing] .fw-semibold")).toBe("When a row's SKU or name is already a product's");
    expect(w.findAll("[data-test=existing] label").map((l) => l.text())).toEqual([
      "Leave that product as it is, and skip the row",
      "Update that product from the row",
    ]);
    expect(said(w, "[data-test=matched]")).toBe(
      "2 of 2 columns matched BillCycle's by their names. Check each one. A column set to Don't bring is left out.",
    );

    // Opened again, the page has not got the file, and asks for it as the kind chosen.
    w.unmount();
    wrapper = null;
    const again = await open({ [STANDING]: standing({ current: csvImport() }) });
    await again.get("[data-test=csv-file] select").setValue("invoices");
    await flushPromises();
    expect(stage(again)).toBe("upload");
    expect(kind(again)).toBe("invoices");
    expect(posted()).toHaveLength(2);
  });

  it("does the dry run of invoices and payments without a choice for records BillCycle holds", async () => {
    now = csvImport({
      holds: "invoices",
      columns: [{ name: "Invoice number", first: "INV-2026-0018", to: "number" }],
      targets: ["number"],
      fields: [],
      existing: "update",
    });
    const w = await open({
      [STANDING]: standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => json(csvImport({ holds: "invoices", status: "waiting" }), 202),
    });
    expect(w.find("[data-test=existing]").exists()).toBe(false);
    expect(said(w, "[data-test=matched]")).toBe(
      "1 of 1 column matched BillCycle's by its name. Check it. A column set to Don't bring is left out.",
    );
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({ columns: ["number"], existing: "" });
  });

  it("says why a step was refused, where it was asked for", async () => {
    const w = await open({
      [STANDING]: standing({ current: csvImport() }),
      "POST /admin/imports/7/dry-runs": () =>
        json({ code: "invalid", error: "Two columns go to Email: Email and Contact." }, 400),
    });
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(stage(w)).toBe("counted");
    expect(w.get(".alert-danger").text()).toBe("Two columns go to Email: Email and Contact.");
    expect(button(w, "Do a dry run").attributes("disabled")).toBeUndefined();
  });

  it("says why a file that takes too long to write cannot be imported from the page", async () => {
    const bound =
      "This file takes 25 seconds to write, and BillCycle on SQLite holds every other change meanwhile. Split it into smaller files, each with the row of column names first, and import them one after another, or move to PostgreSQL first.";
    const w = await open({
      [STANDING]: standing({ current: csvImport({ status: "ready", result: csvReady, dry_run_key: "k1", bound }) }),
    });
    expect(said(w, "[data-test=bound]")).toBe(bound);
    expect(button(w, "Import now").attributes("disabled")).toBeDefined();
  });

  it("says when a run cannot be read, until it can", async () => {
    now = csvImport({ status: "dry_running", progress: { phase: "writing", done: 1, total: 2 } });
    let down = true;
    const w = await open({
      [STANDING]: standing({ current: now }),
      "GET /admin/imports/7": () => (down ? json({ code: "internal", error: "Gone away." }, 500) : json(now)),
    });
    await tick();
    expect(said(w, ".alert-danger")).toBe("Gone away.");
    down = false;
    await tick();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.get("[data-test=run-line]").text()).toBe("Doing the dry run: 50%.");
  });
});
