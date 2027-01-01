// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { depositSlip, drawn, poNumber } from "@/features/custom-fields/__tests__/fields";
import type { Account, Clash, Customer, ListedSubscription, Saving } from "@/features/customers/api";
import CustomerEditView from "@/features/customers/CustomerEditView.vue";
import CustomerTable from "@/features/customers/components/CustomerTable.vue";
import { autopayOff, bankKept, staffAutopay } from "@/features/payments/__tests__/payments";
import { LANGUAGES } from "@/i18n/languages";
import type { StaffAutopay } from "@/features/payments/api";
import type { Tax } from "@/features/taxes/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { firstStart, useBusinessStore, type Portal } from "@/stores/business";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { choices, harbor, harborAccount, harborListed, juniper } from "./customers";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "settings.read"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };

const HARBOR = "/admin/customers/harbor-pine-dental";
// Their autopay, off unless a test says otherwise.
const AUTOPAY = "GET /admin/payments/autopay/harbor-pine-dental";
// Where they stand, for the side card's balance: Harbor owes, and Juniper owes nothing.
const ACCOUNT = `GET ${HARBOR}/account`;
const nothingOwed = { ...harborAccount, owed: [], late: [], open: [], next_due: "", overdue: 0 };
const business = { name: "Harbor & Pine", email: "", phone: "", version: "" };
const answers = (more: Answers = {}): Answers => ({
  "GET /admin/customers/choices": choices,
  "GET /admin/business": business,
  [`GET ${HARBOR}`]: harbor,
  "POST /admin/customers/checks": { clashes: [] },
  "GET /admin/taxes/place": { by: "location", rates: [], none: "no_place", bad_number: false },
  [AUTOPAY]: autopayOff(),
  "GET /admin/payments/autopay/juniper-ridge-veterinary": autopayOff(),
  [ACCOUNT]: harborAccount,
  "GET /admin/customers/juniper-ridge-veterinary/account": nothingOwed,
  "GET /admin/custom-fields": { items: [] },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, me: Staff = admin, more: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  useBusinessStore().init("/admin/business");
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/new", name: "admin-customer-new", component: CustomerEditView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: CustomerEditView },
      { path: "/customers/:slug/people", name: "admin-customer-people", component: Blank },
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  // Shown as the frame shows it: a new customer's form, and each customer's, is a page of its own.
  wrapper = mount(PageView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// field is the control a label names.
function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = wrapper!.findAll("label").find(
    (l) =>
      l
        .text()
        .replace(/\s*\*$/, "")
        .replace(/\s*\(optional\)$/, "") === label,
  );
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return wrapper!.find(`#${CSS.escape(found.attributes("for")!)}`);
}
// under is what is said under a field, in its column of the form: its refusal, else its help.
const under = (label: string): string =>
  field(label).element.closest("[class^=col]")!.querySelector(".invalid-feedback, .form-text")?.textContent?.trim() ??
  "";
const save = () => wrapper!.find(".bc-head button[type=submit]");
const options = (label: string) =>
  field(label)
    .findAll("option")
    .map((o) => o.text());
// The help under the reminders switch, which says when reminders go.
const remindersHelp = () => wrapper!.get(`[id="${field("Send payment reminders").attributes("aria-describedby")}"]`);

describe("the form for a new customer", () => {
  it("starts with the business's terms, currency and language, and the browser's country", async () => {
    await open("/customers/new");
    expect(wrapper!.find("h1").text()).toBe("New customer");
    expect(wrapper!.find(".bc-sub").text()).toBe("Name and email are all it needs; the rest can come later.");
    expect(useTitleStore().own).toBe("New customer");
    expect(useTitleStore().crumb).toBe("");
    expect(useTitleStore().trail).toEqual([]);
    expect(wrapper!.find(".bc-head a").attributes("href")).toBe("/customers");
    expect(save().text()).toBe("Save customer");
    expect(save().attributes("disabled")).toBeUndefined();
    expect(field("Payment terms").element.value).toBe("15");
    expect(options("Payment terms")).toEqual(["Due on receipt", "Net 7", "Net 15", "Net 30", "Net 45", "Net 60"]);
    expect(field("Currency").element.disabled).toBe(true);
    expect(options("Currency")).toEqual(["US dollar (USD)"]);
    expect(under("Currency")).toBe("Harbor & Pine bills everyone in US dollars, as Settings › General has it.");
    expect(wrapper!.find(".form-text a").attributes("href")).toBe("/settings/general");
    expect(field("Language").element.value).toBe("en");
    expect(field("Country").element.value).toBe("US");
    expect(options("Country")).toEqual(["Not given", "Canada", "United Kingdom", "United States"]);
    expect(field("State").attributes("list")).toBeDefined();
    expect(wrapper!.findAll("datalist option").map((o) => o.attributes("value"))).toEqual(["ME", "NH", "VT"]);
    expect(wrapper!.find("label[for='" + field("ZIP code").attributes("id") + "']").text()).toBe("ZIP code");
    expect(wrapper!.find(".col-xl-4 h2").text()).toBe("When you save");
    expect(wrapper!.find(".col-xl-4").text()).toContain("The customer is added, with nothing billed yet.");
    expect(under("Email")).toBe("The contact's address: sign-in links and notices go here.");
    expect(field("Send invoices to").attributes("placeholder")).toBe("The email above, or others");
  });

  it("adds the customer, and goes to their page saying so", async () => {
    const router = await open("/customers/new", admin, { "POST /admin/customers": () => json(harbor, 201) });
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Contact").setValue("Dana Whitfield");
    await field("Email").setValue("billing@harborpine.example");
    await field("Send invoices to").setValue("dana@harborpine.example");
    await field("Send invoices to").trigger("keydown", { key: "Enter" });
    expect(field("Send invoices to").attributes("placeholder")).toBe("Add a recipient");
    await field("Phone").setValue("(207) 555-0186");
    await field("Tax ID").setValue("47-2918360");
    await field("Address").setValue("88 Commercial Street");
    await field("Address line 2").setValue("Suite 2");
    await field("City").setValue("Portland");
    await field("State").setValue("ME");
    await field("ZIP code").setValue("04101");
    await field("Payment terms").setValue("30");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers")).toEqual({
      name: "Harbor & Pine Dental",
      contact: "Dana Whitfield",
      email: "billing@harborpine.example",
      send_to: ["dana@harborpine.example"],
      phone: "(207) 555-0186",
      tax_id: "47-2918360",
      address_line1: "88 Commercial Street",
      address_line2: "Suite 2",
      city: "Portland",
      region: "ME",
      postcode: "04101",
      country: "US",
      terms_days: 30,
      language: "en",
      tax_exempt: false,
      exemption_certificate: "",
      exemption_expires: "",
      exemption_copy: 0,
      reminders: true,
      late_fees: true,
      fees: true,
      invite: true,
      fields: {},
    });
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Added Harbor & Pine Dental."]);
  });

  it("offers every language the business does by its own name, starting with the one for new customers", async () => {
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": { ...choices, languages: Object.keys(LANGUAGES), language: "de" },
      "POST /admin/customers": () => json(harbor, 201),
    });
    expect(options("Language")).toEqual(Object.values(LANGUAGES));
    expect(field("Language").element.value).toBe("de");
    await field("Company name").setValue("Maple Leaf Cafe");
    await field("Email").setValue("hello@mapleleaf.example");
    await field("Language").setValue("zh-CN");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, "POST /admin/customers") as { language: string }).language).toBe("zh-CN");
  });

  it("lets staff choose the currency when customers choose, and sends it", async () => {
    await open("/customers/new", staff, {
      "GET /admin/customers/choices": { ...choices, choose: true, currencies: ["USD", "CAD", "EUR"] },
      "POST /admin/customers": () => json(harbor, 201),
    });
    expect(field("Currency").element.disabled).toBe(false);
    expect(options("Currency")).toEqual(["US dollar (USD)", "Canadian dollar (CAD)", "Euro (EUR)"]);
    expect(under("Currency")).toBe(
      "Their invoices, quotes and payments are in it. The customer can choose another in the portal until their first invoice or payment; nothing is converted.",
    );
    await field("Company name").setValue("Maple Leaf Cafe");
    await field("Email").setValue("hello@mapleleaf.example");
    await field("Currency").setValue("CAD");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, "POST /admin/customers") as { currency: string }).currency).toBe("CAD");
  });

  it("names Settings › General without a link for a role that cannot open it, and no business while it has no name", async () => {
    await open("/customers/new", staff, { "GET /admin/business": { ...business, name: "" } });
    expect(under("Currency")).toBe("Everyone is billed in US dollars, as Settings › General has it.");
    expect(wrapper!.find(".form-text a").exists()).toBe(false);
  });

  it("says when reminders go, as Settings › Late fees sets them, and can leave the customer out of them", async () => {
    await open("/customers/new", admin, { "POST /admin/customers": () => json(harbor, 201) });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Reminders")!;
    expect(card.get(".bc-sub").text()).toBe("They follow the settings, and can be turned off for this customer alone.");
    // While Settings › Late fees adds none, there are none to turn off.
    expect(card.findAll("input[role=switch]")).toHaveLength(1);
    expect(field("Send payment reminders").element.checked).toBe(true);
    expect(remindersHelp().text()).toBe(
      "Before the due date, and 3, 7 and 14 days after it, as Settings › Late fees sets them.",
    );
    expect(remindersHelp().get("a").attributes("href")).toBe("/settings/late-fees");
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Email").setValue("billing@harborpine.example");
    await field("Send payment reminders").setValue(false);
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers")).toMatchObject({ reminders: false });
  });

  it.each([
    [
      "before the due date alone",
      { before: true, after: [] },
      "Before the due date, as Settings › Late fees sets them.",
    ],
    [
      "before it, and a day after it",
      { before: true, after: [1] },
      "Before the due date, and 1 day after it, as Settings › Late fees sets them.",
    ],
    [
      "one day after it alone",
      { before: false, after: [5] },
      "5 days after the due date, as Settings › Late fees sets them.",
    ],
    [
      "the day after it alone",
      { before: false, after: [1] },
      "1 day after the due date, as Settings › Late fees sets them.",
    ],
    [
      "days after it alone",
      { before: false, after: [7, 30] },
      "7 and 30 days after the due date, as Settings › Late fees sets them.",
    ],
    ["none at all", { before: false, after: [] }, "None go at the moment: Settings › Late fees has them turned off."],
  ])("says when reminders go with %s", async (_, reminders, words) => {
    await open("/customers/new", admin, { "GET /admin/customers/choices": { ...choices, reminders } });
    expect(remindersHelp().text()).toBe(words);
  });

  // Settings › Late fees adding them as the drawing has it: 1.5% a month, at least $25.00, from 14 days after the due
  // date, at most 3 times.
  const rule = { percent: 1.5, smallest: 2500, after: 14, every: 30, most: 3 };
  const lateFeesHelp = () => wrapper!.get(`[id="${field("Add late fees").attributes("aria-describedby")}"]`);

  it("says the late fee's rule while Settings › Late fees adds them, and can leave the customer out of them, as the drawing has it", async () => {
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": { ...choices, late_fee: rule },
      "POST /admin/customers": () => json(harbor, 201),
    });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Reminders and late fees")!;
    expect(card.get(".bc-sub").text()).toBe(
      "Both follow the settings. Either can be turned off for this customer alone.",
    );
    expect(card.findAll("label").map((l) => l.text())).toEqual(["Send payment reminders", "Add late fees"]);
    expect(field("Add late fees").element.checked).toBe(true);
    expect(field("Add late fees").attributes("role")).toBe("switch");
    expect(lateFeesHelp().text()).toBe(
      "1.5% a month, at least $25.00, from 14 days after the due date, at most 3 times, as Settings › Late fees sets them.",
    );
    expect(lateFeesHelp().get("a").attributes("href")).toBe("/settings/late-fees");
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Email").setValue("billing@harborpine.example");
    await field("Add late fees").setValue(false);
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers")).toMatchObject({ reminders: true, late_fees: false });
  });

  it("says the late fee's rule in the currency chosen, once, and without a link for a role that cannot open the settings", async () => {
    await open("/customers/new", staff, {
      "GET /admin/customers/choices": {
        ...choices,
        choose: true,
        currencies: ["USD", "CAD"],
        late_fee: { ...rule, after: 1, most: 1 },
      },
    });
    await field("Currency").setValue("CAD");
    expect(lateFeesHelp().text()).toBe(
      "1.5%, at least CA$25.00, from 1 day after the due date, once, as Settings › Late fees sets them.",
    );
    expect(lateFeesHelp().find("a").exists()).toBe(false);
  });

  // Settings › Payments adding the drawing's fees: 3% by card and 3.5% with PayPal.
  const fees = { card_fee: { percent: 3, fixed: 0 }, paypal_fee: { percent: 3.5, fixed: 0 } };
  const drawnFees = "Add the processing fee when they pay online: 3% by card, 3.5% by PayPal";

  it("offers to waive the processing fees Settings › Payments adds, in Billing as the drawing has it, and sends the waiver", async () => {
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": { ...choices, ...fees },
      "POST /admin/customers": () => json(harbor, 201),
    });
    const fee = field(drawnFees);
    expect(fee.element.checked).toBe(true);
    expect(fee.attributes("role")).toBe("switch");
    expect(wrapper!.get(`[id="${fee.attributes("aria-describedby")}"]`).text()).toBe(
      "Turn off to waive it for this customer. A bank payment never has one.",
    );
    const billing = fee.element.closest(".card")!;
    expect(billing.querySelector(".card-header h2")!.textContent).toBe("Billing");
    // After the sales tax, and before autopay, as drawn.
    const rows = [...billing.querySelectorAll(".card-body > .row > [class^=col]")];
    const at = rows.findIndex((r) => r.contains(fee.element));
    expect(rows[at - 1]!.textContent).toContain("Sales tax");
    expect(rows[at + 1]!.textContent).toContain("Autopay");
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Email").setValue("billing@harborpine.example");
    await fee.setValue(false);
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers")).toMatchObject({ fees: false });
  });

  it("says each fee in its own terms, a fixed part in the currency chosen, and either fee alone", async () => {
    await open("/customers/new", staff, {
      "GET /admin/customers/choices": {
        ...choices,
        choose: true,
        currencies: ["USD", "CAD"],
        card_fee: { percent: 2.9, fixed: 30 },
        paypal_fee: null,
      },
    });
    await field("Currency").setValue("CAD");
    expect(field("Add the processing fee when they pay online: 2.9% + CA$0.30 by card").element.checked).toBe(true);
    wrapper!.unmount();
    await open("/customers/new", staff, {
      "GET /admin/customers/choices": { ...choices, card_fee: null, paypal_fee: { percent: 3.49, fixed: 49 } },
    });
    expect(field("Add the processing fee when they pay online: 3.49% + $0.49 by PayPal").element.checked).toBe(true);
  });

  it("invites the contact to the portal when saved, naming them once typed, unless the switch is turned off", async () => {
    await open("/customers/new", admin, { "POST /admin/customers": () => json(harbor, 201) });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    const invite = () => card.get("input[role=switch]");
    expect((invite().element as HTMLInputElement).checked).toBe(true);
    expect(card.get("label").text()).toBe("Invite the contact to the portal when saved");
    expect(card.get(`[id="${invite().attributes("aria-describedby")}"]`).text()).toBe(
      "Emails a link to sign in. They see their invoices, quotes and payments, and can save a card and turn on autopay. A password is optional.",
    );
    await field("Contact").setValue(" Dana Whitfield ");
    expect(card.get("label").text()).toBe("Invite Dana Whitfield to the portal when saved");
    expect(wrapper!.findAll(".col-xl-4 li").map((li) => li.text())).toEqual([
      "The customer is added, with nothing billed yet.",
      "With the invite on, the contact is emailed a link to sign in.",
      "Bill them with a quote, an invoice or a subscription, from their page.",
    ]);
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Email").setValue("billing@harborpine.example");
    await invite().setValue(false);
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers")).toMatchObject({ invite: false });
  });

  it("starts the invite as Settings › Customer portal has it, and says nothing of a password while it takes none", async () => {
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": { ...choices, invite: false },
      "GET /admin/business": { ...business, portal: { ...firstStart, passwords: false } },
    });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    expect((card.get("input[role=switch]").element as HTMLInputElement).checked).toBe(false);
    expect(card.get(".form-text").text()).toBe(
      "Emails a link to sign in. They see their invoices, quotes and payments, and can save a card and turn on autopay.",
    );
  });

  it("says the contact can save only the ways they can, and turn on autopay only while it charges one", async () => {
    const said = "Emails a link to sign in. They see their invoices, quotes and payments";
    const cases: { name: string; portal?: Partial<Portal>; saving?: Saving; want: string }[] = [
      {
        name: "every way, as drawn",
        want: `${said}, and can save a card and turn on autopay. A password is optional.`,
      },
      {
        name: "and no passwords",
        portal: { passwords: false },
        want: `${said}, and can save a card and turn on autopay.`,
      },
      {
        name: "nothing that can be saved",
        saving: { ways: [], autopay: [] },
        want: `${said}. A password is optional.`,
      },
      {
        name: "saving turned off",
        portal: { save_methods: false },
        want: `${said}. A password is optional.`,
      },
      {
        name: "autopay turned off",
        portal: { autopay: false },
        want: `${said}, and can save a card. A password is optional.`,
      },
      {
        name: "autopay turned off, and no passwords",
        portal: { autopay: false, passwords: false },
        want: `${said}, and can save a card.`,
      },
      {
        name: "no cards",
        saving: { ways: ["paypal", "bank_account"], autopay: ["paypal", "bank_account"] },
        want: `${said}, and can save a bank account or a PayPal account and turn on autopay. A password is optional.`,
      },
      {
        name: "no cards, autopay charging PayPal alone",
        saving: { ways: ["paypal", "bank_account"], autopay: ["paypal"] },
        want: `${said}, and can save a PayPal account and turn on autopay. A password is optional.`,
      },
      {
        name: "a bank account autopay does not charge",
        saving: { ways: ["bank_account"], autopay: [] },
        want: `${said}, and can save a bank account. A password is optional.`,
      },
    ];
    for (const c of cases) {
      await open("/customers/new", admin, {
        "GET /admin/customers/choices": { ...choices, saving: { USD: c.saving ?? choices.saving.USD! } },
        "GET /admin/business": { ...business, portal: { ...firstStart, ...c.portal } },
      });
      // The business is asked once a page; each case is another day's answer.
      await useBusinessStore().refresh();
      await flushPromises();
      const card = wrapper!.findAll(".card").find((x) => x.find(".card-header h2").text() === "Customer portal")!;
      expect(card.get(".form-text").text(), c.name).toBe(c.want);
      wrapper!.unmount();
    }
  });

  it("says what can be saved in the currency chosen", async () => {
    // A business that takes PayPal and bank accounts but no cards: in forints, PayPal is not offered, and a bank account
    // pays only US dollars.
    await open("/customers/new", staff, {
      "GET /admin/customers/choices": {
        ...choices,
        choose: true,
        currencies: ["USD", "HUF"],
        saving: {
          USD: { ways: ["paypal", "bank_account"], autopay: ["paypal", "bank_account"] },
          HUF: { ways: [], autopay: [] },
        },
      },
      "GET /admin/business": { ...business, portal: firstStart },
    });
    await useBusinessStore().refresh();
    await flushPromises();
    const help = () =>
      wrapper!
        .findAll(".card")
        .find((x) => x.find(".card-header h2").text() === "Customer portal")!
        .get(".form-text")
        .text();
    expect(help()).toBe(
      "Emails a link to sign in. They see their invoices, quotes and payments, and can save a bank account or a PayPal account and turn on autopay. A password is optional.",
    );
    await field("Currency").setValue("HUF");
    expect(help()).toBe(
      "Emails a link to sign in. They see their invoices, quotes and payments. A password is optional.",
    );
  });

  it("names Settings › Late fees without a link for a role that cannot open it", async () => {
    await open("/customers/new", staff);
    expect(remindersHelp().text()).toBe(
      "Before the due date, and 3, 7 and 14 days after it, as Settings › Late fees sets them.",
    );
    expect(remindersHelp().find("a").exists()).toBe(false);
  });

  it("asks for a state or region and a postcode outside the United States", async () => {
    await open("/customers/new");
    await field("Country").setValue("GB");
    expect(field("State or region").attributes("list")).toBeUndefined();
    expect(field("Postcode").exists()).toBe(true);
    expect(wrapper!.find("datalist").exists()).toBe(false);
  });

  it("asks for a province in Canada, and offers each by its code", async () => {
    await open("/customers/new");
    await field("Country").setValue("CA");
    expect(field("Province").attributes("list")).toBe(wrapper!.get("datalist").attributes("id"));
    expect(wrapper!.findAll("datalist option").map((x) => x.attributes("value"))).toEqual(["ON", "QC"]);
    expect(field("Postcode").exists()).toBe(true);
  });

  it("leaves the country unset when the browser's is not one an address can be in", async () => {
    vi.stubGlobal("navigator", { ...navigator, language: "xx" });
    await open("/customers/new");
    expect(field("Country").element.value).toBe("");
  });

  it("says under each field what the server refused in it", async () => {
    let refusal = { error: "", code: "validation", details: {} as Record<string, unknown> };
    await open("/customers/new", admin, { "POST /admin/customers": () => json(refusal, 422) });
    const cases: [string, string, string][] = [
      ["email", "Email", '"dana@" is not an email address.'],
      ["send_to", "Send invoices to", '"front@" is not an email address.'],
      ["name", "Company name", "A customer needs a name."],
      ["contact", "Contact", "That is too long: 200 characters at most."],
      ["phone", "Phone", "That is too long: 64 characters at most."],
      ["tax_id", "Tax ID", "That is not text."],
      ["address_line1", "Address", "That is too long: 200 characters at most."],
      ["address_line2", "Address line 2", "That is too long: 200 characters at most."],
      ["city", "City", "That is too long: 100 characters at most."],
      ["region", "State", "That is too long: 100 characters at most."],
      ["postcode", "ZIP code", "That is too long: 20 characters at most."],
      ["country", "Country", 'There is no country "ZZ".'],
      ["terms_days", "Payment terms", "Terms are from 0 days (due on receipt) to 365."],
      ["currency", "Currency", "Every customer is billed in USD, as Settings › General has it."],
      ["language", "Language", 'BillCycle does not write in "tlh".'],
    ];
    for (const [name, label, message] of cases) {
      refusal = { error: message, code: "validation", details: { field: name } };
      await wrapper!.find("form").trigger("submit");
      await flushPromises();
      expect(under(label), name).toBe(message);
      // The recipients' box is the chips' frame, not the input typed in.
      const marked = name === "send_to" ? wrapper!.find(".bc-admin-to") : field(label);
      expect(marked.classes(), name).toContain("is-invalid");
    }
    refusal = { error: "Another customer was saved at the same moment. Save again.", code: "conflict", details: {} };
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper!.find(".alert-danger").text()).toBe("Another customer was saved at the same moment. Save again.");
  });

  it("says over the form who already has the name or the email when a save clashes, and waits for a change", async () => {
    const clashes: Clash[] = [
      {
        field: "name",
        slug: "harbor-pine-dental",
        name: "Harbor & Pine Dental",
        added_by: "Sam Ortiz",
        added_at: "2026-11-02T14:00:00Z",
      },
      {
        field: "email",
        slug: "harbor-pine-dental",
        name: "Harbor & Pine Dental",
        added_by: "Sam Ortiz",
        added_at: "2026-11-02T14:00:00Z",
      },
    ];
    await open("/customers/new", admin, {
      "POST /admin/customers": () =>
        json({ error: "A customer has this name.", code: "conflict", details: { field: "name", clashes } }, 409),
    });
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper!.find(".alert-warning b").text()).toBe("Harbor & Pine Dental is already a customer.");
    expect(wrapper!.find(".alert-warning").text()).toContain("with the same name and email.");
    expect(under("Company name")).toBe("A customer has this name.");
    expect(under("Email")).toBe("Used by Harbor & Pine Dental.");
    expect(save().attributes("disabled")).toBeDefined();
  });

  it("checks the name and the email as they are typed", async () => {
    await open("/customers/new", admin, {
      "POST /admin/customers/checks": {
        clashes: [
          {
            field: "email",
            slug: "harbor-pine-dental",
            name: "Harbor & Pine Dental",
            added_by: "Sam Ortiz",
            added_at: "2026-11-02T14:00:00Z",
          },
        ],
      },
    });
    vi.useFakeTimers();
    await field("Email").setValue("billing@harborpine.example");
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/customers/checks")).toEqual({ name: "", email: "billing@harborpine.example" });
    expect(wrapper!.find(".alert-warning").text()).toContain("with the same email.");
    expect(under("Email")).toBe("Used by Harbor & Pine Dental.");
    expect(field("Company name").classes()).not.toContain("is-invalid");
    expect(save().attributes("disabled")).toBeDefined();
  });

  it("says when what the form offers could not be read, and draws no form", async () => {
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(save().attributes("disabled")).toBeDefined();
  });
});

