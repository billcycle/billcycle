// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { fresh, late, offered, owing, paid } from "@/__tests__/portal";
import EmptyState from "@/components/EmptyState.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import PortalInvoicesView from "@/features/portal-invoices/PortalInvoicesView.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type PortalOverview } from "@/stores/portalAccount";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 6, 9, 2));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const business = { name: "Fjord Works", email: "billing@fjord.example", phone: "(802) 555-0142", version: "1.0.0" };
const Page = { template: "<p>page</p>" };

// open shows the invoices page, where the customer stands as the frame was told.
function open(overview: PortalOverview | null, name = business.name): VueWrapper {
  usePortalAccountStore().overview = overview;
  useBusinessStore().facts = { ...business, name };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "portal-invoices", component: PortalInvoicesView },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/pay", name: "portal-pay", component: Page },
    ],
  });
  wrapper = mount(PortalInvoicesView, { global: { plugins: [router] } });
  return wrapper;
}

const numbers = (w: VueWrapper): string[] => w.findAll("tbody a").map((a) => a.text());

describe("the customer's invoices", () => {
  it("says what is owed and when the next is due, offers the statement, and lists what is to pay", () => {
    const w = open(owing);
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

  it("says since when invoices are late", () => {
    const w = open(late);
    expect(w.get(".bc-head .bc-sub").text()).toBe("$340.00 to pay · overdue since November 14, 2026");
    expect(w.get(".card-header .bc-sub").text()).toBe("2 invoices · $340.00");
  });

  it("counts one invoice in the singular, and what is owed in another currency after the customer's own", () => {
    const w = open({
      ...owing,
      owed: [
        { currency: "USD", total: 233730 },
        { currency: "EUR", total: 80000 },
      ],
      open: [owing.open[0]!],
    });
    expect(w.get(".bc-head .bc-sub").text()).toBe("$2,337.30 + €800.00 to pay · the next is due December 18, 2026");
    expect(w.get(".card-header .bc-sub").text()).toBe("1 invoice · $2,337.30 + €800.00");
  });

  it("finds an invoice by its number, what it is for, or its amount, however the amount is written", async () => {
    const w = open(owing);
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
    expect(await found("")).toEqual(["INV-2026-0406", "INV-2026-0435"]);
    // A sign alone is no figure, and nothing matches what no invoice has.
    expect(await found("$")).toEqual([]);
    expect(await found("bogus ")).toEqual([]);
    expect(w.get("tbody td").text()).toBe("No invoice to pay matches “bogus”.");
  });

  it("finds an invoice payments have paid some of by what is left to pay, as the list shows it", async () => {
    const w = open({
      ...owing,
      owed: [{ currency: "USD", total: 329480 }],
      open: [{ ...owing.open[0]!, balance: 133730 }, owing.open[1]!],
    });
    expect(w.findAll("tbody tr").map((tr) => tr.findAll("td").at(-1)!.text())).toEqual(["$1,337.30", "$1,957.50"]);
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

  it("says all is paid up when nothing is left to pay", () => {
    const w = open(paid);
    expect(w.get(".bc-head .bc-sub").text()).toBe("All paid up: thank you.");
    expect(w.get(".card-header h2").text()).toBe("To pay");
    expect(w.find(".card-header .bc-sub").exists()).toBe(false);
    expect(w.find(".card-header .bc-acts").exists()).toBe(false);
    expect(w.find("table").exists()).toBe(false);
    expect(w.get(".card p.text-body-secondary").text()).toBe("No invoices to pay.");
  });

  it("tells a customer not sent an invoice yet that their invoices will show here", () => {
    const w = open(fresh);
    expect(w.get("h1").text()).toBe("Invoices");
    expect(w.find(".bc-head .bc-sub").exists()).toBe(false);
    expect(w.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(w.find('input[type="search"]').exists()).toBe(false);
    expect(w.getComponent(EmptyState).text()).toContain("No invoices yet");
    expect(w.getComponent(EmptyState).text()).toContain(
      "They show here as Fjord Works sends them, and arrive by email too.",
    );
  });

  it("says the same without the business's name before it has one", () => {
    const w = open(fresh, "");
    expect(w.getComponent(EmptyState).text()).toContain("They show here as they are sent, and arrive by email too.");
  });

  it("says why it cannot list the invoices, and asks again", async () => {
    answer(fetchMock, { "GET /portal/overview": owing });
    usePortalAccountStore().problem = "Couldn't reach the server. Check your connection and try again.";
    const w = open(null);
    expect(w.get('[role="alert"]').text()).toContain("Couldn't reach the server.");
    expect(w.find("table").exists()).toBe(false);
    await w.get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/overview", "GET /portal/pay"]);
    expect(numbers(w)).toEqual(["INV-2026-0406", "INV-2026-0435"]);
  });

  it("shows nothing while it waits to hear where the customer stands", () => {
    const w = open(null);
    expect(w.get("h1").text()).toBe("Invoices");
    expect(w.find(".card").exists()).toBe(false);
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("offers Pay all, saying what can be paid online, and Pay on each invoice that can be", () => {
    usePortalAccountStore().offer = { ...offered, owed: 233730, invoices: [offered.invoices[0]!] };
    const w = open(owing);
    const all = w.get(".card-header .bc-acts a");
    expect(all.text()).toBe("Pay all, $2,337.30");
    expect(all.attributes("href")).toBe("/pay");
    expect(all.classes()).toEqual(expect.arrayContaining(["btn-sm", "btn-primary"]));
    expect(w.getComponent(PortalInvoiceTable).props("payable")!("INV-2026-0406")).toBe(true);
    expect(w.getComponent(PortalInvoiceTable).props("payable")!("INV-2026-0435")).toBe(false);
    expect(w.findAll("tbody .btn").map((a) => a.attributes("href"))).toEqual(["/pay?invoice=INV-2026-0406"]);
  });

  it("offers no Pay all until the payment provider takes payments", () => {
    usePortalAccountStore().offer = { ...offered, ready: false };
    const w = open(owing);
    expect(w.find(".card-header .bc-acts").exists()).toBe(false);
    expect(w.findAll("tbody .btn")).toHaveLength(0);
  });
});
