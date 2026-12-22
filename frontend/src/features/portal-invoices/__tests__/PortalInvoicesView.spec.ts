// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { dana, fresh, jamie, late, nora, offered, owing, paid as paidUp } from "@/__tests__/portal";
import EmptyState from "@/components/EmptyState.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import type { PaidInvoice } from "@/features/portal-invoices/api";
import PaidInvoiceTable from "@/features/portal-invoices/components/PaidInvoiceTable.vue";
import PortalInvoicesView from "@/features/portal-invoices/PortalInvoicesView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type PortalOverview } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";

// harbor is Harbor & Pine Dental's paid invoices, the latest paid first: two this year, by card and by check, and one
// last year, billed in euros.
const harbor: PaidInvoice[] = [
  {
    number: "INV-2026-0407",
    title: "Managed IT & website care",
    run_on: "",
    paid_on: "2026-12-01",
    total: 95000,
    currency: "USD",
    payments: 1,
    method: "card",
    reference: "",
    card: "visa",
    last4: "4242",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2026-0368",
    title: "Network upgrade",
    run_on: "",
    paid_on: "2026-11-01",
    total: 120000,
    currency: "USD",
    payments: 1,
    method: "check",
    reference: "3134",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2025-0391",
    title: "Server move",
    run_on: "",
    paid_on: "2025-12-01",
    total: 80000,
    currency: "EUR",
    payments: 1,
    method: "transfer",
    reference: "",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
];

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 6, 9, 2));
  answer(fetchMock, { "GET /portal/invoices": { paid: harbor } });
  usePortalSessionStore().me = dana;
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const business = {
  name: "Fjord Works",
  email: "billing@fjord.example",
  phone: "(802) 555-0142",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};
const Page = { template: "<p>page</p>" };