describe("the form for a customer being changed", () => {
  it("is filled in with the customer, under them in the bar", async () => {
    await open("/customers/harbor-pine-dental/edit");
    expect(wrapper!.find("h1").text()).toBe("Edit Harbor & Pine Dental");
    expect(wrapper!.find(".bc-sub").text()).toBe("Customer since Dec 2026");
    const titles = useTitleStore();
    expect(titles.own).toBe("Edit Harbor & Pine Dental");
    expect(titles.crumb).toBe("Edit");
    expect(titles.trail).toEqual([
      { words: "Harbor & Pine Dental", to: { name: "admin-customer", params: { slug: "harbor-pine-dental" } } },
    ]);
    expect(wrapper!.find(".bc-head a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(save().text()).toBe("Save changes");
    expect(field("Company name").element.value).toBe("Harbor & Pine Dental");
    expect(field("Email").element.value).toBe("billing@harborpine.example");
    expect(wrapper!.findAll(".bc-admin-to .badge").map((b) => b.text())).toEqual([
      "billing@harborpine.example",
      "dana@harborpine.example",
    ]);
    expect(field("Address line 2").element.value).toBe("Suite 2");
    expect(field("State").element.value).toBe("ME");
    expect(field("Payment terms").element.value).toBe("15");
    const side = wrapper!.find(".col-xl-4");
    expect(side.find("h2").text()).toBe("Harbor & Pine Dental");
    expect(side.findAll(".bc-row-line").map((r) => r.text())).toEqual([
      "Balance$3,607.50",
      "AutopayOff",
      "Customer sinceDec 2026",
    ]);
    expect(side.find("p.small").text()).toBe(
      "Archiving keeps their invoices and payments, takes them off the lists, and ends their subscriptions. It can be undone.",
    );
    expect(side.find("button").text()).toBe("Archive customer");
  });

  it("shows no recipients for invoices that go to the email alone, so that they follow it", async () => {
    await open("/customers/juniper-ridge-veterinary/edit", admin, {
      "GET /admin/customers/juniper-ridge-veterinary": { ...juniper, terms_days: 10 },
      "PUT /admin/customers/juniper-ridge-veterinary": juniper,
    });
    expect(wrapper!.findAll(".bc-admin-to .badge")).toHaveLength(0);
    expect(field("Send invoices to").attributes("placeholder")).toBe("The email above, or others");
    expect(options("Payment terms")).toEqual([
      "Due on receipt",
      "Net 7",
      "Net 10",
      "Net 15",
      "Net 30",
      "Net 45",
      "Net 60",
    ]);
    expect(field("Country").element.value).toBe("");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    const body = sent(fetchMock, "PUT /admin/customers/juniper-ridge-veterinary") as Record<string, unknown>;
    expect(body.send_to).toEqual([]);
    expect(body.terms_days).toBe(10);
    expect("currency" in body).toBe(false);
  });

  it("shows a customer's currency as it is once invoices or payments fix it, saying which, as the drawing has it", async () => {
    const chosen = { ...choices, choose: true, currencies: ["USD", "CAD"] };
    await open("/customers/harbor-pine-dental/edit", staff, {
      "GET /admin/customers/choices": chosen,
      [`GET ${HARBOR}`]: { ...harbor, fixed: "invoices" },
    });
    expect(field("Currency").element.disabled).toBe(true);
    expect(field("Currency").element.value).toBe("USD");
    expect(under("Currency")).toBe("Fixed: Harbor & Pine Dental has invoices in it. Nothing is ever converted.");

    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/edit", staff, {
      "GET /admin/customers/choices": chosen,
      [`GET ${HARBOR}`]: { ...harbor, fixed: "payments" },
    });
    expect(field("Currency").element.disabled).toBe(true);
    expect(under("Currency")).toBe("Fixed: Harbor & Pine Dental has payments in it. Nothing is ever converted.");

    // Until then it is staff's to choose.
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/edit", staff, {
      "GET /admin/customers/choices": chosen,
      [`GET ${HARBOR}`]: harbor,
    });
    expect(field("Currency").element.disabled).toBe(false);
  });

  it("greys out the email once it is held, for a role that gives no sign-ins, saying whose it is to change", async () => {
    const held = { [`GET ${HARBOR}`]: { ...harbor, contact_held: true }, [`PUT ${HARBOR}`]: harbor };
    await open("/customers/harbor-pine-dental/edit", staff, held);
    expect(field("Email").element.disabled).toBe(true);
    expect(under("Email")).toBe(
      "Only Admins and Billing can change it now: whoever has the new address could sign in as an account owner.",
    );
    expect(field("Email").attributes("aria-describedby")).toBeDefined();
    // The rest of the form is theirs, and sends the email as it is.
    await field("Phone").setValue("(207) 555-0100");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({
      email: "billing@harborpine.example",
      phone: "(207) 555-0100",
    });

    for (const [me, contact_held] of [
      [{ ...staff, permissions: [...staff.permissions, "customers.sign_ins"] }, true],
      [staff, false],
      [staff, undefined],
    ] as [Staff, boolean | undefined][]) {
      wrapper!.unmount();
      await open("/customers/harbor-pine-dental/edit", me, { [`GET ${HARBOR}`]: { ...harbor, contact_held } });
      expect(field("Email").element.disabled).toBe(false);
      expect(under("Email")).toBe("The contact's address: sign-in links and notices go here.");
    }
  });

  it("offers a customer's own currency and language even when the settings no longer do", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: { ...harbor, currency: "CAD", language: "fr" },
    });
    expect(options("Currency")).toEqual(["Canadian dollar (CAD)", "US dollar (USD)"]);
    expect(field("Currency").element.value).toBe("CAD");
    expect(options("Language")).toEqual(["English", "Français"]);
    expect(field("Language").element.value).toBe("fr");
  });

  it("saves the changes, and goes back to the customer saying so", async () => {
    const router = await open("/customers/harbor-pine-dental/edit", admin, {
      [`PUT ${HARBOR}`]: { ...harbor, contact: "Riley Chen" },
    });
    await field("Contact").setValue("Riley Chen");
    // Save is in the page's head, outside the form it sends.
    await save().trigger("click");
    await flushPromises();
    expect((sent(fetchMock, `PUT ${HARBOR}`) as { contact: string }).contact).toBe("Riley Chen");
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Saved Harbor & Pine Dental."]);
  });

  it("is filled in left out of reminders when they are, and keeps them out", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, { [`GET ${HARBOR}`]: { ...harbor, reminders: false } });
    expect(field("Send payment reminders").element.checked).toBe(false);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ reminders: false });
  });

  it("is filled in left out of late fees when they are, and puts them back under the rule", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/customers/choices": {
        ...choices,
        late_fee: { percent: 1.5, smallest: 2500, after: 14, every: 30, most: 3 },
      },
      [`GET ${HARBOR}`]: { ...harbor, late_fees: false },
    });
    expect(field("Add late fees").element.checked).toBe(false);
    expect(field("Send payment reminders").element.checked).toBe(true);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ late_fees: false });
    await field("Add late fees").setValue(true);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ late_fees: true });
  });

  it("keeps a customer out of late fees while Settings › Late fees adds none", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, { [`GET ${HARBOR}`]: { ...harbor, late_fees: false } });
    expect(() => field("Add late fees")).toThrow();
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ late_fees: false });
  });

  it("is filled in with the processing fees waived when they are, and puts them back", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/customers/choices": {
        ...choices,
        card_fee: { percent: 3, fixed: 0 },
        paypal_fee: { percent: 3.5, fixed: 0 },
      },
      [`GET ${HARBOR}`]: { ...harbor, fees: false },
    });
    const fee = () => field("Add the processing fee when they pay online: 3% by card, 3.5% by PayPal");
    expect(fee().element.checked).toBe(false);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ fees: false });
    await fee().setValue(true);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ fees: true });
  });

  it("keeps a customer's processing fees waived while Settings › Payments adds none, with no switch to show", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, { [`GET ${HARBOR}`]: { ...harbor, fees: false } });
    expect(wrapper!.text()).not.toContain("processing fee");
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ fees: false });
  });

  it("puts a customer left out of reminders back in them", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, { [`GET ${HARBOR}`]: { ...harbor, reminders: false } });
    await field("Send payment reminders").setValue(true);
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${HARBOR}`)).toMatchObject({ reminders: true });
  });

  it("archives the customer, and goes to their page saying how to bring them back", async () => {
    const router = await open("/customers/harbor-pine-dental/edit", admin, {
      [`PUT ${HARBOR}/archive`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    await wrapper!.find(".col-xl-4 button").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
    expect(useToastsStore().items.map((t) => [t.message, t.detail])).toEqual([
      ["Harbor & Pine Dental is archived.", "It can be brought back from its page."],
    ]);
  });

  it("brings an archived customer back from the side, and says when that failed", async () => {
    let restore = (): Response => json({ error: "You may not do that.", code: "forbidden" }, 403);
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
      [`DELETE ${HARBOR}/archive`]: () => restore(),
    });
    const side = () => wrapper!.find(".col-xl-4");
    expect(side().text()).toContain("Archived on Dec 7. Bringing them back puts them on the lists again.");
    await side().find("button").trigger("click");
    await flushPromises();
    expect(side().find(".alert-danger").text()).toBe("You may not do that.");
    restore = () => json(harbor);
    await side().find("button").trigger("click");
    await flushPromises();
    expect(side().find("button").text()).toBe("Archive customer");
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Harbor & Pine Dental is back on the lists."]);
  });

  it("says who signs in to the portal, how, and how far they have come, and sends them a sign-in link", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`POST ${HARBOR}/sign-in-links`]: { ...harbor, contact: "Riley Chen" },
    });
    const card = () => wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    expect(card().find("input[role=switch]").exists()).toBe(false);
    expect(card().get(".bc-av").text()).toBe("DW");
    expect(card().get(".fw-semibold").text()).toBe("Dana Whitfield");
    expect(card().get(".small").text()).toBe(
      "billing@harborpine.example · signs in with an emailed link · last visit Dec 4",
    );
    // Under them, as drawn, the way to everybody else who signs in.
    const others = card().get("p.small");
    expect(others.text()).toBe("Who else signs in, and what each gets, is on the People tab.");
    expect(others.get("a").attributes("href")).toBe("/customers/harbor-pine-dental/people");
    await field("Company name").setValue("Harbor & Pine Dental Group");
    await card().get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${HARBOR}/sign-in-links`);
    expect(asked(fetchMock)).not.toContain(`PUT ${HARBOR}`);
    expect(useToastsStore().items.map((t) => t.message)).toEqual([
      "A sign-in link is on its way to billing@harborpine.example. It works once, within 15 minutes.",
    ]);
    // The customer is as the server now has them, and what was typed is kept.
    expect(card().get(".fw-semibold").text()).toBe("Riley Chen");
    expect(field("Company name").element.value).toBe("Harbor & Pine Dental Group");
  });

  it.each([
    [
      "invited and not signed in yet, with a password, whoever else has visited",
      {
        portal: {
          standing: "visited" as const,
          at: "2026-12-12T15:00:00Z",
          contact: { standing: "invited" as const, at: "2026-12-08T15:00:00Z", password: true },
          people: 2,
          signers: 2,
        },
      },
      "Dana Whitfield",
      "billing@harborpine.example · signs in with a password or an emailed link · invited Dec 8, not signed in yet",
    ],
    [
      "never invited, with no contact named",
      {
        contact: "",
        portal: {
          standing: "never" as const,
          at: null,
          contact: { standing: "never" as const, at: null, password: false },
          people: 0,
          signers: 0,
        },
      },
      "billing@harborpine.example",
      "signs in with an emailed link · not invited yet",
    ],
  ])("says a contact %s", async (_, change, who, line) => {
    await open("/customers/harbor-pine-dental/edit", admin, { [`GET ${HARBOR}`]: { ...harbor, ...change } });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    expect(card.get(".fw-semibold").text()).toBe(who);
    expect(card.get(".small").text()).toBe(line);
  });

  it("says a contact with a password signs in with a link while the business takes no passwords", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: {
        ...harbor,
        portal: {
          standing: "invited" as const,
          at: "2026-12-08T15:00:00Z",
          contact: { standing: "invited" as const, at: "2026-12-08T15:00:00Z", password: true },
          people: 1,
          signers: 1,
        },
      },
      "GET /admin/business": { ...business, portal: { ...firstStart, passwords: false } },
    });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    expect(card.get(".small").text()).toBe(
      "billing@harborpine.example · signs in with an emailed link · invited Dec 8, not signed in yet",
    );
  });

  it("says why a sign-in link could not be sent, and offers none to an archived customer", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`POST ${HARBOR}/sign-in-links`]: () =>
        json(
          {
            error:
              "3 sign-in links have gone to billing@harborpine.example in the last 15 minutes. Wait a few minutes before sending another.",
            code: "rate_limited",
          },
          429,
        ),
    });
    const card = () => wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    await card().get("button").trigger("click");
    await flushPromises();
    expect(card().get(".alert-danger").text()).toBe(
      "3 sign-in links have gone to billing@harborpine.example in the last 15 minutes. Wait a few minutes before sending another.",
    );
    expect(useToastsStore().items).toEqual([]);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(card().find("button").exists()).toBe(false);
  });

  it("says whose contact a sign-in link went to once the page has been left", async () => {
    const late = held();
    const router = await open("/customers/harbor-pine-dental/edit", admin, {
      [`POST ${HARBOR}/sign-in-links`]: late.answer,
    });
    const card = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === "Customer portal")!;
    await card.get("button").trigger("click");
    await router.push("/nowhere");
    await late.give(harbor);
    expect(notices()).toEqual([
      "Harbor & Pine Dental A sign-in link is on its way to billing@harborpine.example. It works once, within 15 minutes.",
    ]);
  });

  it("is the not-found page, at the address asked for, for a customer nobody has", async () => {
    const router = await open("/customers/nobody/edit", admin, {
      "GET /admin/customers/nobody": () => json({ error: "There is no customer nobody.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/customers/nobody/edit");
  });

  it("says when the customer could not be read", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
  });

  it("starts again for a new customer when New › Customer is followed from the form", async () => {
    const router = await open("/customers/harbor-pine-dental/edit");
    await field("Company name").setValue("Harbor & Pine Dental Group");
    await router.push("/customers/new");
    await flushPromises();
    expect(wrapper!.find("h1").text()).toBe("New customer");
    expect(field("Company name").element.value).toBe("");
    expect(wrapper!.findAll(".bc-admin-to .badge")).toHaveLength(0);
    await router.push("/customers/harbor-pine-dental/edit");
    await flushPromises();
    expect(field("Company name").element.value).toBe("Harbor & Pine Dental");
  });
});

