// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { dana, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { Account, AccountField } from "@/features/portal-account/api";
import PortalAccountView from "@/features/portal-account/PortalAccountView.vue";
import { app } from "@/content/app";
import { i18n } from "@/i18n";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";
import { usePortalAccountStore, type Billing, type PayOffer } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { setBusinessZone } from "@/utils/dates";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  localStorage.clear();
  i18n.global.locale.value = "en";
  document.documentElement.lang = "";
});

// harbor is Harbor & Pine Dental's company as the drawing has it, its one currency the business's, its invoices going to
// Dana Whitlock, its office manager.
const harbor: Account = {
  name: "Harbor & Pine Dental",
  address_line1: "48 Commercial Street",
  address_line2: "Suite 3",
  city: "Portland",
  region: "ME",
  postcode: "04101",
  country: "US",
  tax_id: "",
  phone: "(207) 555-0186",
  contact: "Dana Whitlock",
  email: "office@harborpine.example",
  send_to: ["office@harborpine.example"],
  language: "en",
  languages: ["en", "de", "fr"],
  currency: "USD",
  currencies: ["USD"],
  choose: false,
  billed: true,
  updated_at: "2026-12-01T15:00:00Z",
  fields: [],
  whose: [{ email: "office@harborpine.example", name: "Dana Whitlock", title: "Office manager" }],
};

// shown are the business's own fields on customers that the portal shows Harbor & Pine: PO required, a PO contact
// required while it is yes, and Sites, which they may change; and Account manager, Contract renews and Notes, which
// staff keep, Notes holding nothing.
const own = (more: Partial<AccountField> & Pick<AccountField, "var" | "name" | "kind">): AccountField => ({
  choices: [],
  value: "",
  edits: true,
  required: false,
  required_when: "",
  ...more,
});
const shown: AccountField[] = [
  own({ var: "po_required", name: "PO required", kind: "yes_no" }),
  own({ var: "po_contact", name: "PO contact", kind: "text", required: true, required_when: "po_required" }),
  own({
    var: "sites",
    name: "Sites",
    kind: "several_of",
    choices: ["Portland", "Bangor", "Augusta"],
    value: ["Bangor"],
  }),
  own({
    var: "account_manager",
    name: "Account manager",
    kind: "one_of",
    choices: ["Alex Rivera", "Sam Ortiz"],
    value: "Sam Ortiz",
    edits: false,
  }),
  own({ var: "contract_renews", name: "Contract renews", kind: "date", value: "2027-04-11", edits: false }),
  own({ var: "notes", name: "Notes", kind: "text", edits: false }),
];

// coming is what the frame was told of the subscriptions of a customer not billed yet: Website care, whose first invoice
// comes on January 1, listed after Hosting, whose first comes on February 1.
const care: Billing["subscriptions"][number] = {
  id: 8,
  name: "Website care",
  status: "scheduled",
  charge_itself: false,
  currency: "USD",
  amount: 7900,
  every_count: 1,
  every_unit: "months",
  next: { on: "2027-01-01", due_on: "2027-01-16", total: 67900 },
};
const coming: Billing = {
  subscriptions: [
    { ...care, id: 9, name: "Hosting", next: { on: "2027-02-01", due_on: "2027-02-16", total: 2500 } },
    care,
  ],
  today: "2026-12-06",
};

const refused = (message: string, field?: string, status = 422): (() => Response) => {
  return () => json({ error: message, code: "validation_failed", details: field ? { field } : {} }, status);
};

// open shows Company details, the server answering as answers say and the account read as account is.
async function open(account: Account = harbor, answers: Answers = {}, name = "Fjord Works"): Promise<VueWrapper> {
  useBusinessStore().facts = {
    name,
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  usePortalSessionStore().me = structuredClone(dana);
  answer(fetchMock, { "GET /portal/account": account, ...answers });
  wrapper = await mountPage();
  await flushPromises();
  return wrapper;
}

// mountPage shows Company details at its address, among the pages it leads to.
async function mountPage(): Promise<VueWrapper> {
  const Page = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/account", name: "portal-account", component: PortalAccountView },
      { path: "/people", name: "portal-people", component: Page },
    ],
  });
  await router.push("/account");
  return mount(PortalAccountView, { global: { plugins: [router] } });
}

const field = (w: VueWrapper, id: string) => w.get<HTMLInputElement>(`#${id}`);
const box = (w: VueWrapper): string[] =>
  w
    .get("[data-testid=bill-to]")
    .element.innerHTML.split("<br>")
    .map((s) =>
      s
        .replace(/<[^>]+>/g, "")
        .replace(/&amp;/g, "&")
        .trim(),
    );
const foot = (w: VueWrapper) => w.get(".card-footer [role=status]");
const buttons = (w: VueWrapper) => w.findAll(".card-footer button");
const toasts = (): string[] => useToastsStore().items.map((t) => t.message);
const addresses = (w: VueWrapper): string[] => w.findAll(".list-group-item .fw-semibold").map((e) => e.text());