// open shows the invoices page at the address at, where the customer stands as the frame was told, once the paid
// invoices have been read.
async function open(overview: PortalOverview | null, at = "/invoices", name = business.name): Promise<Router> {
  wrapper?.unmount();
  usePortalAccountStore().overview = overview;
  useBusinessStore().facts = { ...business, name };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "portal-invoices", component: PortalInvoicesView },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/pay", name: "portal-pay", component: Page },
      { path: "/subscriptions/:id", name: "portal-subscription", component: Page },
    ],
  });
  await router.push(at);
  wrapper = mount(PortalInvoicesView, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const titles = (w: VueWrapper): string[] => w.findAll(".card-header h2").map((h) => h.text());
const card = (w: VueWrapper, title: string): DOMWrapper<Element> =>
  w.findAll(".card").find((c) => c.find(".card-header h2").text() === title)!;
// numbers are the invoices a card lists, by the links their numbers are.
const numbers = (w: VueWrapper, title = "To pay"): string[] =>
  card(w, title)
    .findAll("tbody a.fw-semibold")
    .map((a) => a.text());
type Select = Omit<DOMWrapper<HTMLSelectElement>, "exists">;
const show = (w: VueWrapper): Select => w.get<HTMLSelectElement>('select[aria-label="Show"]');
const when = (w: VueWrapper): Select => w.get<HTMLSelectElement>('select[aria-label="When"]');
const options = (select: Select): string[][] => select.findAll("option").map((o) => [o.attributes("value")!, o.text()]);

describe("the customer's invoices", () => {
  it("says what is owed and when the next is due, offers the statement, and lists what is to pay", async () => {
    await open(owing);
    const w = wrapper!;
    expect(w.get("h1").text()).toBe("Invoices");
    expect(w.get(".bc-head .bc-sub").text()).toBe("$4,294.80 to pay · the next is due December 18, 2026");
    const statement = w.get(".bc-head .bc-acts a");
    expect(statement.text()).toBe("Statement");
    expect(statement.attributes()).toMatchObject({ href: "/api/v1/portal/statement", target: "_blank" });
    expect(statement.find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(w.get(".card-header h2").text()).toBe("To pay");
    expect(w.get(".card-header .bc-sub").text()).toBe("2 invoices · $4,294.80");
    expect(w.getComponent(PortalInvoiceTable).props()).toMatchObject({ invoices: owing.open, today: owing.today });
    expect(numbers(w)).toEqual(["INV-2026-0406", "INV-2026-0435"]);
  });

  it("says since when invoices are late", async () => {
    await open(late);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("$340.00 to pay · overdue since November 14, 2026");
    expect(wrapper!.get(".card-header .bc-sub").text()).toBe("2 invoices · $340.00");
  });

  it("counts one invoice in the singular, and what is owed in another currency after the customer's own", async () => {
    await open({
      ...owing,
      owed: [
        { currency: "USD", total: 233730 },
        { currency: "EUR", total: 80000 },
      ],
      open: [owing.open[0]!],
    });
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "$2,337.30 + €800.00 to pay · the next is due December 18, 2026",
    );
    expect(wrapper!.get(".card-header .bc-sub").text()).toBe("1 invoice · $2,337.30 + €800.00");
  });

  it("finds an invoice by its number, what it is for, or its amount, however the amount is written", async () => {
    await open(owing);
    const w = wrapper!;
    const find = w.get('input[type="search"]');
    expect(find.attributes()).toMatchObject({
      placeholder: "Find an invoice or amount",
      "aria-label": "Find an invoice or amount",
    });
    const found = async (typed: string): Promise<string[]> => {
      await find.setValue(typed);
      return numbers(w);
    };
    expect(await found("0435")).toEqual(["INV-2026-0435"]);
    expect(await found("inv-2026")).toEqual(["INV-2026-0406", "INV-2026-0435"]);
    expect(await found("Workstation")).toEqual(["INV-2026-0406"]);
    expect(await found(" patient portal ")).toEqual(["INV-2026-0435"]);
    expect(await found("$2,337")).toEqual(["INV-2026-0406"]);
    expect(await found("2337.30")).toEqual(["INV-2026-0406"]);
    expect(await found("1957.5")).toEqual(["INV-2026-0435"]);
    expect(await found("$1,957.50")).toEqual(["INV-2026-0435"]);
    expect(await found("2 337,30")).toEqual(["INV-2026-0406"]);
    expect(await found("1957,5 usd")).toEqual(["INV-2026-0435"]);
    expect(await found("")).toEqual(["INV-2026-0406", "INV-2026-0435"]);
    // A sign alone is no figure, and nothing matches what no invoice has.
    expect(await found("$")).toEqual([]);
    expect(await found("bogus ")).toEqual([]);
    expect(card(w, "To pay").get("tbody td").text()).toBe("No invoice to pay matches “bogus”.");
  });

  it("finds an amount as the reader's language writes it, or with a point for its decimal mark", async () => {
    readIn("en-DE");
    // 250.00 is 250 to a German too, and never the 25,000 the marks taken out of it would make.
    await open({
      ...owing,
      open: [
        { ...owing.open[0]!, total: 2_500_000, balance: 2_500_000 },
        { ...owing.open[1]!, total: 25_000, balance: 25_000 },
      ],
    });
    const w = wrapper!;
    const found = async (typed: string): Promise<string[]> => {
      await w.get('input[type="search"]').setValue(typed);
      return numbers(w);
    };
    for (const typed of ["25.000", "25.000,00 $", "25000", "25,000.00", "25.0"]) {
      expect(await found(typed), typed).toEqual(["INV-2026-0406"]);
    }
    for (const typed of ["250", "250,00", "250.00", "$250.00"]) {
      expect(await found(typed), typed).toEqual(
        typed === "250" ? ["INV-2026-0406", "INV-2026-0435"] : ["INV-2026-0435"],
      );
    }
  });

  it("finds an invoice payments have paid some of by what is left to pay, as the list shows it", async () => {
    await open({
      ...owing,
      owed: [{ currency: "USD", total: 329480 }],
      open: [{ ...owing.open[0]!, balance: 133730 }, owing.open[1]!],
    });
    const w = wrapper!;
    expect(
      card(w, "To pay")
        .findAll("tbody tr")
        .map((tr) => tr.findAll("td").at(-1)!.text()),
    ).toEqual(["$1,337.30", "$1,957.50"]);
    const find = w.get('input[type="search"]');
    const found = async (typed: string): Promise<string[]> => {
      await find.setValue(typed);
      return numbers(w);
    };
    expect(await found("$1,337")).toEqual(["INV-2026-0406"]);
    expect(await found("1337.30")).toEqual(["INV-2026-0406"]);
    // What it came to is no longer what is to pay, so it finds nothing.
    expect(await found("2337")).toEqual([]);
  });

  it("tells a customer not sent an invoice yet that their invoices will show here", async () => {
    await open(fresh);
    const w = wrapper!;
    expect(w.get("h1").text()).toBe("Invoices");
    expect(w.find(".bc-head .bc-sub").exists()).toBe(false);
    expect(w.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(w.find('input[type="search"]').exists()).toBe(false);
    expect(w.find("select").exists()).toBe(false);
    expect(w.getComponent(EmptyState).text()).toContain("No invoices yet");
    expect(w.getComponent(EmptyState).text()).toContain(
      "They show here as Fjord Works sends them, and arrive by email too.",
    );
  });

  it("says when the first invoice comes and what it bills, with Pay it automatically while autopay is off", async () => {
    const account = usePortalAccountStore();
    const maple = {
      id: 8,
      name: "Website care",
      status: "scheduled" as const,
      // Off, as it is for every subscription while autopay is.
      charge_itself: false,
      currency: "USD",
      amount: 7900,
      every_count: 1,
      every_unit: "months" as const,
      next: {
        on: "2027-01-01",
        due_on: "2027-01-01",
        total: 67900,
        lines: [
          { amount: 7900, once: false },
          { amount: 60000, once: true },
        ],
      },
    };
    const later = { ...maple, id: 9, name: "Backups", next: { ...maple.next, on: "2027-02-01" } };
    account.billing = { subscriptions: [later, maple], today: "2026-12-06" };
    account.autopay = {
      status: "off",
      method: null,
      charge_on: "issued",
      card_fee: { percent: 3, fixed: 0 },
      paypal_fee: { percent: 0, fixed: 0 },
    };
    await open(fresh);
    const empty = wrapper!.getComponent(EmptyState);
    expect(empty.text()).toContain(
      "Your first invoice comes on January 1, 2027: $679.00, for Website care and the setup from your quote. It arrives by email too.",
    );
    const pay = empty.get('[data-test="pay-automatically"]');
    expect([pay.text(), pay.attributes("href"), pay.classes()]).toEqual([
      "Pay it automatically",
      "/subscriptions/8?autopay=on",
      expect.arrayContaining(["btn-primary"]),
    ]);

    account.billing = { subscriptions: [{ ...maple, next: { ...maple.next, lines: [] } }], today: "2026-12-06" };
    account.autopay = { ...account.autopay, status: "on" };
    await open(fresh);
    expect(wrapper!.getComponent(EmptyState).text()).toContain(
      "Your first invoice comes on January 1, 2027: $679.00, for Website care. It arrives by email too.",
    );
    expect(wrapper!.find('[data-test="pay-automatically"]').exists()).toBe(false);

    // Autopay off, for a person whose role does not manage it.
    account.autopay = { ...account.autopay, status: "off" };
    usePortalSessionStore().me = jamie;
    await open(fresh);
    expect(wrapper!.getComponent(EmptyState).text()).toContain("Your first invoice comes on January 1, 2027");
    expect(wrapper!.find('[data-test="pay-automatically"]').exists()).toBe(false);
  });

  it("says the same without the business's name before it has one", async () => {
    await open(fresh, "/invoices", "");
    expect(wrapper!.getComponent(EmptyState).text()).toContain(
      "They show here as they are sent, and arrive by email too.",
    );
  });

  it("says why it cannot list the invoices, and asks again", async () => {
    answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/invoices": { paid: harbor } });
    usePortalAccountStore().problem = "Couldn't reach the server. Check your connection and try again.";
    await open(null);
    const w = wrapper!;
    expect(w.get('[role="alert"]').text()).toContain("Couldn't reach the server.");
    expect(w.find("table").exists()).toBe(false);
    await w.get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/invoices", "GET /portal/overview", "GET /portal/pay"]);
    expect(numbers(w)).toEqual(["INV-2026-0406", "INV-2026-0435"]);
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368"]);
  });

  it("shows nothing while it waits to hear where the customer stands", async () => {
    await open(null);
    expect(wrapper!.get("h1").text()).toBe("Invoices");
    expect(wrapper!.find(".card").exists()).toBe(false);
    expect(wrapper!.find('[role="alert"]').exists()).toBe(false);
  });

  it("offers Pay all, saying what can be paid online, and Pay on each invoice that can be", async () => {
    usePortalAccountStore().offer = { ...offered, invoices: [offered.invoices[0]!] };
    await open(owing);
    const w = wrapper!;
    const all = w.get(".card-header .bc-acts a");
    expect(all.text()).toBe("Pay all, $2,337.30");
    expect(all.attributes("href")).toBe("/pay");
    expect(all.classes()).toEqual(expect.arrayContaining(["btn-sm", "btn-primary"]));
    expect(w.getComponent(PortalInvoiceTable).props("payable")!("INV-2026-0406")).toBe(true);
    expect(w.getComponent(PortalInvoiceTable).props("payable")!("INV-2026-0435")).toBe(false);
    expect(w.findAll("tbody .btn").map((a) => a.attributes("href"))).toEqual(["/pay?invoice=INV-2026-0406"]);
  });

  it("offers no Pay all until the payment provider takes payments", async () => {
    usePortalAccountStore().offer = { ...offered, ready: false };
    await open(owing);
    expect(wrapper!.find(".card-header .bc-acts").exists()).toBe(false);
    expect(wrapper!.findAll("tbody .btn")).toHaveLength(0);
  });

  it("says whom to write to under what is owed while paying is turned off, to a person who pays", async () => {
    const off = async (overview: PortalOverview) => {
      await open(overview);
      useBusinessStore().facts = { ...business, portal: { ...firstStart, pay: false } };
      await flushPromises();
      return card(wrapper!, "To pay").find('[data-test="turned-off"]');
    };
    const line = await off(owing);
    expect(line.text()).toBe("To pay, write to billing@fjord.example: Fjord Works takes payment for you.");
    expect(line.get("a").attributes("href")).toBe("mailto:billing@fjord.example");
    // Nothing is said of paying to one who owes nothing, or whose role does not pay.
    expect((await off(paidUp)).exists()).toBe(false);
    usePortalSessionStore().me = nora;
    expect((await off(owing)).exists()).toBe(false);
  });

  it("says all is paid up when nothing is left to pay, and lists what was paid", async () => {
    await open(paidUp);
    const w = wrapper!;
    expect(w.get(".bc-head .bc-sub").text()).toBe("All paid up: thank you.");
    const toPay = card(w, "To pay");
    expect(toPay.find(".bc-sub").exists()).toBe(false);
    expect(toPay.find(".bc-acts").exists()).toBe(false);
    expect(toPay.find("table").exists()).toBe(false);
    expect(toPay.get("p.text-body-secondary").text()).toBe("No invoices to pay.");
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368"]);
  });
});

describe("the paid invoices", () => {
  it("lists the invoices paid this year under those to pay, with what they came to", async () => {
    const router = await open(owing);
    const w = wrapper!;
    expect(titles(w)).toEqual(["To pay", "Paid"]);
    expect(card(w, "Paid").get(".bc-sub").text()).toBe("2 invoices this year · $2,150.00");
    expect(w.getComponent(PaidInvoiceTable).props("invoices")).toEqual(harbor.slice(0, 2));
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368"]);
    expect(asked(fetchMock)).toEqual(["GET /portal/invoices"]);
    // The filters say what is shown: both lists, and this year's paid invoices.
    expect(options(show(w))).toEqual([
      ["all", "Open and paid"],
      ["to-pay", "To pay"],
      ["paid", "Paid"],
    ]);
    expect(show(w).element.value).toBe("all");
    expect(options(when(w))).toEqual([
      ["2026", "2026"],
      ["2025", "2025"],
      ["any", "Any time"],
    ]);
    expect(when(w).element.value).toBe("2026");
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
  });

  it("narrows the paid invoices to another year, or to none, and keeps the choice in the address", async () => {
    const router = await open(owing);
    const w = wrapper!;
    await when(w).setValue("2025");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices?when=2025");
    expect(card(w, "Paid").get(".bc-sub").text()).toBe("1 invoice in 2025 · €800.00");
    expect(numbers(w, "Paid")).toEqual(["INV-2025-0391"]);
    // An invoice to pay is to pay whenever it was sent.
    expect(numbers(w)).toEqual(["INV-2026-0406", "INV-2026-0435"]);

    await when(w).setValue("any");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices?when=any");
    expect(card(w, "Paid").get(".bc-sub").text()).toBe("3 invoices · $2,150.00 + €800.00");
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368", "INV-2025-0391"]);

    await when(w).setValue("2026");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368"]);
    // What was read once is narrowed, rather than read again.
    expect(asked(fetchMock)).toEqual(["GET /portal/invoices"]);
  });

  it("shows only the invoices to pay, or only the paid ones, and keeps the choice in the address", async () => {
    const router = await open(owing, "/invoices?when=2025");
    const w = wrapper!;
    await show(w).setValue("to-pay");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices?when=2025&show=to-pay");
    expect(titles(w)).toEqual(["To pay"]);
    // When has nothing to narrow while only the invoices to pay are shown.
    expect(when(w).attributes("disabled")).toBeDefined();

    await show(w).setValue("paid");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices?when=2025&show=paid");
    expect(titles(w)).toEqual(["Paid"]);
    expect(when(w).attributes("disabled")).toBeUndefined();

    await show(w).setValue("all");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices?when=2025");
    expect(titles(w)).toEqual(["To pay", "Paid"]);
  });

  it("opens with the filters the address chose, offering a year nothing was paid in, and ignores what it does not know", async () => {
    await open(owing, "/invoices?show=paid&when=2025");
    expect(titles(wrapper!)).toEqual(["Paid"]);
    expect(numbers(wrapper!, "Paid")).toEqual(["INV-2025-0391"]);
    expect([show(wrapper!).element.value, when(wrapper!).element.value]).toEqual(["paid", "2025"]);

    await open(owing, "/invoices?when=2019");
    expect(options(when(wrapper!)).map(([value]) => value)).toEqual(["2026", "2025", "2019", "any"]);
    expect(when(wrapper!).element.value).toBe("2019");
    expect(card(wrapper!, "Paid").find(".bc-sub").exists()).toBe(false);
    expect(card(wrapper!, "Paid").get("tbody td").text()).toBe("No invoices paid in 2019.");

    await open(owing, "/invoices?show=everything&when=soon");
    expect(titles(wrapper!)).toEqual(["To pay", "Paid"]);
    expect([show(wrapper!).element.value, when(wrapper!).element.value]).toEqual(["all", "2026"]);
  });

  it("finds a paid invoice by its number, what it is for, or what it came to", async () => {
    await open(owing);
    const w = wrapper!;
    const find = w.get('input[type="search"]');
    const found = async (typed: string): Promise<string[]> => {
      await find.setValue(typed);
      return numbers(w, "Paid");
    };
    expect(await found("0368")).toEqual(["INV-2026-0368"]);
    expect(numbers(w)).toEqual([]);
    expect(await found("managed")).toEqual(["INV-2026-0407"]);
    expect(await found("$1,200")).toEqual(["INV-2026-0368"]);
    expect(await found("950.00")).toEqual(["INV-2026-0407"]);
    // Only this year's are searched while When says this year.
    expect(await found("Server")).toEqual([]);
    expect(card(w, "Paid").get("tbody td").text()).toBe("No paid invoice matches “Server”.");
    // What the card counts is the year's, whatever is typed.
    expect(card(w, "Paid").get(".bc-sub").text()).toBe("2 invoices this year · $2,150.00");
  });

  it("says when none were paid this year, or at all", async () => {
    answer(fetchMock, { "GET /portal/invoices": { paid: [] } });
    await open(owing);
    const w = wrapper!;
    expect(card(w, "Paid").find(".bc-sub").exists()).toBe(false);
    expect(card(w, "Paid").get("tbody td").text()).toBe("No invoices paid this year.");
    expect(options(when(w)).map(([value]) => value)).toEqual(["2026", "any"]);
    // A search finds nothing where nothing was paid, which is what the card says.
    await w.get('input[type="search"]').setValue("bogus");
    expect(card(w, "Paid").get("tbody td").text()).toBe("No invoices paid this year.");
    await when(w).setValue("any");
    await flushPromises();
    expect(card(w, "Paid").get("tbody td").text()).toBe("No invoices paid yet.");
  });

  it("counts what was paid in each currency it was billed in, the customer's own first, and one in the singular", async () => {
    const at = (inv: PaidInvoice, currency: string, total: number): PaidInvoice => ({ ...inv, currency, total });
    answer(fetchMock, {
      "GET /portal/invoices": {
        paid: [at(harbor[0]!, "EUR", 80000), at(harbor[1]!, "USD", 95000), at(harbor[0]!, "CAD", 65000)],
      },
    });
    await open(owing);
    expect(card(wrapper!, "Paid").get(".bc-sub").text()).toBe("3 invoices this year · $950.00 + CA$650.00 + €800.00");

    answer(fetchMock, { "GET /portal/invoices": { paid: [harbor[1]!] } });
    await open(owing);
    expect(card(wrapper!, "Paid").get(".bc-sub").text()).toBe("1 invoice this year · $1,200.00");
  });

  it("shows the paid invoices once they have been read", async () => {
    fetchMock.mockImplementation(() => new Promise(() => {}));
    await open(owing);
    expect(titles(wrapper!)).toEqual(["To pay"]);
  });

  it("says why it cannot list the paid invoices, and asks again", async () => {
    answer(fetchMock, {});
    await open(owing);
    const w = wrapper!;
    const paid = card(w, "Paid");
    expect(paid.get('[role="alert"]').text()).toContain("Couldn't reach the server.");
    expect(paid.find("table").exists()).toBe(false);
    // What is to pay is still listed.
    expect(numbers(w)).toEqual(["INV-2026-0406", "INV-2026-0435"]);

    answer(fetchMock, { "GET /portal/invoices": { paid: harbor } });
    await paid.get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(card(w, "Paid").find('[role="alert"]').exists()).toBe(false);
    expect(numbers(w, "Paid")).toEqual(["INV-2026-0407", "INV-2026-0368"]);
  });
});