describe("what is typed while the form is being saved", () => {
  const EDIT = "/customers/harbor-pine-dental/edit";
  const PUT = `PUT ${HARBOR}`;
  const at = (router: Router) => router.currentRoute.value.fullPath;

  it("stays on the form, still to be saved, with the rest as the server keeps it", async () => {
    const first = held();
    const router = await open(EDIT, admin, { [PUT]: first.answer });
    await field("Company name").setValue(" Harbor  Dental ");
    await save().trigger("click");
    await field("Phone").setValue("555 0199");
    await first.give({ ...harbor, name: "Harbor Dental", phone: "555 0100" });
    expect(at(router)).toBe(EDIT);
    expect(field("Company name").element.value).toBe("Harbor Dental");
    expect(field("Phone").element.value).toBe("555 0199");
    expect(wrapper!.get("h1").text()).toContain("Harbor Dental");
    expect(notices()).toEqual(["Saved Harbor Dental. What you changed since is not saved yet."]);

    answer(fetchMock, answers({ [PUT]: { ...harbor, name: "Harbor Dental", phone: "555 0199" } }));
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, PUT)).toMatchObject({ name: "Harbor Dental", phone: "555 0199" });
    expect(at(router)).toBe("/customers/harbor-pine-dental");
    expect(notices()).toEqual([
      "Saved Harbor Dental. What you changed since is not saved yet.",
      "Saved Harbor Dental.",
    ]);
  });

  it("keeps a customer just added on their own form, so that they are not added twice", async () => {
    const adding = held();
    const router = await open("/customers/new", admin, { "POST /admin/customers": adding.answer });
    await field("Company name").setValue(harbor.name);
    await field("Email").setValue(harbor.email);
    await save().trigger("click");
    await field("Phone").setValue("555 0199");
    expect(asked(fetchMock)).not.toContain(ACCOUNT);
    await adding.give(json({ ...harbor, phone: "" }, 201));
    expect(at(router)).toBe(EDIT);
    expect(field("Phone").element.value).toBe("555 0199");
    expect(wrapper!.get("h1").text()).toContain(harbor.name);
    expect(notices()).toEqual([`Added ${harbor.name}. What you changed since is not saved yet.`]);
    expect(asked(fetchMock)).toEqual(expect.arrayContaining([ACCOUNT, AUTOPAY]));

    answer(fetchMock, answers({ [PUT]: harbor }));
    await save().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, PUT)).toMatchObject({ name: harbor.name, phone: "555 0199" });
    expect(asked(fetchMock).filter((a) => a === "POST /admin/customers")).toHaveLength(1);
    expect(at(router)).toBe("/customers/harbor-pine-dental");
  });

  it("asks what a new address pays, and leaves the one just saved as it was read", async () => {
    const PLACE = "GET /admin/taxes/place";
    const placed = () => asked(fetchMock).filter((a) => a.startsWith(PLACE)).length;
    const tax: Tax = { by: "location", rates: [], none: "no_rate", bad_number: false };
    for (const [label, more] of [
      ["Phone", 0],
      ["City", 1],
    ] as const) {
      const saving = held();
      await open(EDIT, admin, { [PUT]: saving.answer, [`GET ${HARBOR}`]: { ...harbor, tax } });
      const before = placed();
      await save().trigger("click");
      await field(label).setValue("Bangor");
      await saving.give({ ...harbor, tax });
      expect(placed() - before).toBe(more);
      wrapper!.unmount();
      wrapper = null;
      fetchMock.mockClear();
    }
  });
});