describe("Company details", () => {
  it("shows the company in its card beside the box an invoice prints, with nothing changed yet", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Company details");
    expect(w.get(".bc-head .bc-sub").text()).toBe("The name and address on your invoices, and where they are sent.");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Company", "Invoices and emails"]);
    expect(field(w, "pa-name").element.value).toBe("Harbor & Pine Dental");
    expect(field(w, "pa-line1").element.value).toBe("48 Commercial Street");
    expect(field(w, "pa-line2").element.value).toBe("Suite 3");
    expect(field(w, "pa-city").element.value).toBe("Portland");
    expect(field(w, "pa-state").element.value).toBe("ME");
    expect(field(w, "pa-zip").element.value).toBe("04101");
    expect(field(w, "pa-tax").element.value).toBe("");
    expect(field(w, "pa-tax").attributes("placeholder")).toBe("12-3456789");
    expect(field(w, "pa-phone").element.value).toBe("(207) 555-0186");
    expect(w.get("label[for=pa-state]").text()).toBe("State");
    expect(w.get("label[for=pa-zip]").text()).toBe("ZIP code");
    expect(w.get("label[for=pa-line2]").text()).toBe("Address line 2 (optional)");
    expect(w.get("#pa-tax-help").text()).toBe("Printed on your invoices.");
    expect(box(w)).toEqual([
      "Bill toHarbor & Pine Dental",
      "Dana Whitlock",
      "48 Commercial Street",
      "Suite 3",
      "Portland, ME 04101",
      "United States",
      "office@harborpine.example",
    ]);
    expect(w.get(".col-lg-5 p").text()).toBe(
      "A change shows on invoices sent after it; invoices already sent keep what they said. Fjord Works is told of each change.",
    );
    expect(foot(w).text()).toBe("No changes");
    expect(buttons(w).map((b) => [b.text(), b.attributes("disabled") !== undefined])).toEqual([
      ["Discard", true],
      ["Save changes", true],
    ]);
  });

  it("is the box alone, with no Add or Remove, while changing details is turned off, and says whom to write to", async () => {
    const w = await open();
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, company_details: false } };
    await flushPromises();
    expect(w.find("#pa-name").exists()).toBe(false);
    expect(w.find(".card-footer").exists()).toBe(false);
    expect(w.find('[data-testid="bill-to"]').exists()).toBe(true);
    expect(w.findAll("li button")).toHaveLength(0);
    expect(w.find('input[type="email"]').exists()).toBe(false);
    expect(w.findAll('[data-test="turned-off"]').map((l) => l.text())).toEqual([
      "To change these details, write to billing@fjord.example: Fjord Works changes them for you.",
      "To change these details, write to billing@fjord.example: Fjord Works changes them for you.",
    ]);
    // The currency is not the company's details, and stays.
    expect(w.find("#pa-currency").exists()).toBe(true);
  });

  it("counts what is typed, shows it in the box as it is typed, and puts it back with Discard", async () => {
    const w = await open();
    await field(w, "pa-tax").setValue("  01-2345678 ");
    expect(foot(w).text()).toBe("1 change not saved yet");
    expect(foot(w).classes()).toContain("text-primary");
    expect(box(w).at(-1)).toBe("Tax ID 01-2345678");
    await field(w, "pa-name").setValue("Harbor  &  Pine Dental ");
    expect(foot(w).text()).toBe("1 change not saved yet");
    await field(w, "pa-name").setValue("Harbor & Pine Family Dental");
    expect(foot(w).text()).toBe("2 changes not saved yet");
    expect(box(w)[0]).toBe("Bill toHarbor & Pine Family Dental");
    expect(buttons(w).every((b) => b.attributes("disabled") === undefined)).toBe(true);
    await buttons(w)[0]!.trigger("click");
    expect(field(w, "pa-name").element.value).toBe("Harbor & Pine Dental");
    expect(field(w, "pa-tax").element.value).toBe("");
    expect(foot(w).text()).toBe("No changes");
  });

  it("saves the card as the server keeps it, says when, and names the customer by what was saved", async () => {
    const savedAt = new Date(2026, 11, 9, 10, 32).toISOString();
    const saved = { ...harbor, name: "Harbor & Pine Family Dental", tax_id: "01-2345678", updated_at: savedAt };
    const w = await open(harbor, { "PUT /portal/account/company": saved });
    await field(w, "pa-name").setValue(" Harbor &  Pine Family Dental");
    await field(w, "pa-tax").setValue("01-2345678");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/company")).toEqual({
      name: "Harbor & Pine Family Dental",
      address_line1: "48 Commercial Street",
      address_line2: "Suite 3",
      city: "Portland",
      region: "ME",
      postcode: "04101",
      tax_id: "01-2345678",
      phone: "(207) 555-0186",
      fields: {},
    });
    expect(foot(w).text()).toBe("Saved today at 10:32 AM");
    expect(foot(w).find(".bi-check2.text-success").exists()).toBe(true);
    expect(field(w, "pa-name").element.value).toBe("Harbor & Pine Family Dental");
    expect(toasts()).toEqual(["Saved. Invoices from now on show your changes, and Fjord Works has been told."]);
    expect(usePortalSessionStore().me?.customer.name).toBe("Harbor & Pine Family Dental");
    await field(w, "pa-phone").setValue("(207) 555-0100");
    expect(foot(w).text()).toBe("1 change not saved yet");
  });

  it("says when they were saved by the business's clock, and again by its new one once it keeps another", async () => {
    const saved = { ...harbor, name: "Harbor & Pine Family Dental", updated_at: "2026-12-09T15:32:00Z" };
    const w = await open(harbor, { "PUT /portal/account/company": saved });
    setBusinessZone("America/New_York");
    await field(w, "pa-name").setValue("Harbor & Pine Family Dental");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(foot(w).text()).toBe("Saved today at 10:32 AM");
    setBusinessZone("Asia/Kolkata");
    await flushPromises();
    expect(foot(w).text()).toBe("Saved today at 9:02 PM");
  });

  it("takes a new city, state and ZIP code, as the address's other lines are taken", async () => {
    const moved = { ...harbor, address_line1: "12 Elm Street", address_line2: "", city: "Bangor", postcode: "04401" };
    const w = await open(harbor, { "PUT /portal/account/company": moved });
    await field(w, "pa-line1").setValue("12 Elm Street");
    await field(w, "pa-line2").setValue("");
    await field(w, "pa-city").setValue(" Bangor");
    await field(w, "pa-state").setValue("Maine");
    await field(w, "pa-zip").setValue("04401");
    expect(box(w).slice(2, 5)).toEqual(["12 Elm Street", "Bangor, Maine 04401", "United States"]);
    expect(foot(w).text()).toBe("5 changes not saved yet");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/company")).toMatchObject({
      address_line1: "12 Elm Street",
      address_line2: "",
      city: "Bangor",
      region: "Maine",
      postcode: "04401",
    });
    // The state is as the server keeps it.
    expect(field(w, "pa-state").element.value).toBe("ME");
    expect(box(w)[3]).toBe("Bangor, ME 04401");
    expect(toasts()).toEqual(["Saved. Invoices from now on show your new address, and Fjord Works has been told."]);
  });

  it("says staff are told of each change while the server has not said which business this is", async () => {
    const w = await open();
    useBusinessStore().facts = null;
    await flushPromises();
    expect(w.get(".col-lg-5 p").text()).toBe(
      "A change shows on invoices sent after it; invoices already sent keep what they said. Staff are told of each change.",
    );
  });

  it("says staff have been told when the business has no name yet", async () => {
    const w = await open(harbor, { "PUT /portal/account/company": { ...harbor, phone: "" } }, "");
    expect(w.get(".col-lg-5 p").text()).toBe(
      "A change shows on invoices sent after it; invoices already sent keep what they said. Staff are told of each change.",
    );
    await field(w, "pa-phone").setValue("");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(toasts()).toEqual(["Saved, and staff have been told."]);
  });

  it.each([
    [
      "the tax ID alone",
      { tax_id: "47-2918360" },
      "Saved. Invoices from now on show your tax ID, and Fjord Works has been told.",
    ],
    [
      "the address",
      { address_line1: "90 Commercial Street", address_line2: "" },
      "Saved. Invoices from now on show your new address, and Fjord Works has been told.",
    ],
    [
      "the name",
      { name: "Harbor & Pine Family Dental" },
      "Saved. Invoices from now on show your company's new name, and Fjord Works has been told.",
    ],
    [
      "a tax ID taken off",
      { tax_id: "" },
      "Saved. Invoices from now on show your changes, and Fjord Works has been told.",
    ],
    ["the phone alone", { phone: "(207) 555-0100" }, "Saved, and Fjord Works has been told."],
  ] as const)("names what was saved when it is %s", async (_, change, notice) => {
    const before = { ...harbor, tax_id: "12-3456789" };
    const w = await open(before, { "PUT /portal/account/company": { ...before, ...change } });
    const ids: Record<string, string> = {
      name: "pa-name",
      address_line1: "pa-line1",
      address_line2: "pa-line2",
      tax_id: "pa-tax",
      phone: "pa-phone",
    };
    for (const [f, value] of Object.entries(change)) {
      await field(w, ids[f]!).setValue(value);
    }
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(toasts()).toEqual([notice]);
  });

  it("says what the server refuses under the field it names, and anything else above the card", async () => {
    let refusal = refused("That name cannot be used here. Ask Fjord Works to change it for you.", "name");
    const w = await open(harbor, { "PUT /portal/account/company": () => refusal() });
    await field(w, "pa-name").setValue("Kestrel Law");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(field(w, "pa-name").classes()).toContain("is-invalid");
    expect(w.get("#pa-name + .invalid-feedback").text()).toBe(
      "That name cannot be used here. Ask Fjord Works to change it for you.",
    );
    expect(foot(w).text()).toBe("1 change not saved yet");

    // Each field says its own.
    for (const [id, name] of [
      ["pa-line1", "address_line1"],
      ["pa-line2", "address_line2"],
      ["pa-city", "city"],
      ["pa-state", "region"],
      ["pa-zip", "postcode"],
      ["pa-tax", "tax_id"],
      ["pa-phone", "phone"],
    ] as const) {
      refusal = refused("That is too long: 200 characters at most.", name);
      await w.get("form").trigger("submit");
      await flushPromises();
      expect(field(w, id).classes()).toContain("is-invalid");
      expect(w.findAll(".invalid-feedback").map((e) => e.text())).toEqual([
        "That is too long: 200 characters at most.",
      ]);
    }

    refusal = refused("Something is wrong with the card.", "", 409);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.findAll(".invalid-feedback")).toHaveLength(0);
    expect(w.get("form .alert-danger").text()).toBe("Something is wrong with the card.");

    refusal = refused("That is not one of the card's.", "currency");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get("form .alert-danger").text()).toBe("That is not one of the card's.");

    // Discard takes back what was said with what was typed.
    await buttons(w)[0]!.trigger("click");
    expect(w.find("form .alert-danger").exists()).toBe(false);
  });

  it("saves nothing while nothing has changed, and once while a save is on its way", async () => {
    let finish: (r: Response) => void = () => undefined;
    const w = await open(harbor, {
      "PUT /portal/account/company": () => new Promise<Response>((done) => (finish = done)) as unknown as Response,
    });
    await w.get("form").trigger("submit");
    await field(w, "pa-phone").setValue("(207) 555-0100");
    await w.get("form").trigger("submit");
    await w.get("form").trigger("submit");
    expect(asked(fetchMock).filter((a) => a.startsWith("PUT"))).toEqual(["PUT /portal/account/company"]);
    expect(buttons(w).every((b) => b.attributes("disabled") !== undefined)).toBe(true);
    finish(json({ ...harbor, phone: "(207) 555-0100" }));
    await flushPromises();
    expect(foot(w).text()).toMatch(/^Saved today at /);
  });

  it("says the state and ZIP code are a region and a postcode outside the US", async () => {
    const w = await open({ ...harbor, country: "CA", region: "ON", postcode: "K1P 1J1", city: "Ottawa" });
    expect(w.get("label[for=pa-state]").text()).toBe("Province");
    expect(w.get("label[for=pa-zip]").text()).toBe("Postcode");
    expect(box(w)).toContain("Canada");
  });

  it("says the state is a region anywhere else", async () => {
    const w = await open({ ...harbor, country: "GB", region: "", postcode: "EC1A 1BB", city: "London" });
    expect(w.get("label[for=pa-state]").text()).toBe("Region");
  });

  it("says why the account could not be read, and reads it again", async () => {
    answer(fetchMock, { "GET /portal/account": refused("The server is having a moment.", "", 500) });
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    usePortalSessionStore().me = structuredClone(dana);
    wrapper = await mountPage();
    await flushPromises();
    expect(wrapper.get(".alert-danger").text()).toContain("The server is having a moment.");
    expect(wrapper.find("form").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/account": harbor });
    await wrapper.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(wrapper.find(".alert-danger").exists()).toBe(false);
    expect(field(wrapper, "pa-name").element.value).toBe("Harbor & Pine Dental");
  });
});

