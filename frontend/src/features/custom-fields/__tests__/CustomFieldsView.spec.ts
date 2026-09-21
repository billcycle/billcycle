// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import CustomFieldsView from "@/features/custom-fields/CustomFieldsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { costCentre, depositSlip, drawn, once, poNumber, poRequired, submit, win } from "./fields";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // Who added a field and when is said without the year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
// owner is an Admin, who may import too.
const owner: Staff = { ...admin, role: "admin", permissions: [...admin.permissions, "settings.server"] };

const Blank = { template: "<p>page</p>" };
async function open(answers: Answers, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/settings": json({ health: {} }), ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: CustomFieldsView },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/settings/data", name: "admin-settings-data", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
    ],
  });
  await router.push("/settings/custom-fields");
  wrapper = mount(CustomFieldsView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// rows are the table's rows as text: a record's row across it, and each field's cells, the hidden ones too, each line
// of a cell apart from the next.
const said = (el: Element): string =>
  Array.from(el.childNodes)
    .filter((n) => n.nodeType !== Node.COMMENT_NODE)
    .map((n) => n.textContent?.replace(/\s+/g, " ").trim() ?? "")
    .filter((s) => s !== "")
    .join(" ");
const rows = (w: VueWrapper): string[][] =>
  w.findAll("tbody tr").map((r) => r.findAll("th, td").map((c) => said(c.element)));

describe("Settings › Custom fields", () => {
  it("lists every field by record, with its type, when it is required, who added it and its variable", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: drawn() } });
    expect(w.get(".bc-sec-head h2").text()).toBe("6 fields");
    expect(w.get(".bc-sec-head p").text()).toBe("Each can be put in an email template, as its variable.");
    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["Field", "Shows", "In emails", "Change"]);
    expect(rows(w)).toEqual([
      ["On customers"],
      [
        "PO required Yes or no Added by Sam Ortiz, Nov 19 {{customer.po_required}}",
        "Staff only",
        "{{customer.po_required}}",
        "Edit",
      ],
      [
        "Account manager One of: Alex Rivera, Sam Ortiz, Priya Nair Added by Alex Rivera, Nov 2 {{customer.account_manager}}",
        "Staff only",
        "{{customer.account_manager}}",
        "Edit",
      ],
      [
        "Contract renews Date Added by Alex Rivera, Nov 2 {{customer.contract_renews}}",
        "Staff only",
        "{{customer.contract_renews}}",
        "Edit",
      ],
      ["On invoices"],
      [
        "PO number Text Required when the customer's PO required is yes Added by Sam Ortiz, Nov 19 {{invoice.po_number}}",
        "PDF, portal and emails",
        "{{invoice.po_number}}",
        "Edit",
      ],
      ["On quotes"],
      [
        "Wanted by Date Added by Alex Rivera, Nov 2 {{quote.wanted_by}}",
        "PDF and portal",
        "{{quote.wanted_by}}",
        "Edit",
      ],
      ["On payments"],
      [
        "Deposit slip Text Added by Sam Ortiz, Nov 19 {{payment.deposit_slip}}",
        "Staff only",
        "{{payment.deposit_slip}}",
        "Edit",
      ],
    ]);
    expect(w.get(".bc-head .btn-primary").text()).toBe("Add a field");
    expect(w.get("tbody .btn").attributes("aria-label")).toBe("Edit PO required");
    // The side nav lists the page under Customers.
    expect(w.findAll(".bc-sidenav h6").map((h) => h.text())).toEqual(["Business", "Billing", "Customers", "System"]);
    expect(w.get(".bc-sidenav a[href='/settings/custom-fields']").text()).toBe("Custom fields");
  });

  it("lists the fields on projects last, on customers, invoices, quotes, payments and projects", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: [poRequired, costCentre] } });
    expect(w.get(".bc-head p").text()).toBe(
      "Fields of your own, on customers, invoices, quotes, payments and projects.",
    );
    expect(rows(w).slice(2)).toEqual([
      ["On projects"],
      [
        "Cost centre Text Added by Sam Ortiz, Nov 19 {{project.cost_centre}}",
        "Staff only",
        "{{project.cost_centre}}",
        "Edit",
      ],
    ]);
  });

  it("says a field required always, and one whose condition is no longer listed by its variable", async () => {
    const always = { ...depositSlip, required: true };
    const orphan = { ...poNumber, required_when: "gone" };
    const w = await open({ "GET /admin/custom-fields": { items: [orphan, always] } });
    expect(rows(w)[1]![0]).toContain("Text Required when the customer's gone is yes Added by");
    expect(rows(w)[3]![0]).toContain("Text Required Added by");
  });

  it("asks for the first field when there is none", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: [] } });
    expect(w.find("table").exists()).toBe(false);
    expect(w.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(w.get(".bc-empty h3").text()).toBe("No custom fields yet");
    expect(w.get(".bc-empty p").text()).toBe(
      "Add a field for what BillCycle has no place for, such as a purchase order number on invoices.",
    );
    expect(w.findAll(".bc-empty .btn").map((b) => b.text())).toEqual(["Add a field"]);
  });

  it("offers an Admin the import from another system beside Add a field while there is none", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: [] } }, owner);
    expect(w.get(".bc-empty p").text()).toBe(
      "Add a field for what BillCycle has no place for, such as a purchase order number on invoices. Fields from " +
        "another system come across when you import.",
    );
    expect(w.findAll(".bc-empty .btn").map((b) => [b.text(), b.attributes("href")])).toEqual([
      ["Add a field", undefined],
      ["Import from another system", "/settings/data/import"],
    ]);
    expect(w.get(".bc-empty a.btn").classes()).toContain("btn-outline-secondary");
  });

  it("offers the import to nobody once there is a field", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: drawn() } }, owner);
    expect(w.find("a[href='/settings/data/import']").exists()).toBe(false);
  });

  it("shows whoever may only look the list without Add a field or Edit", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: drawn() } }, viewer);
    expect(w.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(w.findAll("tbody .btn")).toHaveLength(0);
  });

  it("shows nobody who may only look a way to add the first", async () => {
    const w = await open({ "GET /admin/custom-fields": { items: [] } }, viewer);
    expect(w.findAll(".bc-empty .btn")).toHaveLength(0);
  });

  it("says why the list could not be read", async () => {
    const w = await open({
      "GET /admin/custom-fields": () => json({ error: "The database is not answering.", code: "unavailable" }, 503),
    });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("table").exists()).toBe(false);
    expect(w.find(".bc-head .btn-primary").exists()).toBe(false);
  });

  it("adds a field through the window, and lists what it answered", async () => {
    const w = await open({
      "GET /admin/custom-fields": { items: [] },
      "POST /admin/custom-fields": () => json({ items: [depositSlip] }, 201),
    });
    const shown = once(document.body.querySelector(".modal")!, "shown.bs.modal");
    await w.get(".bc-empty .btn").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Add a field");
    await win().get("input.form-control").setValue("Deposit slip");
    await win().get("select").setValue("payment");
    await submit();
    expect(sent(fetchMock, "POST /admin/custom-fields")).toMatchObject({ on: "payment", name: "Deposit slip" });
    expect(rows(w)).toHaveLength(2);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Deposit slip added."]);
  });

  it("opens a field's Edit, and lists what its change answered", async () => {
    const renamed = { ...depositSlip, name: "Deposit slip number" };
    const w = await open({
      "GET /admin/custom-fields": { items: [depositSlip] },
      "PUT /admin/custom-fields/6": { items: [renamed] },
    });
    const shown = once(document.body.querySelector(".modal")!, "shown.bs.modal");
    await w.get("tbody .btn").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Edit Deposit slip");
    await win().get("input.form-control").setValue("Deposit slip number");
    await submit();
    expect(rows(w)[1]![0]).toContain("Deposit slip number");
  });
});