describe("the form's sales tax", () => {
  const group = () => wrapper!.get("[role=radiogroup]");
  // said is what each choice says: its label, then the line under it.
  const said = () =>
    group()
      .findAll(".form-check")
      .map((c) => [c.get("label").text(), c.get(".form-text").text()]);
  const radios = () => group().findAll<HTMLInputElement>("input[type=radio]");
  const places = () => asked(fetchMock).filter((a) => a.startsWith("GET /admin/taxes/place"));
  const vermont: Tax = {
    by: "location",
    rates: [
      { kind: "state", region: "VT", town: "", name: "", rate: "6" },
      { kind: "local", region: "VT", town: "Burlington", name: "", rate: "1" },
    ],
    none: "",
    bad_number: false,
  };
  const exempt: Customer = {
    ...harbor,
    tax_exempt: true,
    exemption_certificate: "E-2291-0417",
    exemption_expires: "2027-06-30",
    tax: { by: "location", rates: [], none: "exempt", bad_number: false },
  };
  const PORTLAND = "GET /admin/taxes/place?country=US&region=ME&city=Portland&tax_id=";
  const COPIES = "POST /admin/customers/exemption-copies";
  // A scan of their certificate, as the server answers once it is uploaded.
  const scannedCopy = { id: 41, name: "ST-5 Harbor.pdf", content_type: "application/pdf", bytes: 4 };
  const copyInput = () => wrapper!.get<HTMLInputElement>('input[type="file"]');
  // chooseCopy picks file in the copy's input, as the browser's chooser does.
  async function chooseCopy(file: File): Promise<void> {
    Object.defineProperty(copyInput().element, "files", { value: [file], configurable: true });
    await copyInput().trigger("change");
    await flushPromises();
  }

  it("says what a new customer's address pays as it is typed, a moment after", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    await open("/customers/new", admin, {
      "GET /admin/taxes/place?country=US&region=vt&city=Burlington&tax_id=": vermont,
    });
    expect(group().attributes("aria-labelledby")).toBe(
      wrapper!
        .findAll(".form-label")
        .find((l) => l.text() === "Sales tax")!
        .attributes("id"),
    );
    expect(said()).toEqual([
      [
        "From the customer’s address",
        "Worked out from the address once it is filled in, as Settings › Taxes sets the rates.",
      ],
      ["Exempt", "Asks for the exemption certificate, which is kept with the customer."],
    ]);
    expect(radios().map((r) => r.element.checked)).toEqual([true, false]);
    expect(under("Address")).toBe("Its state and town set the sales tax.");
    await field("State").setValue("vt");
    await field("City").setValue("Burlington");
    expect(places()).toEqual(["GET /admin/taxes/place?country=US&region=&city=&tax_id="]);
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(places()).toEqual([
      "GET /admin/taxes/place?country=US&region=&city=&tax_id=",
      "GET /admin/taxes/place?country=US&region=vt&city=Burlington&tax_id=",
    ]);
    expect(said()[0]).toEqual([
      "From the customer’s address: Vermont sales tax 6% + Burlington local tax 1%",
      "The rates of Burlington, VT, on taxable products, as Settings › Taxes sets them.",
    ]);
    expect(group().get("b").text()).toBe("Vermont sales tax 6% + Burlington local tax 1%");
    expect(group().get(".form-text a").attributes("href")).toBe("/settings/taxes");
    // The same address is not asked again.
    await field("City").setValue("Burlington ");
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(places()).toHaveLength(2);
  });

  it("names the state alone with no town typed, and says why an address pays none", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    await open("/customers/new", admin, {
      "GET /admin/taxes/place?country=US&region=Vermont&city=&tax_id=": {
        ...vermont,
        rates: vermont.rates.slice(0, 1),
      },
      "GET /admin/taxes/place?country=US&region=NY&city=Albany&tax_id=": {
        by: "location",
        rates: [],
        none: "not_registered",
        bad_number: false,
      },
    });
    await field("State").setValue("Vermont");
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(said()[0]).toEqual([
      "From the customer’s address: Vermont sales tax 6%",
      "The rates of Vermont, on taxable products, as Settings › Taxes sets them.",
    ]);
    await field("State").setValue("NY");
    await field("City").setValue("Albany");
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(said()[0]).toEqual([
      "From the customer’s address: None: not registered in New York",
      "Worked out from the address, as Settings › Taxes sets the rates.",
    ]);
  });

  it("says the business's rate when tax is one rate everywhere, and names Settings › Taxes without a link for staff", async () => {
    await open("/customers/new", staff, {
      "GET /admin/taxes/place": {
        by: "one_rate",
        rates: [{ kind: "rate", region: "", town: "", name: "Sales tax", rate: "6" }],
        none: "",
        bad_number: false,
      },
    });
    expect(said()[0]).toEqual([
      "The business’s rate: Sales tax 6%",
      "Every customer’s taxable products take it, as Settings › Taxes sets it.",
    ]);
    expect(group().find(".form-text a").exists()).toBe(false);
  });

  it("keeps saying how tax is worked out when the server does not answer, and asks again", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    let fails = true;
    await open("/customers/new", admin, {
      "GET /admin/taxes/place": () => (fails ? json({ error: "The database is not answering." }, 503) : json(vermont)),
    });
    expect(said()[0]![0]).toBe("From the customer’s address");
    fails = false;
    await field("City").setValue("Burlington");
    await field("City").setValue("");
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(places()).toHaveLength(2);
    expect(said()[0]![0]).toBe("From the customer’s address: Vermont sales tax 6% + Burlington local tax 1%");
  });

  it("keeps no answer to an address since changed", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    let late: (r: Response) => void = () => undefined;
    await open("/customers/new", admin, {
      "GET /admin/taxes/place?country=US&region=VT&city=Stowe&tax_id=": () =>
        new Promise<Response>((r) => (late = r)) as never,
      "GET /admin/taxes/place?country=US&region=VT&city=Burlington&tax_id=": vermont,
    });
    await field("State").setValue("VT");
    await field("City").setValue("Stowe");
    vi.advanceTimersByTime(300);
    await flushPromises();
    await field("City").setValue("Burlington");
    vi.advanceTimersByTime(300);
    await flushPromises();
    late(json({ by: "location", rates: [], none: "no_tax", bad_number: false }));
    await flushPromises();
    expect(said()[0]![0]).toBe("From the customer’s address: Vermont sales tax 6% + Burlington local tax 1%");
  });

  it("asks again as a Tax ID is typed outside the United States, by which a business may pay none", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const at = (id: string) => `GET /admin/taxes/place?country=FR&region=&city=&tax_id=${id}`;
    const vat = { kind: "place" as const, region: "FR", town: "", name: "VAT", rate: "20" };
    await open("/customers/new", admin, {
      "GET /admin/customers/choices": { ...choices, countries: ["FR", "US"] },
      [at("")]: { by: "location", rates: [vat], none: "", bad_number: false },
      [at("12345678901")]: { by: "location", rates: [vat], none: "", bad_number: true },
      [at("FR12345678901")]: {
        by: "location",
        rates: [{ ...vat, kind: "reverse", rate: "0" }],
        none: "",
        bad_number: false,
      },
    });
    const wait = async () => {
      vi.advanceTimersByTime(300);
      await flushPromises();
    };
    // A state's sales tax does not turn on it, so nothing is asked again.
    await field("Tax ID").setValue("47-2918360");
    await wait();
    expect(places()).toHaveLength(1);
    await field("Tax ID").setValue("");
    await field("Country").setValue("FR");
    expect(under("Address")).toBe("Its country and region set the tax.");
    await wait();
    expect(said()[0]![0]).toBe("From the customer’s address: VAT 20%");
    expect(field("Tax ID").attributes("aria-describedby")).toBeUndefined();

    await field("Tax ID").setValue(" 12345678901 ");
    await wait();
    expect(under("Tax ID")).toBe("Not a VAT number of France, so VAT is charged.");
    expect(wrapper!.get(`[id="${field("Tax ID").attributes("aria-describedby")}"]`).text()).toBe(under("Tax ID"));
    expect(said()[0]![0]).toBe("From the customer’s address: VAT 20%");

    await field("Tax ID").setValue("FR12345678901");
    await wait();
    expect(under("Tax ID")).toBe("");
    expect(said()[0]).toEqual([
      "From the customer’s address: VAT reverse charge",
      "They account for it themselves, by their Tax ID, as Settings › Taxes says.",
    ]);
  });

  it("says what an exempt customer's address pays, and asks for their certificate", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: exempt,
      [PORTLAND]: harbor.tax,
      [`PUT ${HARBOR}`]: exempt,
    });
    expect(places()).toEqual([PORTLAND]);
    expect(said()).toEqual([
      [
        "From the customer’s address: Maine sales tax 5.5%",
        "The rates of Portland, ME, on taxable products, as Settings › Taxes sets them.",
      ],
      ["Exempt", "Asks for the exemption certificate, which is kept with the customer."],
    ]);
    expect(radios().map((r) => r.element.checked)).toEqual([false, true]);
    expect(
      wrapper!
        .findAll("label")
        .find((l) => l.text().startsWith("Certificate number"))!
        .text(),
    ).toBe("Certificate number *");
    expect(field("Certificate number").element.value).toBe("E-2291-0417");
    expect(field("Certificate number").attributes("placeholder")).toBe("As the certificate gives it");
    expect(field("Expires").element.value).toBe("2027-06-30");
    expect(field("Expires").attributes("type")).toBe("date");
    expect(under("Expires")).toBe("The last day it holds. Left empty, it does not run out.");
    await field("Certificate number").setValue("E-2291-0418");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    const body = sent(fetchMock, `PUT ${HARBOR}`) as Record<string, unknown>;
    expect([body.tax_exempt, body.exemption_certificate, body.exemption_expires]).toEqual([
      true,
      "E-2291-0418",
      "2027-06-30",
    ]);
  });

  it("asks for the certificate only as far as Settings › Taxes asks, and hides it once the customer pays tax", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/customers/choices": { ...choices, ask_certificate: false },
      [`GET ${HARBOR}`]: exempt,
      [PORTLAND]: harbor.tax,
    });
    expect(said()[1]).toEqual(["Exempt", "Charged no tax on any line, wherever they are."]);
    expect(
      wrapper!
        .findAll("label")
        .find((l) => l.text().startsWith("Certificate number"))!
        .text(),
    ).toBe("Certificate number (optional)");
    await radios()[0]!.setValue(true);
    expect(wrapper!.findAll("label").some((l) => l.text().startsWith("Certificate number"))).toBe(false);
    await radios()[1]!.setValue(true);
    expect(field("Certificate number").element.value).toBe("E-2291-0417");
  });

  it("attaches a copy of the certificate, and saves the customer naming it", async () => {
    let release: (r: Response) => void = () => {};
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: exempt,
      [PORTLAND]: harbor.tax,
      [COPIES]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
      [`PUT ${HARBOR}`]: exempt,
    });
    const box = () => wrapper!.get(".bc-upload");
    expect(wrapper!.get(`[id="${copyInput().attributes("aria-labelledby")}"]`).text()).toBe(
      "Copy of the certificate (optional)",
    );
    expect(box().classes()).toContain("py-2");
    expect(box().text()).toBe("Attach a PDF or a picture of it");
    expect(copyInput().attributes("accept")).toBe("application/pdf,image/png,image/jpeg,.pdf,.png,.jpg,.jpeg");
    await chooseCopy(new File(["%PDF"], "ST-5 Harbor.pdf", { type: "application/pdf" }));
    // While it uploads, the box says so, and Save waits for it.
    expect(box().text()).toBe("Uploading…");
    expect(save().attributes("disabled")).toBeDefined();
    release(json(scannedCopy, 201));
    await flushPromises();
    const [, init] = fetchMock.mock.calls.find(([input]) => String(input).endsWith("/exemption-copies"))!;
    expect(((init!.body as FormData).get("file") as File).name).toBe("ST-5 Harbor.pdf");
    expect(box().text()).toBe("ST-5 Harbor.pdf");
    expect(box().find(".bi-paperclip").exists()).toBe(true);
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, `PUT ${HARBOR}`) as Record<string, unknown>).exemption_copy).toBe(41);
  });

  it("names the copy on file, keeps it, and says why another was refused", async () => {
    const wrong = "A copy of the certificate must be a PDF, or a PNG or JPEG picture.";
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: { ...exempt, exemption_copy: scannedCopy },
      [PORTLAND]: harbor.tax,
      [COPIES]: () => json({ error: wrong, code: "validation_failed", details: { field: "file" } }, 422),
      [`PUT ${HARBOR}`]: exempt,
    });
    expect(wrapper!.get(".bc-upload").text()).toBe("ST-5 Harbor.pdf");
    const click = vi.spyOn(copyInput().element, "click");
    await wrapper!.get('[data-test="copy"]').trigger("click");
    expect(click).toHaveBeenCalledTimes(1);
    await chooseCopy(new File(["<html>"], "st-5.html", { type: "text/html" }));
    expect(wrapper!.get(".bc-upload ~ .invalid-feedback").text()).toBe(wrong);
    expect(copyInput().attributes("aria-describedby")).toBe(
      wrapper!.get(".bc-upload ~ .invalid-feedback").attributes("id"),
    );
    expect(wrapper!.get(".bc-upload").text()).toBe("ST-5 Harbor.pdf");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, `PUT ${HARBOR}`) as Record<string, unknown>).exemption_copy).toBe(41);
  });

  it("says under the certificate's fields what the server refused in them", async () => {
    let refusal = { error: "", code: "validation", details: {} as Record<string, unknown> };
    await open("/customers/harbor-pine-dental/edit", admin, {
      [`GET ${HARBOR}`]: exempt,
      [PORTLAND]: harbor.tax,
      [`PUT ${HARBOR}`]: () => json(refusal, 422),
    });
    const cases: [string, string, string][] = [
      ["exemption_certificate", "Certificate number", "An exempt customer needs their certificate's number."],
      ["exemption_expires", "Expires", '"2027-02-30" is not a date.'],
    ];
    for (const [name, label, message] of cases) {
      refusal = { error: message, code: "validation", details: { field: name } };
      await wrapper!.find("form").trigger("submit");
      await flushPromises();
      expect(under(label), name).toBe(message);
      expect(field(label).classes(), name).toContain("is-invalid");
    }
    refusal = { error: "That is not a choice.", code: "validation", details: { field: "tax_exempt" } };
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(group().element.parentElement!.querySelector(".invalid-feedback")!.textContent!.trim()).toBe(
      "That is not a choice.",
    );
  });
});