describe("the business's own fields", () => {
  const input = (w: VueWrapper, v: string) => w.get(`[data-field=${v}]`);
  const label = (w: VueWrapper, v: string): string => input(w, v).get(".form-label").text();

  it("asks for those the customer may change after Phone, and prints every one the portal shows in the box", async () => {
    const w = await open({ ...harbor, fields: shown });
    expect(w.findAll("[data-field]").map((e) => e.attributes("data-field"))).toEqual([
      "po_required",
      "po_contact",
      "sites",
    ]);
    expect(field(w, "pa-phone").element.closest(".col-sm-6")!.nextElementSibling!.getAttribute("data-field")).toBe(
      "po_required",
    );
    expect(input(w, "po_contact").classes()).toContain("col-sm-6");
    expect(input(w, "po_required").get("select").element.value).toBe("no");
    expect(label(w, "po_contact")).toBe("PO contact (optional)");
    expect(
      input(w, "sites")
        .findAll("input")
        .map((c) => (c.element as HTMLInputElement).checked),
    ).toEqual([false, true, false]);
    expect(box(w).slice(7)).toEqual([
      "PO required: No",
      "Sites: Bangor",
      "Account manager: Sam Ortiz",
      "Contract renews: Apr 11, 2027",
    ]);
    expect(foot(w).text()).toBe("No changes");
  });

  it("counts what is typed in them, shows it in the box, marks what their yes requires, and puts it back", async () => {
    const w = await open({ ...harbor, fields: shown });
    await input(w, "po_required").get("select").setValue("yes");
    expect(label(w, "po_contact")).toBe("PO contact *");
    expect(input(w, "po_contact").get("input").attributes("required")).toBeDefined();
    expect(foot(w).text()).toBe("1 change not saved yet");
    await input(w, "po_contact").get("input").setValue("   ");
    expect(foot(w).text()).toBe("1 change not saved yet");
    await input(w, "po_contact").get("input").setValue(" Ines   Duarte ");
    await input(w, "sites").findAll("input")[0]!.setValue(true);
    expect(foot(w).text()).toBe("3 changes not saved yet");
    expect(box(w).slice(7)).toEqual([
      "PO required: Yes",
      "PO contact: Ines Duarte",
      "Sites: Bangor, Portland",
      "Account manager: Sam Ortiz",
      "Contract renews: Apr 11, 2027",
    ]);
    // Ticked again in another order, the same choices are no change.
    await input(w, "sites").findAll("input")[1]!.setValue(false);
    await input(w, "sites").findAll("input")[1]!.setValue(true);
    expect(foot(w).text()).toBe("3 changes not saved yet");
    await input(w, "sites").findAll("input")[0]!.setValue(false);
    expect(foot(w).text()).toBe("2 changes not saved yet");

    await buttons(w)[0]!.trigger("click");
    expect(input(w, "po_required").get("select").element.value).toBe("no");
    expect(input(w, "po_contact").get<HTMLInputElement>("input").element.value).toBe("");
    expect(label(w, "po_contact")).toBe("PO contact (optional)");
    expect(foot(w).text()).toBe("No changes");
    expect(box(w).slice(7)).toEqual([
      "PO required: No",
      "Sites: Bangor",
      "Account manager: Sam Ortiz",
      "Contract renews: Apr 11, 2027",
    ]);
  });

  it("saves every one the customer may change with the card, and takes what the server kept", async () => {
    const savedAt = new Date(2026, 11, 9, 10, 32).toISOString();
    const kept = shown.map((f) =>
      f.var === "po_required" ? { ...f, value: "yes" } : f.var === "po_contact" ? { ...f, value: "Ines Duarte" } : f,
    );
    const w = await open(
      { ...harbor, fields: shown },
      { "PUT /portal/account/company": { ...harbor, fields: kept, updated_at: savedAt } },
    );
    await input(w, "po_required").get("select").setValue("yes");
    await input(w, "po_contact").get("input").setValue(" Ines Duarte");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/company")).toMatchObject({
      name: "Harbor & Pine Dental",
      fields: { po_required: "yes", po_contact: " Ines Duarte", sites: ["Bangor"] },
    });
    expect(toasts()).toEqual(["Saved. Invoices from now on show your changes, and Fjord Works has been told."]);
    expect(foot(w).text()).toBe("Saved today at 10:32 AM");
    expect(input(w, "po_contact").get<HTMLInputElement>("input").element.value).toBe("Ines Duarte");
    expect(box(w)).toContain("PO contact: Ines Duarte");
  });

  it("keeps what is typed while the card is saved, still to be saved, and takes the rest as kept", async () => {
    const late = held();
    const w = await open({ ...harbor, fields: shown }, { "PUT /portal/account/company": late.answer });
    await field(w, "pa-name").setValue(" Harbor &  Pine");
    await input(w, "po_contact").get("input").setValue("Ines ");
    await w.get("form").trigger("submit");
    await field(w, "pa-phone").setValue("(207) 555-0100");
    await input(w, "po_required").get("select").setValue("yes");
    await late.give({
      ...harbor,
      name: "Harbor & Pine",
      fields: shown.map((f) => (f.var === "po_contact" ? { ...f, value: "Ines" } : f)),
    });
    expect(["pa-name", "pa-phone"].map((id) => field(w, id).element.value)).toEqual([
      "Harbor & Pine",
      "(207) 555-0100",
    ]);
    expect(input(w, "po_contact").get<HTMLInputElement>("input").element.value).toBe("Ines");
    expect(input(w, "po_required").get<HTMLSelectElement>("select").element.value).toBe("yes");
    expect(foot(w).text()).toBe("2 changes not saved yet");
    await buttons(w)[0]!.trigger("click");
    expect(field(w, "pa-phone").element.value).toBe("(207) 555-0186");
    expect(foot(w).text()).toMatch(/^Saved today at /);
  });

  it("sends what holds nothing as nothing, and asks for what the answer says it may change", async () => {
    const answered = { ...harbor, fields: shown.filter((f) => f.var !== "po_contact") };
    const w = await open({ ...harbor, fields: shown }, { "PUT /portal/account/company": answered });
    await input(w, "sites").findAll("input")[1]!.setValue(false);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/company")).toMatchObject({
      fields: { po_required: "", po_contact: "", sites: [] },
    });
    expect(w.findAll("[data-field]").map((e) => e.attributes("data-field"))).toEqual(["po_required", "sites"]);
  });

  it("says the server's refusal of one under it, and of one it does not ask for above the card", async () => {
    let refusal = refused("PO contact is required: your PO required is yes.", "fields.po_contact");
    const w = await open({ ...harbor, fields: shown }, { "PUT /portal/account/company": () => refusal() });
    await input(w, "po_required").get("select").setValue("yes");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(input(w, "po_contact").get("input").classes()).toContain("is-invalid");
    expect(input(w, "po_contact").get(".invalid-feedback").text()).toBe(
      "PO contact is required: your PO required is yes.",
    );
    expect(w.find("form .alert-danger").exists()).toBe(false);

    refusal = refused("Account manager is not one of its choices.", "fields.account_manager");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.findAll(".invalid-feedback")).toHaveLength(0);
    expect(w.get("form .alert-danger").text()).toBe("Account manager is not one of its choices.");
  });

  it("keeps them off for staff viewing the portal as the contact sees it", async () => {
    const w = await open({ ...harbor, fields: shown });
    usePortalSessionStore().me = structuredClone(viewed);
    await flushPromises();
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(w.get("fieldset").findAll("[data-field]")).toHaveLength(3);
  });
});

