// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Standing } from "@/features/data/api";
import DataView from "@/features/data/DataView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { dryRun, imported, ready, standing } from "./imports";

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

// admin may change the server's settings, which Import & export needs; billing may only read the settings.
const admin: Staff = {
  ...sam,
  permissions: [...sam.permissions, "settings.server"],
  recent_until: "2026-12-31T00:00:00Z",
};
const billing: Staff = { ...sam, name: "Lee Chen", role: "billing", permissions: ["settings.read"] };

const Blank = { template: "<p>page</p>" };
let router: Router;
async function open(answers: Answers, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/settings": { health: {} },
    "GET /admin/exports": { items: [], today: "2026-12-09" },
    ...answers,
  });
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...[
        "general",
        "branding",
        "invoicing",
        "taxes",
        "payments",
        "autopay",
        "late-fees",
        "custom-fields",
        "portal",
        "templates",
        "mail",
        "signin",
        "team",
        "roles",
        "server",
      ].map((s) => ({ path: `/settings/${s}`, name: `admin-settings-${s}`, component: Blank })),
      { path: "/settings", name: "admin-settings", component: Blank },
      { path: "/settings/data", name: "admin-settings-data", component: DataView },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
      { path: "/settings/data/csv", name: "admin-settings-data-csv", component: Blank },
    ],
  });
  await router.push("/settings/data");
  wrapper = mount(DataView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

const row = (w: VueWrapper, title: string) => w.findAll(".bc-set").find((r) => r.get("h3 span").text() === title)!;
// The titles of the rows of the first section, the import file's.
const titles = (w: VueWrapper) =>
  w
    .findAll("section")[0]!
    .findAll(".bc-set h3 > span:first-child")
    .map((h) => h.text());
const chipped = (w: VueWrapper, title: string) => row(w, title).find("h3 .bc-recent").exists();
const control = (w: VueWrapper, title: string) =>
  row(w, title)
    .findAll(":scope > .min-w-0:last-child > fieldset > *")
    .map((e) => e.text().replace(/\s+/g, " "));
const source = (w: VueWrapper, title: string) => row(w, title).get(".src").text();
const tryRow = (w: VueWrapper) => w.get(".bc-set-pad.border-top");
const toasts = () => useToastsStore().items.map((i) => i.message);

describe("Settings › Import & export", () => {
  it("offers a CSV file of one kind of record, with a sample of each kind, beside what BillCycle holds", async () => {
    for (const st of [standing(), standing({ last: imported() })]) {
      const w = await open({ "GET /admin/imports": st });
      const csv = w.findAll("section")[1]!;
      expect(csv.get("h2").text()).toBe("Import from another system");
      expect(csv.get(".bc-sec-head p").text()).toBe("From a spreadsheet, or any system that saves CSV files.");
      expect(csv.findAll(".bc-set h3 > span:first-child").map((h) => h.text())).toEqual(["From a CSV file"]);
      expect(csv.get(".bc-set p").text()).toBe(
        "Customers, invoices, payments or products, one kind to a file. You match the file's columns to BillCycle's. " +
          "Bring customers first: invoices name a customer, and payments name an invoice.",
      );
      const start = csv.get("a.btn-outline-secondary");
      expect(start.text()).toBe("Import a CSV file");
      expect(start.find(".bi-filetype-csv").exists()).toBe(true);
      expect(start.attributes("href")).toBe("/settings/data/csv");
      expect(csv.get(".text-body-secondary .bi-download").element.parentElement!.textContent!.trim()).toBe(
        "Sample files:",
      );
      expect(csv.findAll("a[download]").map((a) => [a.text(), a.attributes("href")])).toEqual([
        ["customers", "/api/v1/admin/import-samples/customers.csv"],
        ["invoices", "/api/v1/admin/import-samples/invoices.csv"],
        ["payments", "/api/v1/admin/import-samples/payments.csv"],
        ["products", "/api/v1/admin/import-samples/products.csv"],
      ]);
      expect(csv.get(".src").text()).toBe("A dry run first, as for an import file");
      wrapper?.unmount();
      wrapper = null;
    }
  });

  it("ends with the section for taking everything back out", async () => {
    const w = await open({ "GET /admin/imports": standing() });
    expect(w.findAll("section h2").map((h) => h.text())).toEqual([
      "Import everything",
      "Import from another system",
      "Export",
    ]);
    expect(w.get("section:last-child [data-test=export-everything] button").text()).toBe("Export everything");
  });

  it("says nothing was read yet before any dry run, and leads to the import", async () => {
    const w = await open({ "GET /admin/imports": standing() });
    expect(w.get("h1").text()).toBe("Settings");
    expect(w.get(".bc-head h2").text()).toBe("Import & export");
    expect(w.get(".bc-sub").text()).toBe("Bring everything across from another system, and take everything out.");
    expect(w.get("section h2").text()).toBe("Import everything");
    expect(w.get("section .bc-sec-head p").text()).toBe(
      "Brings everything across from a BillCycle import file, after a dry run that writes nothing.",
    );
    expect(titles(w)).toEqual(["What comes across", "Last dry run"]);
    expect(control(w, "What comes across")).toEqual(["Nothing read yet"]);
    expect(source(w, "What comes across")).toBe("Counted at the first dry run");
    expect(control(w, "Last dry run")).toEqual(["None yet"]);
    expect(source(w, "Last dry run")).toBe("A dry run writes nothing; its result is kept for 30 days.");

    const start = tryRow(w).get("a.btn-primary");
    expect(start.text()).toBe("Start the import");
    expect(start.attributes("href")).toBe("/settings/data/import");
    expect(tryRow(w).get("span.small").text().replace(/\s+/g, " ")).toBe(
      "Upload the file, see what was found, do a dry run, then import. Download a sample file",
    );
    const sample = tryRow(w).get("a[download]");
    expect(sample.attributes("href")).toBe("/api/v1/admin/import-samples/billcycle-import.zip");

    // The page is listed last under System, for an Admin, and is the one marked.
    const nav = w.findAll(".bc-sidenav a").map((a) => a.text());
    expect(nav.slice(nav.indexOf("Server"))).toEqual(["Server", "Import & export"]);
    expect(w.get(".bc-sidenav a[aria-current=page]").text()).toBe("Import & export");
  });

  it("shows what the last dry run counted, and how it went", async () => {
    const w = await open({ "GET /admin/imports": standing({ current: dryRun(), dry_run: dryRun() }) });
    expect(control(w, "What comes across")).toEqual([
      "Customers 8 · Invoices 18 · Payments 12 · Products 6 · Tax rates 3",
    ]);
    expect(source(w, "What comes across")).toBe("Counted at the last dry run");
    expect(control(w, "Last dry run")).toEqual([
      "Dec 8, 2026 by Sam Ortiz · no problems",
      "18 invoices would come across, totals matching",
    ]);
    expect(source(w, "Last dry run")).toBe("Kept for 30 days");
  });

  it("says how many problems the last dry run found", async () => {
    const problems = {
      ...ready,
      problems: [{ file: "", line: 0, id: "", text: "the file is not a ZIP." }],
      more_problems: 1,
    };
    const w = await open({
      "GET /admin/imports": standing({ dry_run: dryRun({ status: "problems", result: problems }) }),
    });
    expect(control(w, "Last dry run")).toEqual(["Dec 8, 2026 by Sam Ortiz · 2 problems"]);
  });

  it("says what came across once imported, and undoes it", async () => {
    const done = imported();
    let now: Standing = standing({ dry_run: done, last: done });
    const w = await open({
      "GET /admin/imports": () => json(now),
      "POST /admin/imports/7/reversals": () => {
        now = standing({
          dry_run: done,
          last: imported({ status: "undoing", progress: { phase: "undoing", done: 20, total: 40 } }),
        });
        return json(now.last, 202);
      },
    });
    expect(titles(w)).toEqual(["What came across", "Imported"]);
    expect(row(w, "Imported").get("h3 .bc-recent").text()).toBe("Asks you to sign in again");
    expect(control(w, "What came across")).toEqual([
      "Customers 8 · Invoices 18 · Payments 12 · Products 6 · Tax rates 3",
    ]);
    expect(source(w, "What came across")).toBe("Imported Dec 8, 2026 by Sam Ortiz");
    expect(control(w, "Imported")).toEqual([
      "Dec 8, 2026 by Sam Ortiz, in 1 minute 12 seconds",
      "The totals matched the file's: $5,791.65 outstanding in 4 open invoices.",
      "Undo the import",
    ]);
    expect(source(w, "Imported")).toBe("Removes everything it brought, while nothing new has been added.");
    expect(tryRow(w).text()).toBe(
      "Another import file goes only into an empty BillCycle. Add records beside these from a CSV file, below.",
    );
    expect(tryRow(w).find("a.btn").exists()).toBe(false);

    await row(w, "Imported").get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/imports/7/reversals");
    expect(row(w, "Imported").get("[data-test=run-line]").text()).toBe("Undoing the import: 50%.");
    expect(row(w, "Imported").find("button").exists()).toBe(false);

    // The page follows the undo to its end, and says it is done.
    now = standing({
      dry_run: done,
      last: imported({ status: "undone", undone_at: "2026-12-09T11:00:00Z", undone_by: "Sam Ortiz" }),
    });
    await vi.advanceTimersByTimeAsync(1000);
    await flushPromises();
    expect(titles(w)).toEqual(["What came across", "Last dry run"]);
    expect(control(w, "What came across")).toEqual(["Nothing: the import of Dec 8, 2026 was undone"]);
    expect(source(w, "What came across")).toBe("Undone Dec 9, 2026 by Sam Ortiz");
    expect(tryRow(w).get("a.btn-primary").text()).toBe("Start the import");
    expect(toasts()).toEqual(["The import was undone."]);
  });

  it("asks for the password before undoing, when it was not typed lately", async () => {
    const done = imported();
    const w = await open(
      {
        "GET /admin/imports": standing({ last: done }),
        "POST /admin/imports/7/reversals": () =>
          json({ code: "conflict", error: "An import is running. Try again once it has ended." }, 409),
      },
      { ...admin, recent_until: "2026-12-09T11:00:00Z" },
    );
    const session = useAdminSessionStore();
    await row(w, "Imported").get("button").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await flushPromises();
    expect(asked(fetchMock)).not.toContain("POST /admin/imports/7/reversals");

    await row(w, "Imported").get("button").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/imports/7/reversals");
    expect(row(w, "Imported").get(".alert-danger").text()).toBe("An import is running. Try again once it has ended.");
  });

  it("says why undo is no longer possible", async () => {
    const done = imported({ refusal: "an invoice has been paid since" });
    const w = await open({ "GET /admin/imports": standing({ last: done }) });
    expect(titles(w)).toEqual(["What came across", "Imported"]);
    expect(control(w, "Imported")).toEqual([
      "Dec 8, 2026 by Sam Ortiz, in 1 minute 12 seconds",
      "The totals matched the file's: $5,791.65 outstanding in 4 open invoices.",
      "Undo is no longer possible: an invoice has been paid since.",
    ]);
    expect(row(w, "Imported").find(".src").exists()).toBe(false);
    expect(chipped(w, "Imported")).toBe(false);
  });

  it("says an import of nothing outstanding, made in less than a second", async () => {
    const done = imported({ took_ms: 300, result: { ...ready, open: [] } });
    const w = await open({ "GET /admin/imports": standing({ last: done }) });
    expect(control(w, "Imported").slice(0, 2)).toEqual([
      "Dec 8, 2026 by Sam Ortiz, in less than a second",
      "The totals matched the file's, and nothing was outstanding.",
    ]);
  });

  it("is not listed for those who may not change the server's settings", async () => {
    const w = await open({ "GET /admin/imports": standing() }, billing);
    expect(w.findAll(".bc-sidenav a").map((a) => a.text())).not.toContain("Import & export");
  });

  it("says what went wrong when it cannot be read", async () => {
    const w = await open({
      "GET /admin/imports": () => json({ code: "not_found", error: "Something went wrong." }, 404),
    });
    expect(w.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(w.find("section").exists()).toBe(false);
  });
});