describe("the form's autopay", () => {
  // A member of Billing who changes customers and charges saved methods, and so turns autopay off.
  const charger: Staff = { ...admin, role: "billing", permissions: [...admin.permissions, "payments.charge"] };
  const EDIT = "/customers/harbor-pine-dental/edit";
  const TITLE = "Turn autopay off for Harbor & Pine Dental?";
  // Billing's Autopay, and the side card's lines.
  const section = () =>
    new DOMWrapper(wrapper!.findAll("div.form-label").find((l) => l.text() === "Autopay")!.element.parentElement!);
  const box = () => section().get("[data-test=autopay]");
  const lines = () => wrapper!.findAll(".col-xl-4 .bc-row-line").map((r) => r.text());
  const dialog = () =>
    new DOMWrapper(
      [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
        (m) => m.querySelector(".modal-title")?.textContent === TITLE,
      )!,
    );
  async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
    await new Promise<void>((resolve) => dialog().element.addEventListener(event, () => resolve(), { once: true }));
    await flushPromises();
  }

  it("says a new customer's is off until they turn it on, or staff with a support code, without asking", async () => {
    await open("/customers/new");
    expect(section().get("p").text()).toBe(
      "Off until the customer turns it on in the portal, with a card or bank account they save there, or until " +
        "staff turn it on with a support code the customer reads back.",
    );
    expect(asked(fetchMock).filter((a) => a.includes("/admin/payments/autopay"))).toEqual([]);
    expect(lines()).toEqual([]);
  });

  it("shows it on, as the drawing has it, with Turn off for a role that may charge saved methods", async () => {
    await open(EDIT, charger, { [AUTOPAY]: staffAutopay() });
    expect(box().get(".bc-brand").text()).toBe("VISA");
    expect(box().get(".fw-semibold").text()).toBe("On · Visa ••4242");
    expect(box().get(".small.text-body-secondary").text()).toBe(
      "Dana Whitlock turned it on in the portal. It charges on the issue date, Dana's choice. Staff can turn it off; " +
        "turning it back on takes the customer.",
    );
    expect(box().get("button").text()).toBe("Turn off");
    expect(section().find("p").exists()).toBe(false);
    expect(lines()).toEqual(["Balance$3,607.50", "AutopayVisa ••4242", "Customer sinceDec 2026"]);
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, admin, { [AUTOPAY]: staffAutopay() });
    expect(box().find("button").exists()).toBe(false);
    wrapper!.unmount();

    // While Settings let staff turn it on with a support code, the form says that turns it back on too.
    wrapper = null;
    await open(EDIT, charger, { [AUTOPAY]: staffAutopay({ codes: true }) });
    expect(box().get(".small.text-body-secondary").text()).toBe(
      "Dana Whitlock turned it on in the portal. It charges on the issue date, Dana's choice. Staff can turn it off; " +
        "turning it back on takes the customer, or a support code they read back.",
    );
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, charger, { [AUTOPAY]: autopayOff({ codes: true }) });
    expect(section().get("p").text()).toBe(
      "Off until the customer turns it on in the portal, with a card or bank account they save there, or until " +
        "staff turn it on with a support code the customer reads back.",
    );

    // While they can save a PayPal account for it, it is named too, as drawn.
    const ways: StaffAutopay["kinds"] = ["card", "bank_account", "paypal"];
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, charger, { [AUTOPAY]: autopayOff({ codes: true, kinds: ways }) });
    expect(section().get("p").text()).toBe(
      "Off until the customer turns it on in the portal, with a card, bank account or PayPal account they save " +
        "there, or until staff turn it on with a support code the customer reads back.",
    );
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, charger, { [AUTOPAY]: autopayOff({ kinds: ways }) });
    expect(section().get("p").text()).toBe(
      "Off until the customer turns it on in the portal, with a card, bank account or PayPal account they save there.",
    );
  });

  it("says how it was turned on and the day it charges, or that it is paused", async () => {
    const JUNIPER = "/admin/customers/juniper-ridge-veterinary";
    const cases: [string, string, Answers, string, string, string][] = [
      [
        "a bank account, by a support code, on a day fixed",
        EDIT,
        {
          [AUTOPAY]: staffAutopay({
            method: bankKept,
            charge_on: "due",
            fixed: true,
            agreement: { how: "support_code", agreed_by: "Dana Whitlock", agreed_at: "2026-12-01T15:05:00Z" },
          }),
        },
        "On · Ledyard Bank ••3307",
        "Dana Whitlock turned it on with a support code. It charges on the due date, as Settings › Autopay fixes it. " +
          "Staff can turn it off; turning it back on takes the customer.",
        "AutopayLedyard Bank ••3307",
      ],
      [
        "no agreement to name who",
        EDIT,
        { [AUTOPAY]: staffAutopay({ agreement: null }) },
        "On · Visa ••4242",
        "Dana Whitfield turned it on in the portal. It charges on the issue date, Dana's choice. Staff can turn it " +
          "off; turning it back on takes the customer.",
        "AutopayVisa ••4242",
      ],
      [
        "nor a contact",
        "/customers/juniper-ridge-veterinary/edit",
        {
          [`GET ${JUNIPER}`]: juniper,
          "GET /admin/payments/autopay/juniper-ridge-veterinary": staffAutopay({ agreement: null }),
        },
        "On · Visa ••4242",
        "Juniper Ridge Veterinary turned it on in the portal. It charges on the issue date, Juniper Ridge " +
          "Veterinary's choice. Staff can turn it off; turning it back on takes the customer.",
        "AutopayVisa ••4242",
      ],
      [
        "paused",
        EDIT,
        { [AUTOPAY]: staffAutopay({ status: "paused", method: null }) },
        "Paused · waiting for another method",
        "The method it charged is gone, so it waits for Dana to choose another in the portal. Staff " +
          "can turn it off.",
        "AutopayPaused",
      ],
      [
        "paused by a decline",
        EDIT,
        { [AUTOPAY]: staffAutopay({ status: "paused", method: null, gave_up: "INV-2026-0434" }) },
        "Paused · waiting for another method",
        "The last try at INV-2026-0434 was declined, so it waits for Dana to choose another method in the portal. " +
          "Staff can turn it off.",
        "AutopayPaused",
      ],
      [
        "paused by Settings",
        EDIT,
        { [AUTOPAY]: staffAutopay({ status: "paused", method: null, left_out: "paypal" }) },
        "Paused · waiting for another method",
        "Settings › Payments doesn't let autopay charge PayPal accounts, so it waits for Dana to choose another " +
          "method in the portal. Staff can turn it off.",
        "AutopayPaused",
      ],
    ];
    for (const [name, at, more, head, body, line] of cases) {
      await open(at, charger, more);
      const paused = name.startsWith("paused");
      expect(box().get(".fw-semibold").text(), name).toBe(head);
      expect(box().get(".small.text-body-secondary").text(), name).toBe(body);
      expect(lines()[1], name).toBe(line);
      expect(box().find(".bc-brand").exists(), name).toBe(!paused);
      expect(box().find(".bi-pause-circle").exists(), name).toBe(paused);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("turns it off after asking, and keeps what was typed", async () => {
    await open(EDIT, charger, { [AUTOPAY]: staffAutopay(), [`DELETE ${AUTOPAY.slice(4)}`]: autopayOff() });
    await field("Company name").setValue("Harbor & Pine Family Dental");
    const shown = once("shown.bs.modal");
    await box().get("button").trigger("click");
    await shown;
    expect(dialog().get(".modal-body p").text()).toBe(
      "Nothing is charged by itself from now on: each invoice is emailed to pay. Nobody is emailed that it is off, " +
        "and the saved Visa ••4242 stays. Turning it back on takes Dana, in the portal.",
    );
    const hidden = once("hidden.bs.modal");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(asked(fetchMock)).toContain(`DELETE ${AUTOPAY.slice(4)}`);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Autopay is off for Harbor & Pine Dental."]);
    expect(section().find("[data-test=autopay]").exists()).toBe(false);
    expect(section().get("p").text()).toBe(
      "Off until the customer turns it on in the portal, with a card or bank account they save there.",
    );
    expect(lines()[1]).toBe("AutopayOff");
    expect(field("Company name").element.value).toBe("Harbor & Pine Family Dental");
  });

  it("says nothing of it while it is read, and says when it could not be", async () => {
    await open(EDIT, charger, { [AUTOPAY]: () => new Promise<Response>(() => {}) as unknown as Response });
    expect(section().text()).toBe("Autopay");
    expect(lines()).toEqual(["Balance$3,607.50", "Customer sinceDec 2026"]);
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, charger, { [AUTOPAY]: () => json({ error: "Something went wrong.", code: "internal" }, 500) });
    expect(section().get(".alert-danger").text()).toBe("Something went wrong.");
    expect(lines()).toEqual(["Balance$3,607.50", "Customer sinceDec 2026"]);
  });
});