describe("where invoices go", () => {
  it("lists each address, naming the person at it, and keeps the last one", async () => {
    const w = await open();
    expect(addresses(w)).toEqual(["office@harborpine.example"]);
    expect(w.get(".list-group-item .small").text()).toBe("Dana Whitlock, office manager");
    const remove = w.get(".list-group-item button");
    expect(remove.text()).toBe("Remove");
    expect(remove.attributes("aria-label")).toBe("Remove office@harborpine.example, and stop sending invoices there");
    expect(remove.attributes("disabled")).toBeDefined();
    const sub = w.findAll(".card")[1]!.get(".bc-sub");
    expect(sub.text()).toBe(
      "Every invoice goes to each address here. People sets what else each person gets, such as receipts and reminders.",
    );
    expect(sub.get("a").text()).toBe("People");
    expect(sub.get("a").attributes("href")).toBe("/people");
  });

  it("names each person by the title they have, and nobody at an address that is nobody's", async () => {
    const w = await open({
      ...harbor,
      send_to: [
        "office@harborpine.example",
        "jamie.cole@bookkeeping.example",
        "NORA@harborpine.example",
        "frontdesk@harborpine.example",
      ],
      whose: [
        { email: "office@harborpine.example", name: "Dana Whitlock", title: "" },
        { email: "jamie.cole@bookkeeping.example", name: "Jamie Cole", title: "Outside Bookkeeper" },
        { email: "nora@harborpine.example", name: "Dr. Nora Fields", title: "CFO" },
      ],
    });
    expect(w.findAll(".list-group-item").map((li) => li.find(".small").exists() && li.get(".small").text())).toEqual([
      "Dana Whitlock",
      "Jamie Cole, outside bookkeeper",
      "Dr. Nora Fields, CFO",
      false,
    ]);
  });

  it("adds an address, and takes one off", async () => {
    const two = { ...harbor, send_to: ["office@harborpine.example", "jamie+books@harborpine.example"] };
    const w = await open(harbor, {
      "POST /portal/account/addresses": two,
      "DELETE /portal/account/addresses/jamie%2Bbooks%40harborpine.example": harbor,
    });
    const input = w.get<HTMLInputElement>(".bc-add input");
    expect(input.attributes()).toMatchObject({ placeholder: "name@company.example", "aria-label": "Add an address" });
    await input.setValue(" jamie+books@harborpine.example ");
    await w.get(".bc-add").element.closest("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/account/addresses")).toEqual({ email: "jamie+books@harborpine.example" });
    expect(addresses(w)).toEqual(["office@harborpine.example", "jamie+books@harborpine.example"]);
    expect(w.findAll(".list-group-item")[1]!.find(".small").exists()).toBe(false);
    expect(input.element.value).toBe("");
    expect(toasts()).toEqual(["Invoices go to jamie+books@harborpine.example too from now on."]);

    const removes = w.findAll(".list-group-item button");
    expect(removes.every((b) => b.attributes("disabled") === undefined)).toBe(true);
    await removes[1]!.trigger("click");
    await flushPromises();
    expect(addresses(w)).toEqual(["office@harborpine.example"]);
    expect(toasts().at(-1)).toBe("Invoices no longer go to jamie+books@harborpine.example.");
    // The card's form is left as it was typed.
    expect(foot(w).text()).toBe("No changes");
  });

  it("says why an address was not added or taken off, beside it", async () => {
    const two = { ...harbor, send_to: ["office@harborpine.example", "ap@harborpine.example"] };
    const w = await open(two, {
      "POST /portal/account/addresses": refused("Your invoices go to ap@harborpine.example already.", "email"),
      "DELETE /portal/account/addresses/ap%40harborpine.example": refused(
        "Invoices go to one address at least, so the last one stays.",
        "",
        409,
      ),
    });
    await w.get(".bc-add input").setValue("ap@harborpine.example");
    await w.get(".bc-add").element.closest("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    expect(w.get(".bc-add input").classes()).toContain("is-invalid");
    expect(w.get(".bc-add + .invalid-feedback").text()).toBe("Your invoices go to ap@harborpine.example already.");
    expect(w.get<HTMLInputElement>(".bc-add input").element.value).toBe("ap@harborpine.example");

    await w.findAll(".list-group-item button")[1]!.trigger("click");
    await flushPromises();
    expect(w.find(".bc-add + .invalid-feedback").exists()).toBe(false);
    expect(w.get(".list-group + .alert-danger").text()).toBe(
      "Invoices go to one address at least, so the last one stays.",
    );
    expect(toasts()).toEqual([]);
  });

  it("makes one change at a time", async () => {
    let finish: (r: Response) => void = () => undefined;
    const two = { ...harbor, send_to: ["office@harborpine.example", "ap@harborpine.example"] };
    const w = await open(two, {
      "DELETE /portal/account/addresses/ap%40harborpine.example": () =>
        new Promise<Response>((done) => (finish = done)) as unknown as Response,
    });
    await w.findAll(".list-group-item button")[1]!.trigger("click");
    await w.get(".bc-add input").setValue("jo@harborpine.example");
    await w.get(".bc-add").element.closest("form")!.dispatchEvent(new Event("submit"));
    expect(w.get(".bc-add button").attributes("disabled")).toBeDefined();
    expect(asked(fetchMock)).toEqual([
      "GET /portal/account",
      "DELETE /portal/account/addresses/ap%40harborpine.example",
    ]);
    finish(json(harbor));
    await flushPromises();
    expect(addresses(w)).toEqual(["office@harborpine.example"]);
  });
});

