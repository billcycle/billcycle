// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import AddLineMenu from "@/features/invoices/components/AddLineMenu.vue";

import { product } from "./invoices";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const workstation = product();
const care = product({
  slug: "web-care",
  name: "Website care",
  sku: "",
  kind: "service",
  unit: "month",
  price: 50_000,
  taxable: false,
});
const euros = product({ slug: "eu-hosting", name: "EU hosting", currency: "EUR" });
const priceList = (items = [workstation, care, euros]) => ({ items, total: items.length, limit: 100, offset: 0 });

function open(currency = "USD", answers: Answers = {}, time = false): void {
  answer(fetchMock, { "GET /admin/products": priceList(), ...answers });
  wrapper = mount(AddLineMenu, { props: { currency, time }, attachTo: document.body });
}

const toggle = () => wrapper!.get("button[data-bs-toggle]");
const items = () => wrapper!.findAll(".bc-admin-addmenu-list .dropdown-item");
async function show(): Promise<void> {
  await toggle().trigger("click");
  await flushPromises();
}

describe("Add a line", () => {
  it("asks for the price list when it first opens, with the focus in its search, and offers what is in the draft's currency", async () => {
    open();
    expect(toggle().text()).toBe("Add a line");
    expect(asked(fetchMock)).toEqual([]);
    await show();
    expect(toggle().attributes("aria-expanded")).toBe("true");
    expect(document.activeElement).toBe(wrapper!.get("input[type=search]").element);
    expect(asked(fetchMock)).toEqual(["GET /admin/products?limit=100"]);
    expect(wrapper!.get(".dropdown-header").text()).toBe("Products and services");
    expect(items().map((b) => b.text())).toEqual([
      "Desktop workstationHW-7020 · $620.00 each · taxed",
      "Website care$500.00 / month",
    ]);
    // Opened again, it has them already.
    await toggle().trigger("click");
    await show();
    expect(asked(fetchMock)).toHaveLength(1);
  });

  it("finds products a moment after the search changes, and says when none in the currency match", async () => {
    open();
    await show();
    vi.useFakeTimers();
    answer(fetchMock, { "GET /admin/products": priceList([euros]) });
    await wrapper!.get("input[type=search]").setValue(" hosting ");
    await vi.advanceTimersByTimeAsync(199);
    expect(asked(fetchMock)).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/products?q=hosting&limit=100");
    expect(items()).toHaveLength(0);
    expect(wrapper!.get(".bc-admin-addmenu-list p").text()).toBe("No product in US dollars matches.");
    await wrapper!.get("input[type=search]").setValue("");
    await vi.advanceTimersByTimeAsync(200);
    await flushPromises();
    expect(wrapper!.get(".bc-admin-addmenu-list p").text()).toBe("No products in US dollars yet.");
  });

  it("names a currency it has no words for by its code", async () => {
    open("XAF");
    await show();
    expect(wrapper!.get(".bc-admin-addmenu-list p").text()).toBe("No products in XAF yet.");
  });

  it("says when the price list could not be read", async () => {
    open("USD", {
      "GET /admin/products": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await show();
    expect(wrapper!.get(".bc-admin-addmenu-list .text-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
  });

  it.each<[string, () => Response]>([
    ["answered", () => json(priceList([workstation]))],
    ["refused", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("keeps only the answer to the last search when the one before it is %s late", async (_what, late) => {
    open();
    await show();
    vi.useFakeTimers();
    let first: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise<Response>((resolve) => (first = resolve)));
    await wrapper!.get("input[type=search]").setValue("desk");
    await vi.advanceTimersByTimeAsync(200);
    answer(fetchMock, { "GET /admin/products": priceList([care]) });
    await wrapper!.get("input[type=search]").setValue("care");
    await vi.advanceTimersByTimeAsync(200);
    await flushPromises();
    first(late());
    await flushPromises();
    expect(items().map((b) => b.text())).toEqual(["Website care$500.00 / month"]);
    expect(wrapper!.find(".bc-admin-addmenu-list .text-danger").exists()).toBe(false);
  });

  it("opens each time as it first did, with nothing searched for and the whole price list, calling off a search still to be made", async () => {
    open();
    await show();
    vi.useFakeTimers();
    await wrapper!.get("input[type=search]").setValue("care");
    await items()[0]!.trigger("click");
    expect(wrapper!.emitted("product")).toEqual([[workstation]]);
    await vi.advanceTimersByTimeAsync(200);
    expect(asked(fetchMock)).toEqual(["GET /admin/products?limit=100"]);
    await show();
    expect(wrapper!.get<HTMLInputElement>("input[type=search]").element.value).toBe("");
    expect(items().map((b) => b.text())).toEqual([
      "Desktop workstationHW-7020 · $620.00 each · taxed",
      "Website care$500.00 / month",
    ]);
    expect(asked(fetchMock)).toHaveLength(1);
  });

  it("lets go of a search answered once it has closed, and of one that failed", async () => {
    open();
    await show();
    vi.useFakeTimers();
    let late: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise<Response>((resolve) => (late = resolve)));
    await wrapper!.get("input[type=search]").setValue("care");
    await vi.advanceTimersByTimeAsync(200);
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/products?q=care&limit=100");
    await toggle().trigger("click");
    expect(toggle().attributes("aria-expanded")).toBe("false");
    late(json(priceList([care])));
    await flushPromises();
    await show();
    expect(items()).toHaveLength(2);

    answer(fetchMock, { "GET /admin/products": () => json({ error: "internal error", code: "internal_error" }, 500) });
    await wrapper!.get("input[type=search]").setValue("desk");
    await vi.advanceTimersByTimeAsync(200);
    await flushPromises();
    expect(wrapper!.find(".bc-admin-addmenu-list .text-danger").exists()).toBe(true);
    await toggle().trigger("click");
    await show();
    expect(wrapper!.find(".bc-admin-addmenu-list .text-danger").exists()).toBe(false);
    expect(items()).toHaveLength(2);
  });

  it("asks again as it opens for a price list it never read whole", async () => {
    open();
    fetchMock.mockImplementationOnce(() => new Promise<Response>(() => {}));
    await show();
    expect(items()).toHaveLength(0);
    await toggle().trigger("click");
    await show();
    expect(asked(fetchMock)).toEqual(["GET /admin/products?limit=100", "GET /admin/products?limit=100"]);
    expect(items()).toHaveLength(2);
  });

  it("goes down from the search to the first choice with the down arrow", async () => {
    open();
    await show();
    await wrapper!.get("input[type=search]").trigger("keydown", { key: "ArrowDown" });
    expect(document.activeElement).toBe(items()[0]!.element);
  });

  it("closes as a product, a discount or a blank line is chosen, and says which", async () => {
    open();
    await show();
    await items()[1]!.trigger("click");
    expect(wrapper!.emitted("product")).toEqual([[care]]);
    expect(toggle().attributes("aria-expanded")).toBe("false");
    await show();
    const [discount, blank] = wrapper!.findAll(".bc-admin-addmenu > .dropdown-item");
    expect(discount!.text()).toBe("DiscountA percent or an amount, off everything above it");
    expect(blank!.text()).toBe("Blank line");
    await discount!.trigger("click");
    expect(wrapper!.emitted("discount")).toHaveLength(1);
    await show();
    await blank!.trigger("click");
    expect(wrapper!.emitted("blank")).toHaveLength(1);
    expect(toggle().attributes("aria-expanded")).toBe("false");
  });

  it("offers time from a project to the roles that invoice time, and says it was chosen", async () => {
    open("USD", {}, true);
    await show();
    const [time] = wrapper!.findAll(".bc-admin-addmenu > .dropdown-item");
    expect(time!.text()).toBe("Time from a projectUnbilled hours: one line, or a line per task");
    expect(time!.find(".bi-stopwatch").exists()).toBe(true);
    await time!.trigger("click");
    expect(wrapper!.emitted("time")).toHaveLength(1);
    expect(toggle().attributes("aria-expanded")).toBe("false");
  });

  it("stops asking once it is gone", async () => {
    open();
    await show();
    vi.useFakeTimers();
    await wrapper!.get("input[type=search]").setValue("desk");
    wrapper!.unmount();
    wrapper = null;
    await vi.advanceTimersByTimeAsync(200);
    expect(asked(fetchMock)).toHaveLength(1);
  });
});