describe("the side card's balance", () => {
  const EDIT = "/customers/harbor-pine-dental/edit";
  const balance = () => wrapper!.find(".col-xl-4 [data-test=side-balance]");
  const amounts = () =>
    balance()
      .findAll(".bc-money")
      .map((m) => m.text());

  it("says what they owe first, the same figure their page shows, as drawn", async () => {
    await open(EDIT);
    expect(balance().get(".text-body-secondary").text()).toBe("Balance");
    expect(amounts()).toEqual(["$3,607.50"]);
    expect(asked(fetchMock)).toContain(ACCOUNT);
  });

  it("says nothing owed in their own currency, and what they owe in each other one after a plus", async () => {
    const cases: [string, Account, string[], string][] = [
      ["nothing owed", { ...nothingOwed, currency: "EUR" }, ["€0.00"], "€0.00"],
      [
        "owed in three currencies, their own first",
        {
          ...harborAccount,
          owed: [
            { currency: "USD", total: 360750 },
            { currency: "EUR", total: 12000 },
            { currency: "GBP", total: 5 },
          ],
        },
        ["$3,607.50", "€120.00", "£0.05"],
        "$3,607.50 + €120.00 + £0.05",
      ],
    ];
    for (const [name, account, want, said] of cases) {
      await open(EDIT, admin, { [ACCOUNT]: account });
      expect(amounts(), name).toEqual(want);
      expect(balance().get(".text-end").text(), name).toBe(said);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says nothing of it while it is read, and says where it would be when it could not be", async () => {
    await open(EDIT, admin, { [ACCOUNT]: () => new Promise<Response>(() => {}) as unknown as Response });
    expect(balance().exists()).toBe(false);
    expect(wrapper!.find(".col-xl-4 .alert-danger").exists()).toBe(false);
    expect(field("Company name").element.value).toBe("Harbor & Pine Dental");
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, admin, { [ACCOUNT]: () => json({ error: "Something went wrong.", code: "internal" }, 500) });
    expect(balance().exists()).toBe(false);
    const said = wrapper!.get(".col-xl-4 .card-body > .alert-danger:first-child");
    expect(said.text()).toBe("Something went wrong.");
    expect(wrapper!.findAll(".col-xl-4 .bc-row-line").map((r) => r.text())).toEqual([
      "AutopayOff",
      "Customer sinceDec 2026",
    ]);
    expect(field("Company name").element.value).toBe("Harbor & Pine Dental");
  });

  it("reads none for a new customer", async () => {
    await open("/customers/new");
    expect(asked(fetchMock).filter((a) => a.endsWith("/account"))).toEqual([]);
  });
});