describe("language and currency", () => {
  it("shows the language, and the business's one currency with why it is not chosen", async () => {
    const w = await open();
    const language = w.get<HTMLSelectElement>("#pa-language");
    expect(language.attributes("disabled")).toBeUndefined();
    expect(language.findAll("option").map((o) => [o.text(), o.attributes("lang")])).toEqual([
      ["English", "en"],
      ["Deutsch", "de"],
      ["Français", "fr"],
    ]);
    expect(language.element.value).toBe("en");
    expect(w.get("#pa-language-help").text()).toBe("Your documents, emails and this portal are written in it.");
    const currency = w.get<HTMLSelectElement>("#pa-currency");
    expect(currency.attributes("disabled")).toBeDefined();
    expect(currency.findAll("option").map((o) => o.text())).toEqual(["US dollar (USD)"]);
    expect(w.get("#pa-currency-help").text()).toBe("Fjord Works bills everyone in US dollars.");
  });

  it("says a card or a PayPal account in another currency still pays, each while the customer can pay with it", async () => {
    const offer = (ready: boolean, methods: string[]): PayOffer => ({
      ready,
      currency: "USD",
      invoices: [],
      methods,
      card_fee: { percent: 0, fixed: 0 },
      paypal_fee: { percent: 0, fixed: 0 },
      least: 0,
    });
    const cases: [PayOffer, string][] = [
      [
        offer(true, ["card", "bank_account", "paypal"]),
        "Fjord Works bills everyone in US dollars. A card or PayPal account in another currency still pays; your bank or PayPal converts it, at its own rate.",
      ],
      [
        offer(true, ["card", "bank_account"]),
        "Fjord Works bills everyone in US dollars. A card in another currency still pays; your bank converts it, at its own rate.",
      ],
      [
        offer(false, ["card", "paypal"]),
        "Fjord Works bills everyone in US dollars. A PayPal account in another currency still pays; PayPal converts it, at its own rate.",
      ],
      [offer(false, ["card"]), "Fjord Works bills everyone in US dollars."],
    ];
    for (const [pay, said] of cases) {
      usePortalAccountStore().offer = pay;
      const w = await open();
      expect(w.get("#pa-currency-help").text()).toBe(said);
      w.unmount();
      wrapper = null;
    }
  });

  it("says a currency it has no name for by its code, and no business by name before it has one", async () => {
    const w = await open({ ...harbor, currency: "XTS", currencies: ["XTS"] }, {}, "");
    expect(w.get("#pa-currency-help").text()).toBe("Everyone is billed in XTS.");
  });

  it("saves the language chosen, which the portal is then in, over what was chosen at the foot of its pages", async () => {
    const w = await open(harbor, { "PUT /portal/account/language": { ...harbor, language: "de" } });
    const reading = useLanguageStore();
    await reading.choose("fr");
    await w.get("#pa-language").setValue("de");
    await flushPromises();
    await reading.settled();
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/language")).toEqual({ language: "de" });
    expect(w.get<HTMLSelectElement>("#pa-language").element.value).toBe("de");
    expect(usePortalSessionStore().me!.customer.language).toBe("de");
    expect([reading.language, reading.chosen, localStorage.getItem(app.languageKey)]).toEqual(["de", "", null]);
    // Said in the language it is about.
    const chosen = i18n.global.t("portalAccount.languageChosen", { language: "Deutsch" }, { locale: "de" });
    expect(toasts()).toEqual([chosen]);
    expect(chosen).not.toBe("Your documents, emails and this portal are written in Deutsch from now on.");
  });

  it("puts the language back when the choice is refused, and says why under it", async () => {
    const w = await open(harbor, {
      "PUT /portal/account/language": refused("Fjord Works does not write in that language.", "language"),
    });
    const language = w.get<HTMLSelectElement>("#pa-language");
    await language.setValue("fr");
    await flushPromises();
    expect(language.element.value).toBe("en");
    expect(language.classes()).toContain("is-invalid");
    expect(w.get("#pa-language ~ .invalid-feedback").text()).toBe("Fjord Works does not write in that language.");
    expect(toasts()).toEqual([]);
  });

  it("chooses the currency from those offered, before the first invoice", async () => {
    const choosing = { ...harbor, choose: true, billed: false, currencies: ["USD", "CAD"] };
    const w = await open(choosing, { "PUT /portal/account/currency": { ...choosing, currency: "CAD" } });
    const currency = w.get<HTMLSelectElement>("#pa-currency");
    expect(currency.attributes("disabled")).toBeUndefined();
    expect(currency.findAll("option").map((o) => o.text())).toEqual(["US dollar (USD)", "Canadian dollar (CAD)"]);
    expect(w.get("#pa-currency-help").text()).toBe(
      "You are billed and pay in it, at prices Fjord Works sets in it; nothing is converted. Choose before your first invoice; after that it stays.",
    );
    await currency.setValue("CAD");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/account/currency")).toEqual({ currency: "CAD" });
    expect(currency.element.value).toBe("CAD");
    expect(toasts()).toEqual(["You are billed in Canadian dollar (CAD) from now on."]);
  });

  it("names the day the first invoice comes, once a subscription has it coming, as drawn", async () => {
    const choosing = { ...harbor, choose: true, billed: false, currencies: ["USD", "CAD"] };
    const cases: [string, string][] = [
      [
        "Fjord Works",
        "You are billed and pay in it, at prices Fjord Works sets in it; nothing is converted. Choose before your first invoice, on January 1, 2027; after that it stays.",
      ],
      [
        "",
        "You are billed and pay in it, at prices set in it; nothing is converted. Choose before your first invoice, on January 1, 2027; after that it stays.",
      ],
    ];
    for (const [name, help] of cases) {
      // The frame's subscriptions: the first invoice comes from the one whose next invoice comes first.
      usePortalAccountStore().billing = coming;
      const w = await open(choosing, {}, name);
      expect(w.get("#pa-currency-help").text()).toBe(help);
      w.unmount();
      wrapper = null;
    }
  });

  it("puts the currency back when the choice is refused", async () => {
    const choosing = { ...harbor, choose: true, billed: false, currencies: ["USD", "CAD"] };
    const w = await open(
      choosing,
      {
        "PUT /portal/account/currency": refused("Your invoices and payments are in USD, so it stays.", "", 409),
      },
      "",
    );
    expect(w.get("#pa-currency-help").text()).toBe(
      "You are billed and pay in it, at prices set in it; nothing is converted. Choose before your first invoice; after that it stays.",
    );
    const currency = w.get<HTMLSelectElement>("#pa-currency");
    await currency.setValue("CAD");
    await flushPromises();
    expect(currency.element.value).toBe("USD");
    expect(currency.classes()).toContain("is-invalid");
    expect(w.get("#pa-currency ~ .invalid-feedback").text()).toBe(
      "Your invoices and payments are in USD, so it stays.",
    );
  });

  it("keeps the currency once they have been billed or have paid, whatever is coming", async () => {
    usePortalAccountStore().billing = coming;
    const w = await open({ ...harbor, choose: true, billed: true, currencies: ["USD", "CAD"] });
    const currency = w.get<HTMLSelectElement>("#pa-currency");
    expect(currency.attributes("disabled")).toBeDefined();
    expect(currency.findAll("option").map((o) => o.text())).toEqual(["US dollar (USD)"]);
    expect(w.get("#pa-currency-help").text()).toBe("Your invoices and payments are in it, so it stays.");
  });

  it("keeps every control off for staff viewing the portal as the contact sees it", async () => {
    const w = await open();
    expect(w.get("fieldset").attributes("disabled")).toBeUndefined();
    usePortalSessionStore().me = structuredClone(viewed);
    await flushPromises();
    const all = w.get("fieldset");
    expect(all.attributes("disabled")).toBeDefined();
    expect(all.findAll("input, select, button").length).toBeGreaterThan(10);
    expect(field(w, "pa-name").element.value).toBe("Harbor & Pine Dental");
  });
});
