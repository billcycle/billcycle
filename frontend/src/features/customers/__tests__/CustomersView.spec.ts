// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { CustomerPage } from "@/features/customers/api";
import CustomersView from "@/features/customers/CustomersView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { harborListed, juniperListed } from "./customers";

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

const editor: Staff = { ...sam, permissions: ["customers.read", "customers.edit"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
const page = (more: Partial<CustomerPage> = {}): CustomerPage => ({
  items: [harborListed, juniperListed],
  total: 2,
  limit: 50,
  offset: 0,
  counts: { all: 2, owing: 0, overdue: 0, archived: 1, autopay: 0 },
  owed: { all: [], listed: [] },
  ...more,
});

const Blank = { template: "<p>page</p>" };
const makeRouter = (): Router =>
  createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: CustomersView },
      { path: "/customers/new", name: "admin-customer-new", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
    ],
  });
async function open(at = "/customers", me: Staff = editor, first: CustomerPage = page()): Promise<Router> {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(json(first));
  const router = makeRouter();
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

// asked is the address of the nth read of the list.
const asked = (n: number): string => String(fetchMock.mock.calls[n]![0]);

describe("Customers", () => {
  it("lists the customers on the lists by name, with how many there are and each tab's count", async () => {
    await open();
    expect(asked(0)).toBe("/api/v1/admin/customers?limit=50&offset=0");
    expect(wrapper!.find("h1").text()).toBe("Customers");
    expect(wrapper!.find(".bc-sub").text()).toBe("2 customers");
    const tabs = wrapper!.findAll(".bc-tabs a");
    expect(tabs.map((a) => a.text().replace(/\s+/g, " "))).toEqual([
      "All 2",
      "Owing 0",
      "Overdue 0",
      "On autopay 0",
      "Archived 1",
    ]);
    expect(tabs[0]!.attributes("aria-current")).toBe("page");
    expect(tabs.slice(1).map((a) => a.attributes("href"))).toEqual([
      "/customers?status=owing",
      "/customers?status=overdue",
      "/customers?status=autopay",
      "/customers?status=archived",
    ]);
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    expect(wrapper!.find(".bc-head a").attributes("href")).toBe("/customers/new");
  });

  it("has no New customer for a role that may not add one, and says one customer in the singular", async () => {
    await open(
      "/customers",
      viewer,
      page({ items: [harborListed], total: 1, counts: { all: 1, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.find(".bc-head a").exists()).toBe(false);
    expect(wrapper!.find(".bc-sub").text()).toBe("1 customer");
  });

  it("lists the archived on their tab, and says why it is empty when none are", async () => {
    const router = await open(
      "/customers?status=archived",
      editor,
      page({ items: [], total: 0, counts: { all: 2, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(asked(0)).toBe("/api/v1/admin/customers?status=archived&limit=50&offset=0");
    expect(wrapper!.find("tbody").text()).toContain("No customer is archived.");
    fetchMock.mockResolvedValueOnce(json(page()));
    await wrapper!.findAll(".bc-tabs a")[0]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(1)).toBe("/api/v1/admin/customers?limit=50&offset=0");
  });

  it("puts the words typed in the address a moment after typing stops, and says how many matched", async () => {
    const router = await open();
    vi.useFakeTimers();
    fetchMock.mockResolvedValueOnce(json(page({ items: [harborListed], total: 1 })));
    await wrapper!.find("input[type=search]").setValue(" dental ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "dental" });
    expect(asked(1)).toBe("/api/v1/admin/customers?q=dental&limit=50&offset=0");
    expect(wrapper!.find(".card .border-top").text()).toBe(
      "1 customer of 2 matches “dental”, by name, contact, email or phone",
    );
    fetchMock.mockResolvedValueOnce(json(page({ items: [], total: 0 })));
    await wrapper!.find("input[type=search]").setValue("zebra");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(wrapper!.find("tbody").text()).toBe("No customer matches “zebra”.");
    fetchMock.mockResolvedValueOnce(json(page()));
    await wrapper!.find("input[type=search]").setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
  });

  it("puts the words of an address it is sent back to in the box", async () => {
    const router = await open("/customers?q=dental");
    expect((wrapper!.find("input[type=search]").element as HTMLInputElement).value).toBe("dental");
    fetchMock.mockResolvedValueOnce(json(page()));
    await router.push("/customers?q=books");
    await flushPromises();
    expect((wrapper!.find("input[type=search]").element as HTMLInputElement).value).toBe("books");
  });

  it("sorts the newest first, and back by name", async () => {
    const router = await open();
    fetchMock.mockResolvedValueOnce(json(page()));
    await wrapper!.find("select[aria-label='Sort']").setValue("newest");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ sort: "newest" });
    expect(asked(1)).toBe("/api/v1/admin/customers?sort=newest&limit=50&offset=0");
    fetchMock.mockResolvedValueOnce(json(page()));
    await wrapper!.find("select[aria-label='Sort']").setValue("name");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
  });

  it("narrows the list to how far contacts have come into the portal, kept in the address", async () => {
    const router = await open();
    const filter = wrapper!.find("select[aria-label='Portal']");
    expect(filter.findAll("option").map((o) => o.text())).toEqual([
      "Any portal use",
      "Visited",
      "Invited",
      "Never signed in",
    ]);
    fetchMock.mockResolvedValueOnce(json(page({ items: [], total: 0 })));
    await filter.setValue("invited");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ portal: "invited" });
    expect(asked(1)).toBe("/api/v1/admin/customers?portal=invited&limit=50&offset=0");
    expect(wrapper!.find("tbody").text()).toBe("Nothing here matches. Try other filters.");
    fetchMock.mockResolvedValueOnce(json(page()));
    await filter.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(2)).toBe("/api/v1/admin/customers?limit=50&offset=0");
  });

  it("takes no portal filter it does not know from the address", async () => {
    await open("/customers?portal=sometimes");
    expect(asked(0)).toBe("/api/v1/admin/customers?limit=50&offset=0");
    expect((wrapper!.find("select[aria-label='Portal']").element as HTMLSelectElement).value).toBe("");
  });

  it("says how many are on autopay under the title, after how many owe", async () => {
    await open(
      "/customers",
      editor,
      page({
        counts: { all: 39, owing: 15, overdue: 6, archived: 4, autopay: 19 },
        owed: { all: [{ currency: "USD", total: 1586630 }], listed: [] },
      }),
    );
    expect(wrapper!.find(".bc-sub").text()).toBe("39 customers · 15 owe $15,866.30 · 19 on autopay");
  });

  it("lists those on autopay on their tab, narrows the list to those on autopay or not, and says when none are", async () => {
    const router = await open(
      "/customers?status=autopay",
      editor,
      page({ items: [], total: 0, counts: { all: 2, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(asked(0)).toBe("/api/v1/admin/customers?status=autopay&limit=50&offset=0");
    expect(wrapper!.find(".bc-tabs a[aria-current='page']").text()).toMatch(/^On autopay\s+0$/);
    expect(wrapper!.find("tbody").text()).toBe(
      "Nobody is on autopay. Autopay starts when a customer turns it on in the portal, or reads staff a support code.",
    );
    expect(wrapper!.find(".bc-sub").text()).toBe("2 customers");

    const filter = wrapper!.find("select[aria-label='Autopay']");
    expect(filter.findAll("option").map((o) => o.text())).toEqual([
      "Autopay on or off",
      "On autopay",
      "Not on autopay",
    ]);
    fetchMock.mockResolvedValueOnce(json(page({ items: [], total: 0 })));
    await filter.setValue("off");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "autopay", autopay: "off" });
    expect(asked(1)).toBe("/api/v1/admin/customers?status=autopay&autopay=off&limit=50&offset=0");
    expect(wrapper!.find("tbody").text()).toBe("Nothing here matches. Try other filters.");
    fetchMock.mockResolvedValueOnce(json(page()));
    await filter.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "autopay" });
  });

  it("takes no autopay filter it does not know from the address, and keeps one it does", async () => {
    await open("/customers?autopay=sometimes");
    expect(asked(0)).toBe("/api/v1/admin/customers?limit=50&offset=0");
    expect((wrapper!.find("select[aria-label='Autopay']").element as HTMLSelectElement).value).toBe("");
    wrapper!.unmount();
    await open("/customers?autopay=on");
    expect(asked(1)).toBe("/api/v1/admin/customers?autopay=on&limit=50&offset=0");
    expect((wrapper!.find("select[aria-label='Autopay']").element as HTMLSelectElement).value).toBe("on");
  });

  it("goes a page at a time, and back to the first when the order changes", async () => {
    await open(
      "/customers",
      editor,
      page({ total: 120, counts: { all: 120, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.find(".bc-sub").text()).toBe("120 customers");
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        json(page({ total: 120, offset: 50, counts: { all: 120, owing: 0, overdue: 0, archived: 0, autopay: 0 } })),
      ),
    );
    await wrapper!.find("button[aria-label='Next page']").trigger("click");
    await flushPromises();
    expect(asked(1)).toBe("/api/v1/admin/customers?limit=50&offset=50");
    await wrapper!.find("select[aria-label='Sort']").setValue("newest");
    await flushPromises();
    expect(asked(2)).toBe("/api/v1/admin/customers?sort=newest&limit=50&offset=0");
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  it("says how many owe and what, in each currency, and each customer's balance with what of it is overdue", async () => {
    const cad = { ...juniperListed, owed: [{ currency: "CAD", total: 2000 }] };
    await open(
      "/customers",
      editor,
      page({
        items: [harborListed, cad, { ...juniperListed, slug: "maple" }],
        total: 3,
        counts: { all: 3, owing: 2, overdue: 1, archived: 0, autopay: 0 },
        owed: {
          all: [
            { currency: "USD", total: 360750 },
            { currency: "CAD", total: 2000 },
          ],
          listed: [],
        },
      }),
    );
    expect(wrapper!.find(".bc-sub").text()).toBe("3 customers · 2 owe $3,607.50 + CA$20.00");
    const balance = (row: number) => wrapper!.findAll("tbody tr")[row]!.findAll("td")[4]!;
    expect(balance(0).find(".d-block").text()).toBe("$3,607.50");
    expect(balance(0).find(".bc-cell-sub.text-danger").text()).toBe("$1,200.00 overdue");
    expect(balance(1).find(".d-block").text()).toBe("CA$20.00");
    expect(balance(1).find(".text-danger").exists()).toBe(false);
    expect(balance(2).find(".text-body-secondary").text()).toBe("$0.00");
    // The list's foot is the Owing tab's.
    expect(wrapper!.find("tfoot").exists()).toBe(false);
  });

  it("says one who owes in the singular", async () => {
    await open(
      "/customers",
      editor,
      page({
        counts: { all: 2, owing: 1, overdue: 1, archived: 0, autopay: 0 },
        owed: { all: [{ currency: "USD", total: 360750 }], listed: [] },
      }),
    );
    expect(wrapper!.find(".bc-sub").text()).toBe("2 customers · 1 owes $3,607.50");
  });

  it("lists who owes on Owing, the most first, adding up at its foot what they owe on every page", async () => {
    const router = await open(
      "/customers?status=owing",
      editor,
      page({
        items: [harborListed],
        total: 1,
        counts: { all: 2, owing: 1, overdue: 1, archived: 0, autopay: 0 },
        owed: { all: [{ currency: "USD", total: 360750 }], listed: [{ currency: "USD", total: 360750 }] },
      }),
    );
    expect(asked(0)).toBe("/api/v1/admin/customers?status=owing&limit=50&offset=0");
    expect(wrapper!.find(".bc-tabs a[aria-current='page']").text()).toMatch(/^Owing\s+1$/);
    const sort = wrapper!.find("select[aria-label='Sort']");
    expect((sort.element as HTMLSelectElement).value).toBe("balance");
    expect(sort.findAll("option").map((o) => o.text())).toEqual(["Sort by name", "Sort by balance", "Newest first"]);
    const foot = wrapper!.findAll("tfoot td");
    expect(foot.map((td) => td.text())).toEqual(["1 customer owes", "", "", "", "$3,607.50"]);
    expect(foot.slice(1, 4).map((td) => td.classes())).toEqual([
      ["d-none", "d-lg-table-cell"],
      ["d-none", "d-md-table-cell"],
      ["d-none", "d-xl-table-cell"],
    ]);

    // By name, which this tab is not in by itself, goes into the address; by balance comes out of it again.
    fetchMock.mockResolvedValueOnce(json(page({ items: [harborListed], total: 1 })));
    await sort.setValue("name");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "owing", sort: "name" });
    expect(asked(1)).toBe("/api/v1/admin/customers?status=owing&sort=name&limit=50&offset=0");
    fetchMock.mockResolvedValueOnce(json(page({ items: [harborListed], total: 1 })));
    await sort.setValue("balance");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "owing" });
  });

  it("counts a search on Owing against those who owe", async () => {
    await open(
      "/customers?status=owing&q=harbor",
      editor,
      page({ items: [harborListed], total: 1, counts: { all: 2, owing: 3, overdue: 1, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.find(".card .border-top").text()).toBe(
      "1 customer of 3 matches “harbor”, by name, contact, email or phone",
    );
  });

  it("says when nobody owes, and nobody is overdue, with no foot", async () => {
    await open("/customers?status=owing", editor, page({ items: [], total: 0 }));
    expect(wrapper!.find("tbody").text()).toBe("Nobody owes anything.");
    expect(wrapper!.find("tfoot").exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers?status=overdue", editor, page({ items: [], total: 0 }));
    expect(asked(1)).toBe("/api/v1/admin/customers?status=overdue&limit=50&offset=0");
    expect(wrapper!.find("tbody").text()).toBe("Nobody is overdue.");
    expect((wrapper!.find("select[aria-label='Sort']").element as HTMLSelectElement).value).toBe("balance");
  });

  it("sorts everybody by balance, kept in the address, and takes no order it does not know from it", async () => {
    const router = await open("/customers?sort=sometimes");
    expect(asked(0)).toBe("/api/v1/admin/customers?limit=50&offset=0");
    fetchMock.mockResolvedValueOnce(json(page()));
    await wrapper!.find("select[aria-label='Sort']").setValue("balance");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ sort: "balance" });
    expect(asked(1)).toBe("/api/v1/admin/customers?sort=balance&limit=50&offset=0");
  });

  it("says how to begin when there are no customers at all", async () => {
    await open(
      "/customers",
      editor,
      page({ items: [], total: 0, counts: { all: 0, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.text()).toContain("No customers yet");
    expect(wrapper!.text()).toContain("Add the first, with a name and an email; the rest can come later.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.findAll("a[href='/customers/new']")).toHaveLength(1);
  });

  it("has nothing to add for a viewer when there are no customers", async () => {
    await open(
      "/customers",
      viewer,
      page({ items: [], total: 0, counts: { all: 0, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.find("a[href='/customers/new']").exists()).toBe(false);
  });

  it("says when the list could not be read", async () => {
    useAdminSessionStore().me = editor;
    fetchMock.mockResolvedValueOnce(json({ error: 'There is no status "gone".', code: "validation" }, 422));
    const router = makeRouter();
    await router.push("/customers?status=gone");
    wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
    await flushPromises();
    expect(wrapper.find(".alert-danger").text()).toBe('There is no status "gone".');
  });
});