describe("the side card's subscription", () => {
  const EDIT = "/customers/harbor-pine-dental/edit";
  const line = () => wrapper!.find(".col-xl-4 [data-test=side-subscription]");
  const lines = () => wrapper!.findAll(".col-xl-4 .bc-row-line").map((r) => r.text());
  // care is the drawing's: billing as usual, alone, every month.
  const care: ListedSubscription = {
    id: 1,
    name: "Managed IT & website care",
    status: "active",
    currency: "USD",
    amount: 95000,
    every_count: 1,
    every_unit: "months",
    on_day: 1,
    starts_on: "2024-09-01",
    paused_until: null,
    cancelled: null,
    ended_on: null,
    more: 0,
  };

  it("says theirs between the balance and autopay as drawn, with nothing under one billing as usual alone", async () => {
    await open(EDIT, admin, { [ACCOUNT]: { ...harborAccount, subscription: care } });
    expect(lines()).toEqual([
      "Balance$3,607.50",
      "Subscription$950.00 a month",
      "AutopayOff",
      "Customer sinceDec 2026",
    ]);
    expect(line().get(".text-body-secondary").text()).toBe("Subscription");
    expect(line().get(".text-end .bc-money").text()).toBe("$950.00");
    expect(line().find(".bc-cell-sub").exists()).toBe(false);
  });

  it("says it in the customers list's words, how often and how it stands, so that the two agree", async () => {
    // [what, the subscription, the line, what is under it]
    const cases: [string, ListedSubscription, string, string][] = [
      ["every quarter", { ...care, every_count: 3 }, "$950.00 a quarter", ""],
      ["every 2 weeks", { ...care, every_count: 2, every_unit: "weeks", on_day: 0 }, "$950.00 every 2 weeks", ""],
      ["a year, in euros", { ...care, currency: "EUR", every_unit: "years" }, "€950.00 a year", ""],
      ["with others", { ...care, more: 2 }, "$950.00 a month", "Managed IT & website care · 2 more"],
      ["cancelled", { ...care, cancelled: { ends_on: "2026-12-31" } }, "$950.00 a month", "Cancelled, ends Dec 31"],
      ["to start", { ...care, status: "scheduled", starts_on: "2027-01-01" }, "$950.00 a month", "Starts Jan 1, 2027"],
      [
        "paused, with another",
        { ...care, status: "paused", paused_until: "2027-01-01", more: 1 },
        "$950.00 a month",
        "Paused until Jan 1, 2027 · 1 more",
      ],
      ["paused for good", { ...care, status: "paused" }, "$950.00 a month", "Paused"],
      ["ended", { ...care, status: "ended", ended_on: "2026-07-31" }, "$950.00 a month", "Ended Jul 31"],
      ["ended, no day known", { ...care, status: "ended" }, "$950.00 a month", "Ended"],
    ];
    for (const [what, subscription, said, under] of cases) {
      const router = await open(EDIT, admin, { [ACCOUNT]: { ...harborAccount, subscription } });
      const value = line().get(".text-end");
      const sub = value.find(".bc-cell-sub");
      expect(sub.exists() ? sub.text() : "", what).toBe(under);
      expect(
        value
          .text()
          .slice(0, value.text().length - under.length)
          .trim(),
        what,
      ).toBe(said);
      // The list's own cell for the same subscription says the same, and its name in place of nothing under one billing
      // as usual alone.
      const list = mount(CustomerTable, {
        props: { customers: [{ ...harborListed, subscription }], empty: "" },
        global: { plugins: [router] },
      });
      const cell = list.get("td[data-test=subscription]");
      expect(`${cell.get(".bc-num").text()} ${cell.get(".text-body-secondary").text()}`, what).toBe(said);
      expect(cell.get(".bc-cell-sub").text(), what).toBe(under || subscription.name);
      list.unmount();
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("leaves the line out for a customer with none, as the list says None, and while where they stand is read", async () => {
    await open(EDIT);
    expect(line().exists()).toBe(false);
    expect(lines()).toEqual(["Balance$3,607.50", "AutopayOff", "Customer sinceDec 2026"]);
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, admin, { [ACCOUNT]: () => new Promise<Response>(() => {}) as unknown as Response });
    expect(line().exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;
    await open(EDIT, admin, { [ACCOUNT]: () => json({ error: "Something went wrong.", code: "internal" }, 500) });
    expect(line().exists()).toBe(false);
  });

  it("greys out archiving a customer with a subscription for a role that does not bill, saying why", async () => {
    const button = () => wrapper!.findAll("button").find((b) => b.text() === "Archive customer")!;
    const why = "Only Admins and Billing can archive a customer with a subscription, as archiving ends it for good.";
    const biller: Staff = { ...staff, role: "billing", permissions: [...staff.permissions, "invoices.send"] };
    const theirs = (status: ListedSubscription["status"]) => ({
      ...harborAccount,
      subscription: { ...care, status },
    });
    for (const [me, account, held] of [
      [staff, theirs("active"), true],
      [staff, theirs("scheduled"), true],
      [staff, theirs("paused"), true],
      [staff, theirs("ended"), false],
      [staff, { ...harborAccount, subscription: null }, false],
      [biller, theirs("active"), false],
    ] as [Staff, Account, boolean][]) {
      await open(EDIT, me, { [ACCOUNT]: account });
      const said = wrapper!.find('[data-test="archive-held"]');
      expect([button().attributes("disabled"), button().attributes("title"), said.exists() && said.text()]).toEqual(
        held ? ["", why, why] : [undefined, undefined, false],
      );
      expect(said.exists() && said.find(".bi-lock").exists()).toBe(held);
      wrapper!.unmount();
    }
  });
});

describe("the form's custom fields", () => {
  const theirs = { ...harbor, fields: { account_manager: "Priya Nair", contract_renews: "2027-04-11" } };
  const card = () => wrapper!.get('[data-test="custom-fields"]');

  it("asks for them in a card of their own after Billing, as drawn, filled in with what the customer holds", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/custom-fields": { items: drawn() },
      [`GET ${HARBOR}`]: theirs,
    });
    const cards = wrapper!.findAll("form > .card h2").map((h) => h.text());
    expect(cards.indexOf("Custom fields")).toBe(cards.indexOf("Billing") + 1);
    expect(card().get(".bc-sub").text()).toBe("The fields set in Settings › Custom fields.");
    expect(card().get(".bc-sub a").attributes("href")).toBe("/settings/custom-fields");
    // Those on customers alone, in the list's order.
    expect(
      card()
        .findAll(".form-label")
        .map((l) => l.text().replace(/\s+/g, " ")),
    ).toEqual(["PO required", "Account manager", "Contract renews (optional)"]);
    expect(field("PO required").element.value).toBe("no");
    expect(under("PO required")).toBe("When yes, an invoice cannot be sent without a PO number.");
    expect(field("Account manager").element.value).toBe("Priya Nair");
    expect(options("Account manager")).toEqual(["Not set", "Alex Rivera", "Sam Ortiz", "Priya Nair"]);
    expect(field("Contract renews").element.value).toBe("2027-04-11");
  });

  it("sends every field, an empty one as nothing, and says under one what the server refused in it", async () => {
    let refusal: unknown = { error: "", code: "validation_failed", details: {} };
    const router = await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/custom-fields": { items: drawn() },
      [`GET ${HARBOR}`]: theirs,
      [`PUT ${HARBOR}`]: () => (refusal ? json(refusal, 422) : json(harbor)),
    });
    await field("PO required").setValue("yes");
    await field("Contract renews").setValue("");
    refusal = {
      error: "Contract renews takes a date, as YYYY-MM-DD.",
      code: "validation_failed",
      details: { field: "fields.contract_renews" },
    };
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, `PUT ${HARBOR}`) as { fields: unknown }).fields).toEqual({
      po_required: "yes",
      account_manager: "Priya Nair",
      contract_renews: "",
    });
    expect(under("Contract renews")).toBe("Contract renews takes a date, as YYYY-MM-DD.");
    expect(field("Contract renews").classes()).toContain("is-invalid");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);

    // A field the form does not have is said over it.
    refusal = {
      error: "Cost centre is required.",
      code: "validation_failed",
      details: { field: "fields.cost_centre" },
    };
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("Cost centre is required.");

    refusal = null;
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
  });

  it("starts a new customer with nothing in them, and marks one required of every customer", async () => {
    const costCentre = { ...poNumber, id: 7, on: "customer" as const, name: "Cost centre", var: "cost_centre" };
    await open("/customers/new", admin, {
      "GET /admin/custom-fields": { items: [...drawn(), { ...costCentre, required_when: "" }] },
      "POST /admin/customers": harbor,
    });
    expect(field("PO required").element.value).toBe("no");
    expect(field("Account manager").element.value).toBe("");
    expect(field("Contract renews").element.value).toBe("");
    expect(card().findAll(".form-label").at(-1)!.text().replace(/\s+/g, " ")).toBe("Cost centre *");
    await field("Company name").setValue("Harbor & Pine Dental");
    await field("Email").setValue("billing@harborpine.example");
    await field("Cost centre").setValue("Dental");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect((sent(fetchMock, "POST /admin/customers") as { fields: unknown }).fields).toEqual({
      po_required: "",
      account_manager: "",
      contract_renews: "",
      cost_centre: "Dental",
    });
  });

  it("has no card while customers have none, and names the settings without a link for a role that cannot", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/custom-fields": { items: [poNumber, depositSlip] },
    });
    expect(wrapper!.find('[data-test="custom-fields"]').exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/edit", staff, { "GET /admin/custom-fields": { items: drawn() } });
    expect(card().get(".bc-sub").text()).toBe("The fields set in Settings › Custom fields.");
    expect(card().find(".bc-sub a").exists()).toBe(false);
  });

  it("is not drawn while the fields cannot be read, saying why", async () => {
    await open("/customers/harbor-pine-dental/edit", admin, {
      "GET /admin/custom-fields": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
  });
});
