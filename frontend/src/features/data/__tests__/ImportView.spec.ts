// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Import, ImportStatus } from "@/features/data/api";
import ImportView from "@/features/data/ImportView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { anImport, dryRun, found, imported, ready, standing } from "./imports";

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
async function open(answers: Answers, me: Staff = admin): Promise<VueWrapper> {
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
      { path: "/settings/data/import", name: "admin-settings-data-import", component: ImportView },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/subscriptions", name: "admin-subscriptions", component: Blank },
    ],
  });
  await router.push("/settings/data/import");
  wrapper = mount(ImportView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// following answers each read of import 7 with what now holds, as the server goes on with it.
let now: Import;
const following = (): Answers => ({ "GET /admin/imports/7": () => json(now) });

// tick lets a second go by, and the page ask again.
async function tick(): Promise<void> {
  await vi.advanceTimersByTimeAsync(1000);
  await flushPromises();
}

const stage = (w: VueWrapper) => w.get("[data-test=import-steps]").attributes("data-stage");
const steps = (w: VueWrapper) =>
  w.findAll(".bc-steps li").map((li) => (li.classes("done") ? "done" : li.classes("now") ? "now" : "to come"));
const foot = (w: VueWrapper) => w.findAll(".bc-set-pad.border-top").at(-1)!;
const buttons = (w: VueWrapper) =>
  foot(w)
    .findAll("button, a.btn")
    .map((b) => b.text());
const button = (w: VueWrapper, text: string) => w.findAll("button").find((b) => b.text() === text)!;
const toasts = () => useToastsStore().items.map((i) => i.message);

// choose picks a file in the box, as the browser's chooser does.
async function choose(w: VueWrapper, file: File): Promise<void> {
  const input = w.get('input[type="file"]');
  Object.defineProperty(input.element, "files", { value: [file], configurable: true });
  await input.trigger("change");
  await flushPromises();
}
const zip = (name = "billcycle-import.zip") => new File(["PK"], name, { type: "application/zip" });

describe("the import's steps", () => {
  // Each status of the import under way, the step it opens at, and what the foot offers.
  const cases: { status: ImportStatus; more?: Partial<Import>; stage: string; steps: string[]; foot: string[] }[] = [
    {
      status: "counting",
      more: { written_at: null, found: [] },
      stage: "reading",
      steps: ["done", "now", "to come", "to come"],
      foot: [],
    },
    {
      status: "counted",
      stage: "counted",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Do a dry run", "Back"],
    },
    {
      status: "problems",
      more: {
        written_at: null,
        found: [],
        result: { ...ready, problems: [{ file: "", line: 0, id: "", text: "the file is not a ZIP." }] },
      },
      stage: "readProblems",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Upload another file"],
    },
    {
      status: "failed",
      more: {
        written_at: null,
        found: [],
        problem: "Something went wrong on the server while it read the file. Upload it again.",
      },
      stage: "readFailed",
      steps: ["done", "now", "to come", "to come"],
      foot: ["Upload another file"],
    },
    { status: "waiting", stage: "waitingDry", steps: ["done", "done", "now", "to come"], foot: [] },
    {
      status: "dry_running",
      more: { progress: { phase: "writing", done: 64, total: 100 } },
      stage: "dryRunning",
      steps: ["done", "done", "now", "to come"],
      foot: [],
    },
    {
      status: "ready",
      more: dryRun(),
      stage: "ready",
      steps: ["done", "done", "now", "to come"],
      foot: ["Import now", "Back"],
    },
    {
      status: "problems",
      more: {
        result: {
          ...ready,
          problems: [{ file: "invoices.jsonl", line: 3, id: "inv-3", text: "its customer is not in the file." }],
        },
      },
      stage: "problems",
      steps: ["done", "done", "now", "to come"],
      foot: ["Upload another file", "Back"],
    },
    {
      status: "failed",
      more: { problem: "BillCycle stopped while it ran. Nothing was written." },
      stage: "failed",
      steps: ["done", "done", "now", "to come"],
      foot: ["Do a dry run again", "Back"],
    },
    {
      status: "waiting",
      more: { dry_run_key: "k1" },
      stage: "waitingImport",
      steps: ["done", "done", "done", "now"],
      foot: [],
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
    it(`opens at ${c.stage} for an import ${c.status}`, async () => {
      const imp = anImport({ ...c.more, status: c.status });
      const w = await open({ "GET /admin/imports": standing({ current: imp }), "GET /admin/imports/7": imp });
      expect(stage(w)).toBe(c.stage);
      expect(steps(w)).toEqual(c.steps);
      // A run going on has no foot, only its bar.
      expect(c.foot.length > 0 ? buttons(w) : w.find("[data-test=run-line]").exists()).toEqual(
        c.foot.length > 0 ? c.foot : true,
      );
    });
  }

  it("opens at Done for the last import, and at the upload when there is none", async () => {
    const done = await open({ "GET /admin/imports": standing({ last: imported() }) });
    expect(stage(done)).toBe("imported");
    expect(steps(done)).toEqual(["done", "done", "done", "done"]);
    done.unmount();
    wrapper = null;
    const undone = await open({ "GET /admin/imports": standing({ last: imported({ status: "undone" }) }) });
    expect(stage(undone)).toBe("upload");
    expect(steps(undone)).toEqual(["now", "to come", "to come", "to come"]);
  });

  it("uploads the file chosen, reads it, and lets a step be looked at again", async () => {
    now = anImport({ status: "counting", written_at: null, found: [] });
    const w = await open({
      "GET /admin/imports": standing(),
      "POST /admin/imports": () => json(now, 202),
      ...following(),
    });
    expect(stage(w)).toBe("upload");
    expect(w.findAll(".bc-upload > span").map((e) => e.text().replace(/\s+/g, " "))).toEqual([
      "Drop the import file here, or choose a file",
      "A BillCycle import file (.zip), up to 64 MB.",
    ]);
    expect(
      w
        .get("select")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["A BillCycle import file"]);
    expect(w.get(".form-text").text()).toBe("Other importers join this list as they come.");
    expect(w.get("details summary").text()).toBe("Where an import file comes from");
    expect(w.get("details p").text()).toBe(
      "For another system, a converter written for it makes one; the file's documentation says what each record holds. Download a sample file to see one.",
    );
    expect(w.get("details a").attributes("href")).toBe("/api/v1/admin/import-samples/billcycle-import.zip");
    expect(w.get(".alert-info").text()).toBe(
      "BillCycle reads the file and writes nothing until you import. The system you are leaving keeps running until you stop it. The file is deleted when the import is done or cancelled, and after 30 days at most.",
    );
    expect(buttons(w)).toEqual(["Read and count", "Cancel"]);
    expect(foot(w).get("span").text()).toBe("Asks you to sign in again first.");
    expect(button(w, "Read and count").attributes("disabled")).toBeDefined();

    await choose(w, zip());
    expect(w.findAll(".bc-upload > span").map((e) => e.text().replace(/\s+/g, " "))).toEqual([
      "billcycle-import.zip · chosen",
      "Drop another here, or choose a file. A BillCycle import file (.zip), up to 64 MB.",
    ]);
    expect(asked(fetchMock)).not.toContain("POST /admin/imports");
    await button(w, "Read and count").trigger("click");
    await flushPromises();
    const form = fetchMock.mock.calls.find(([, init]) => init?.method === "POST")![1]!.body as FormData;
    expect(form.get("source")).toBe("file");
    expect((form.get("file") as File).name).toBe("billcycle-import.zip");
    expect(stage(w)).toBe("reading");
    expect(w.get("[data-test=run-line]").text()).toBe("Reading the file…");

    now = anImport();
    await tick();
    expect(stage(w)).toBe("counted");
    expect(w.get(".alert-success").text().replace(/\s+/g, " ")).toBe(
      "Read billcycle-import.zip. Written by BillCycle's sample on Dec 4, 2026.",
    );
    expect(w.findAll("tbody tr")).toHaveLength(5);
    // A file without earlier links has no box for them.
    expect(w.find("[data-test=choices]").exists()).toBe(false);
    expect(w.findAll(".bc-set-pad.border-top")[0]!.text().replace(/\s+/g, " ")).toBe(
      "Not in an import file: staff (add them on Team), settings and email templates (set them under Settings and Email templates), files, and Stripe's and PayPal's keys (enter them under Payments).",
    );
    expect(foot(w).get("span").text()).toBe("Works the whole import out, and writes nothing.");

    // Back: the file as uploaded, and on again without uploading it again.
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("upload");
    expect(w.get(".bc-upload").text()).toContain("billcycle-import.zip · uploaded");
    await button(w, "Read and count").trigger("click");
    expect(stage(w)).toBe("counted");
    expect(asked(fetchMock).filter((a) => a === "POST /admin/imports")).toHaveLength(1);
  });

  it("asks for the password before uploading, when it was not typed lately", async () => {
    const w = await open(
      {
        "GET /admin/imports": standing(),
        "POST /admin/imports": () =>
          json(
            {
              code: "conflict",
              error:
                "BillCycle already holds customers or documents, and an import file goes only into an empty BillCycle.",
            },
            409,
          ),
      },
      { ...admin, recent_until: "2026-12-09T11:00:00Z" },
    );
    const session = useAdminSessionStore();
    await choose(w, zip());
    await button(w, "Read and count").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await flushPromises();
    expect(asked(fetchMock)).not.toContain("POST /admin/imports");

    await button(w, "Read and count").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    expect(stage(w)).toBe("upload");
    expect(w.get(".alert-danger").text()).toBe(
      "BillCycle already holds customers or documents, and an import file goes only into an empty BillCycle.",
    );
    expect(w.get(".bc-upload").text()).toContain("billcycle-import.zip · chosen");
  });

  it("does the dry run of the kinds ticked, then the import, and says what came across", async () => {
    now = anImport();
    const w = await open({
      "GET /admin/imports": standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => {
        now = anImport({ status: "waiting", leave: ["products"] });
        return json(now, 202);
      },
      "POST /admin/imports/7/runs": () => {
        now = dryRun({ status: "waiting", leave: ["products"] });
        return json(now, 202);
      },
      ...following(),
    });
    await w.get("tr[data-kind=customers] input").setValue(false);
    expect(button(w, "Do a dry run").attributes("disabled")).toBeUndefined();
    for (const kind of ["products", "tax_rates"]) {
      await w.get(`tr[data-kind=${kind}] input`).setValue(false);
    }
    expect(button(w, "Do a dry run").attributes("disabled")).toBeDefined();
    await w.get("tr[data-kind=customers] input").setValue(true);
    await w.get("tr[data-kind=tax_rates] input").setValue(true);
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({
      leave: ["invoices", "payments", "products"],
      leave_links: false,
      invite: false,
    });
    expect(stage(w)).toBe("waitingDry");
    expect(w.get("[data-test=run-line]").text()).toBe("Waits for the import that is running.");

    now = anImport({
      status: "dry_running",
      leave: ["products"],
      progress: { phase: "writing", done: 50, total: 100 },
    });
    await tick();
    expect(w.get("[data-test=run-line]").text()).toBe("Doing the dry run: 50%.");
    now = dryRun({ leave: ["products"] });
    await tick();
    expect(stage(w)).toBe("ready");
    expect(foot(w).get("span").text()).toBe("Takes about 4 seconds. Undo stays possible until something new is added.");

    // Back: the boxes as the dry run left them, and on to it again.
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("counted");
    expect((w.get("tr[data-kind=products] input").element as HTMLInputElement).checked).toBe(false);
    expect((w.get("tr[data-kind=customers] input").element as HTMLInputElement).checked).toBe(true);

    now = dryRun({ leave: ["products"] });
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("upload");
    await button(w, "Read and count").trigger("click");
    expect(stage(w)).toBe("ready");

    await button(w, "Import now").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/runs")).toEqual({ key: "k1" });
    expect(stage(w)).toBe("waitingImport");
    now = dryRun({ status: "importing", progress: { phase: "writing", done: 10, total: 100 } });
    await tick();
    expect(w.get("[data-test=run-line]").text()).toBe("Importing: 10%. Nothing is written until it ends.");
    now = imported();
    await tick();
    expect(stage(w)).toBe("imported");
    expect(w.get("[data-test=imported]").text().replace(/\s+/g, " ")).toBe(
      "Imported in 1 minute 12 seconds. 8 customers, 18 invoices, 12 payments, 6 products and the rest. The totals match.",
    );
    expect(w.get("h3").text()).toBe("Next");
    expect(
      w
        .findAll(".list-group-item")
        .map((li) => [
          li.get(".fw-semibold").text(),
          li.get(".small").text(),
          li.find("a.btn").exists() ? li.get("a.btn").attributes("href") : "",
        ]),
    ).toEqual([
      ["Stop the earlier system", "So it sends no more invoices or reminders of its own.", ""],
      ["Invite customers to the portal", "From Customers, one at a time or all at once.", "/customers?portal=never"],
      [
        "Connect Stripe and PayPal",
        "Their keys are not in an import file. They take cards, bank accounts and PayPal, and autopay.",
        "/settings/payments",
      ],
    ]);
    expect(buttons(w)).toEqual(["Undo the import"]);
    expect(foot(w).get("span").text()).toBe(
      "Removes everything it brought, while nothing new has been added. Asks you to sign in again.",
    );
  });

  it("offers to keep the earlier links when the file carries some, and does the dry run of the choice", async () => {
    const linked = found.map((f) => (f.kind === "invoices" ? { ...f, linked: 4 } : f));
    now = anImport({ found: linked });
    const w = await open({
      "GET /admin/imports": standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => {
        now = anImport({ found: linked, status: "waiting", leave_links: true });
        return json(now, 202);
      },
      ...following(),
    });
    const box = () => w.get("[data-test=choices] input");
    const ticked = () => (box().element as HTMLInputElement).checked;
    const help = () => w.get("[data-test=choices] .form-text").text();
    expect(w.get("[data-test=choices]").classes()).toEqual(["bc-set-pad", "py-3", "border-top", "d-grid", "gap-2"]);
    expect(w.get("[data-test=choices] label").text()).toBe("Keep the earlier links to invoices and quotes working");
    expect(w.get("[data-test=choices] label").attributes("for")).toBe(box().attributes("id"));
    expect(ticked()).toBe(true);
    expect(help()).toBe(
      "They are in customers' inboxes. After the move they open the same invoice or quote in BillCycle.",
    );
    expect(box().attributes("aria-describedby")).toBe(w.get("[data-test=choices] .form-text").attributes("id"));
    // The line of what an import file cannot hold follows the box, under the same rule.
    expect(w.get("[data-test=left-out]").classes()).toContain("pb-3");
    expect(w.get("[data-test=left-out]").classes()).not.toContain("border-top");

    // Leaving out the invoices, which carry them, leaves the box waiting, unticked, until they come back.
    await w.get("tr[data-kind=invoices] input").setValue(false);
    expect(box().attributes("disabled")).toBeDefined();
    expect(ticked()).toBe(false);
    expect(help()).toBe("Earlier links need their invoices.");
    await w.get("tr[data-kind=invoices] input").setValue(true);
    expect(box().attributes("disabled")).toBeUndefined();
    expect(ticked()).toBe(true);

    await box().setValue(false);
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({
      leave: ["payments"],
      leave_links: true,
      invite: false,
    });

    // Back from the dry run, the box is as it was sent.
    now = dryRun({ found: linked, leave_links: true });
    await tick();
    expect(stage(w)).toBe("ready");
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("counted");
    expect(ticked()).toBe(false);
  });

  it.each([
    ["the invoices and the quotes", { invoices: 4, quotes: 2 }, "Earlier links need their invoices and quotes."],
    ["the quotes alone", { quotes: 2 }, "Earlier links need their quotes."],
  ])("names %s, which the earlier links wait for", async (_, linked: Record<string, number>, line) => {
    const quotes = { kind: "quotes", count: 3, needs: ["customers"], first: "", last: "", linked: 0, logins: 0 };
    const listed = [...found, quotes].map((f) => ({ ...f, linked: linked[f.kind] ?? 0 }));
    const w = await open({ "GET /admin/imports": standing({ current: anImport({ found: listed }) }) });
    await w.get("tr[data-kind=customers] input").setValue(false);
    expect(w.get("[data-test=choices] .form-text").text()).toBe(line);
    expect(w.get("[data-test=choices] input").attributes("disabled")).toBeDefined();
  });

  it("opens with the earlier links left out, when the dry run left them out", async () => {
    const linked = found.map((f) => (f.kind === "invoices" ? { ...f, linked: 4 } : f));
    const w = await open({
      "GET /admin/imports": standing({ current: anImport({ found: linked, leave_links: true }) }),
    });
    expect((w.get("[data-test=choices] input").element as HTMLInputElement).checked).toBe(false);
    expect(w.get("[data-test=choices] label").text()).toBe("Keep the earlier links to invoices and quotes working");
  });

  it("offers to invite the people who had a login, unticked, and does the dry run of the choice", async () => {
    const logins = found.map((f) => (f.kind === "customers" ? { ...f, logins: 5 } : f));
    const inviting = {
      ...ready,
      warnings: [...ready.warnings, { code: "invitations", count: 5, values: {}, examples: [], more: 0 }],
    };
    now = anImport({ found: logins });
    const w = await open({
      "GET /admin/imports": standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => {
        now = anImport({ found: logins, status: "waiting", invite: true });
        return json(now, 202);
      },
      ...following(),
    });
    const box = () => w.get("[data-test=invite] input");
    const ticked = () => (box().element as HTMLInputElement).checked;
    const help = () => w.get("[data-test=invite] .form-text").text();
    // The box is the only one when the file carries no earlier links, under the table's rule, unticked.
    expect(w.findAll("[data-test=choices] .form-check")).toHaveLength(1);
    expect(w.get("[data-test=choices]").classes()).toEqual(["bc-set-pad", "py-3", "border-top", "d-grid", "gap-2"]);
    expect(w.get("[data-test=invite] label").text()).toBe("Invite the 5 people who had a login to the portal");
    expect(w.get("[data-test=invite] label").attributes("for")).toBe(box().attributes("id"));
    expect(ticked()).toBe(false);
    expect(help()).toBe(
      "Their earlier passwords are not brought across. The invitations go as the import ends, and then the import cannot be undone. You can invite them later, from Customers.",
    );
    expect(box().attributes("aria-describedby")).toBe(w.get("[data-test=invite] .form-text").attributes("id"));
    expect(w.get("[data-test=left-out]").classes()).toContain("pb-3");

    // Ticked, it waits while the customers are left out, unticked, and comes back ticked with them.
    await box().setValue(true);
    await w.get("tr[data-kind=customers] input").setValue(false);
    expect(box().attributes("disabled")).toBeDefined();
    expect(ticked()).toBe(false);
    expect(help()).toBe("Invitations need their customers.");
    await w.get("tr[data-kind=customers] input").setValue(true);
    await w.get("tr[data-kind=invoices] input").setValue(true);
    await w.get("tr[data-kind=payments] input").setValue(true);
    expect(box().attributes("disabled")).toBeUndefined();
    expect(ticked()).toBe(true);

    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({ leave: [], leave_links: false, invite: true });

    // The dry run says so, and so does the line beside Import now, as undo cannot follow the invitations.
    now = dryRun({ found: logins, invite: true, result: inviting });
    await tick();
    expect(stage(w)).toBe("ready");
    expect(w.findAll("[data-test=worth] li").at(-1)!.text()).toBe(
      "5 people who had a login are invited to the portal as the import ends, and then it cannot be undone.",
    );
    expect(foot(w).get("span").text()).toBe(
      "Takes about 4 seconds. The invitations go as it ends, and then it cannot be undone.",
    );

    // Back from the dry run, the box is as it was sent.
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("counted");
    expect(ticked()).toBe(true);
  });

  it("sends no invitation while the customers are left out, though the box was ticked", async () => {
    const logins = found.map((f) => (f.kind === "customers" ? { ...f, logins: 1 } : f));
    const w = await open({
      "GET /admin/imports": standing({ current: anImport({ found: logins, invite: true }) }),
      "POST /admin/imports/7/dry-runs": json(anImport({ found: logins, status: "waiting" }), 202),
      ...following(),
    });
    expect(w.get("[data-test=invite] label").text()).toBe("Invite the 1 person who had a login to the portal");
    expect((w.get("[data-test=invite] input").element as HTMLInputElement).checked).toBe(true);
    await w.get("tr[data-kind=customers] input").setValue(false);
    await w.get("tr[data-kind=products] input").setValue(true);
    await button(w, "Do a dry run").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({
      leave: ["customers", "invoices", "payments"],
      leave_links: false,
      invite: false,
    });
  });

  it("shows both boxes as drawn, the earlier links first", async () => {
    const both = found.map((f) =>
      f.kind === "customers" ? { ...f, logins: 5 } : f.kind === "invoices" ? { ...f, linked: 4 } : f,
    );
    const w = await open({ "GET /admin/imports": standing({ current: anImport({ found: both }) }) });
    expect(w.findAll("[data-test=choices] label").map((l) => l.text())).toEqual([
      "Keep the earlier links to invoices and quotes working",
      "Invite the 5 people who had a login to the portal",
    ]);
    expect(w.findAll("[data-test=choices] input").map((i) => (i.element as HTMLInputElement).checked)).toEqual([
      true,
      false,
    ]);
  });

  it("says when the people who had a login were invited, after which undo is no longer possible", async () => {
    const result = { ...ready, invited: 5 };
    const refusal = "the people who had a login have been invited to the portal";
    const w = await open({ "GET /admin/imports": standing({ last: imported({ invite: true, result, refusal }) }) });
    expect(w.get("[data-test=imported]").text().replace(/\s+/g, " ")).toBe(
      "Imported in 1 minute 12 seconds. 8 customers, 18 invoices, 12 payments, 6 products and the rest. The totals match. 5 people who had a login were invited to the portal.",
    );
    expect(w.get("[data-test=imported]").element.textContent).toMatch(/invited to the portal\.$/);
    expect(w.find("[data-test=not-invited]").exists()).toBe(false);
    expect(w.get("[data-test=no-undo]").text()).toBe(
      "Undo is no longer possible: the people who had a login have been invited to the portal.",
    );
    expect(buttons(w)).toEqual([]);
    w.unmount();
    wrapper = null;
    const one = await open({
      "GET /admin/imports": standing({ last: imported({ invite: true, result: { ...ready, invited: 1 }, refusal }) }),
    });
    expect(one.get("[data-test=imported]").text()).toContain("1 person who had a login was invited to the portal.");
    one.unmount();
    wrapper = null;
    const quick = await open({
      "GET /admin/imports": standing({
        current: dryRun({
          dry_run_ms: 300,
          invite: true,
          result: { ...ready, warnings: [{ code: "invitations", count: 1, values: {}, examples: [], more: 0 }] },
        }),
      }),
    });
    expect(foot(quick).get("span").text()).toBe(
      "Takes less than a second. The invitations go as it ends, and then it cannot be undone.",
    );
  });

  it("says when the invitations could not be sent, and where to send them from, as the import stands", async () => {
    const w = await open({
      "GET /admin/imports": standing({ last: imported({ invite: true, result: { ...ready, not_invited: 5 } }) }),
    });
    // Nothing follows the totals when nobody was invited.
    expect(w.get("[data-test=imported]").element.textContent).toMatch(/The totals match\.$/);
    expect(w.get("[data-test=not-invited]").text().replace(/\s+/g, " ")).toBe(
      "The invitations to the portal could not be sent, and the import stands: invite the 5 people who had a login from Customers.",
    );
    expect(w.get("[data-test=not-invited] a").attributes("href")).toBe("/customers?portal=never");
    expect(w.get("[data-test=not-invited]").element.closest(".alert")!.classList.contains("alert-warning")).toBe(true);
    // Undo stays possible, as nothing was sent.
    expect(buttons(w)).toEqual(["Undo the import"]);
    w.unmount();
    wrapper = null;
    const one = await open({
      "GET /admin/imports": standing({ last: imported({ invite: true, result: { ...ready, not_invited: 1 } }) }),
    });
    expect(one.get("[data-test=not-invited]").text().replace(/\s+/g, " ")).toBe(
      "The invitations to the portal could not be sent, and the import stands: invite the 1 person who had a login from Customers.",
    );
  });

  it.each([
    ["Stripe alone", ["stripe_secret_key"], true],
    ["PayPal alone", ["paypal_secret"], true],
    ["both", ["stripe_secret_key", "paypal_secret"], false],
  ])("offers to connect Stripe and PayPal while one is not, with %s connected", async (_, saved, offered) => {
    const secret = (name: string) => ({ name, kind: "text", value: null, secret: true, set: saved.includes(name) });
    const w = await open({
      "GET /admin/imports": standing({ last: imported() }),
      "GET /admin/settings": {
        health: { mail: "warn" },
        sections: [
          { name: "stripe", settings: [secret("stripe_secret_key")] },
          { name: "paypal", settings: [secret("paypal_secret")] },
        ],
      },
    });
    expect(w.findAll(".list-group-item .fw-semibold").map((n) => n.text())).toEqual(
      offered
        ? ["Stop the earlier system", "Invite customers to the portal", "Connect Stripe and PayPal"]
        : ["Stop the earlier system", "Invite customers to the portal"],
    );
    // The settings are read once, for the side nav's dots too.
    expect(asked(fetchMock).filter((a) => a === "GET /admin/settings")).toHaveLength(1);
    expect(w.find(".bc-sidenav .bc-dot").exists()).toBe(true);
  });

  it("offers to check the subscriptions, second, when the import brought some", async () => {
    const brought = (count: number) => ({ ...ready, brought: [...ready.brought, { kind: "subscriptions", count }] });
    const items = (w: VueWrapper) =>
      w
        .findAll(".list-group-item")
        .map((li) => [
          li.get(".fw-semibold").text(),
          li.get(".small").text(),
          li.find("a.btn").exists() ? li.get("a.btn").attributes("href") : "",
        ]);
    const w = await open({ "GET /admin/imports": standing({ last: imported({ result: brought(9) }) }) });
    expect(items(w).slice(0, 3)).toEqual([
      ["Stop the earlier system", "So it sends no more invoices or reminders of its own.", ""],
      ["Check the subscriptions", "Each runs from its next date, sent and charged as set.", "/subscriptions"],
      ["Invite customers to the portal", "From Customers, one at a time or all at once.", "/customers?portal=never"],
    ]);
    expect(w.get(".list-group-item:nth-child(2) i").classes()).toContain("bi-arrow-repeat");
    w.unmount();
    wrapper = null;
    const none = await open({ "GET /admin/imports": standing({ last: imported({ result: brought(0) }) }) });
    expect(items(none).map(([what]) => what)).not.toContain("Check the subscriptions");
  });

  it("says what was brought when it is four kinds or fewer, and a dry run of no time", async () => {
    const few = {
      ...ready,
      brought: [
        { kind: "customers", count: 1 },
        { kind: "products", count: 2 },
      ],
    };
    const w = await open({ "GET /admin/imports": standing({ last: imported({ result: few, took_ms: 200 }) }) });
    expect(w.get("[data-test=imported]").text().replace(/\s+/g, " ")).toBe(
      "Imported in less than a second. 1 customer and 2 products. The totals match.",
    );
    w.unmount();
    wrapper = null;
    const quick = await open({ "GET /admin/imports": standing({ current: dryRun({ dry_run_ms: 300 }) }) });
    expect(foot(quick).get("span").text()).toBe(
      "Takes less than a second. Undo stays possible until something new is added.",
    );
    quick.unmount();
    wrapper = null;
    const long = await open({ "GET /admin/imports": standing({ current: dryRun({ dry_run_ms: 72_000 }) }) });
    expect(foot(long).get("span").text()).toBe(
      "Takes about a minute. Undo stays possible until something new is added.",
    );
  });

  it("refuses Import now on SQLite when the write would hold everything too long", async () => {
    const bound =
      "This file takes 25 seconds to write, and BillCycle on SQLite holds every other change meanwhile. Import it with the command, with BillCycle stopped, or move to PostgreSQL first.";
    const w = await open({ "GET /admin/imports": standing({ current: dryRun({ bound }) }) });
    expect(w.get("[data-test=bound]").text()).toBe(bound);
    expect(button(w, "Import now").attributes("disabled")).toBeDefined();
  });

  it("says why Import now was refused", async () => {
    const w = await open({
      "GET /admin/imports": standing({ current: dryRun() }),
      "POST /admin/imports/7/runs": () =>
        json({ code: "conflict", error: "The import changed meanwhile. Look at it again." }, 409),
    });
    await button(w, "Import now").trigger("click");
    await flushPromises();
    expect(stage(w)).toBe("ready");
    expect(w.get(".alert-danger").text()).toBe("The import changed meanwhile. Look at it again.");
  });

  it("lists the problems, and offers another file", async () => {
    const problems = {
      ...ready,
      problems: [{ file: "invoices.jsonl", line: 3, id: "inv-3", text: "its customer is not in the file." }],
    };
    const w = await open({
      "GET /admin/imports": standing({ current: anImport({ status: "problems", result: problems }) }),
    });
    expect(w.get(".alert-danger").text()).toBe("1 problem stops the import, and nothing was written.");
    expect(w.get("[data-test=problems]").text()).toBe(
      "invoices.jsonl, line 3, inv-3: its customer is not in the file.",
    );
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("counted");
    await button(w, "Back").trigger("click");
    expect(stage(w)).toBe("upload");
    expect(w.get(".bc-upload").text()).toContain("billcycle-import.zip · uploaded");

    w.unmount();
    wrapper = null;
    const again = await open({
      "GET /admin/imports": standing({ current: anImport({ status: "problems", result: problems }) }),
    });
    await button(again, "Upload another file").trigger("click");
    expect(stage(again)).toBe("upload");
  });

  it("does the dry run again after a run that stopped", async () => {
    now = anImport({
      status: "failed",
      leave: ["products"],
      problem: "BillCycle stopped while it ran. Nothing was written.",
    });
    const w = await open({
      "GET /admin/imports": standing({ current: now }),
      "POST /admin/imports/7/dry-runs": () => json(anImport({ status: "waiting", leave: ["products"] }), 202),
      ...following(),
    });
    expect(w.get("[data-test=stopped]").text()).toBe(
      "The import stopped. BillCycle stopped while it ran. Nothing was written.",
    );
    await button(w, "Do a dry run again").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/imports/7/dry-runs")).toEqual({
      leave: ["products"],
      leave_links: false,
      invite: false,
    });
    expect(stage(w)).toBe("waitingDry");
  });

  it("asks for another file after a reading that stopped", async () => {
    const w = await open({
      "GET /admin/imports": standing({
        current: anImport({
          status: "failed",
          written_at: null,
          found: [],
          problem: "Something went wrong on the server while it read the file. Upload it again.",
        }),
      }),
    });
    await button(w, "Upload another file").trigger("click");
    expect(stage(w)).toBe("upload");
    expect(w.get(".bc-upload").text()).not.toContain("uploaded");
  });

  it("gives up the import on Cancel, and leaves", async () => {
    const w = await open({
      "GET /admin/imports": standing({ current: anImport() }),
      "DELETE /admin/imports/7": () => new Response(null, { status: 204 }),
    });
    await button(w, "Back").trigger("click");
    await button(w, "Cancel").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /admin/imports/7");
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("says why Cancel was refused, and leaves without an import", async () => {
    const refused = await open({
      "GET /admin/imports": standing({ current: anImport() }),
      "DELETE /admin/imports/7": () =>
        json({ code: "conflict", error: "This import can no longer be cancelled." }, 409),
    });
    await button(refused, "Back").trigger("click");
    await button(refused, "Cancel").trigger("click");
    await flushPromises();
    expect(refused.get(".alert-danger").text()).toBe("This import can no longer be cancelled.");
    expect(router.currentRoute.value.name).toBe("admin-settings-data-import");
    refused.unmount();
    wrapper = null;

    const none = await open({ "GET /admin/imports": standing() });
    await button(none, "Cancel").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.startsWith("DELETE"))).toHaveLength(1);
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("undoes the import from Done, and goes back to the overview once it is undone", async () => {
    now = imported();
    const w = await open(
      {
        "GET /admin/imports": standing({ last: now }),
        "POST /admin/imports/7/reversals": () => {
          now = imported({ status: "undoing", progress: { phase: "undoing", done: 0, total: 0 } });
          return json(now, 202);
        },
        ...following(),
      },
      { ...admin, recent_until: "2026-12-09T11:00:00Z" },
    );
    const session = useAdminSessionStore();
    await button(w, "Undo the import").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    expect(stage(w)).toBe("undoing");
    expect(w.get("[data-test=run-line]").text()).toBe("Undoing the import…");
    now = imported({ status: "undone" });
    await tick();
    expect(toasts()).toEqual(["The import was undone."]);
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("says that an import was undone when that was over before the answer came", async () => {
    const w = await open({
      "GET /admin/imports": standing({ last: imported() }),
      "POST /admin/imports/7/reversals": () => json(imported({ status: "undone" }), 202),
    });
    await button(w, "Undo the import").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["The import was undone."]);
    expect(router.currentRoute.value.name).toBe("admin-settings-data");
  });

  it("says why undo is no longer possible", async () => {
    const w = await open({
      "GET /admin/imports": standing({ last: imported({ refusal: "a customer has signed in to the portal" }) }),
    });
    expect(foot(w).text()).toBe("Undo is no longer possible: a customer has signed in to the portal.");
  });

  it("says what went wrong when it cannot be read", async () => {
    const w = await open({
      "GET /admin/imports": () => json({ code: "not_found", error: "There is no import." }, 404),
    });
    expect(w.get(".alert-danger").text()).toBe("There is no import.");

    w.unmount();
    wrapper = null;
    now = anImport({ status: "counting", written_at: null, found: [] });
    let gone = false;
    const lost = await open({
      "GET /admin/imports": standing({ current: now }),
      "GET /admin/imports/7": () =>
        gone ? json({ code: "not_found", error: "There is no import 7." }, 404) : json(now),
    });
    gone = true;
    await tick();
    expect(lost.get(".alert-danger").text()).toBe("There is no import 7.");
  });
});
