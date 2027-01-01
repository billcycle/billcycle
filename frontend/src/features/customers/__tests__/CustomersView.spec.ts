// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { catchDownloads, type Saved } from "@/__tests__/download";
import { json, sam } from "@/__tests__/staff";
import type { CustomerPage, Listed } from "@/features/customers/api";
import CustomersView from "@/features/customers/CustomersView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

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
  vi.restoreAllMocks();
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
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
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
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map((e) => e.text())).toEqual(["Export"]);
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
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.findAll("a[href='/customers/new']")).toHaveLength(1);
    expect(wrapper!.find("a[href='/settings/data/import']").exists()).toBe(false);
  });

  it("offers an Admin the import from another system beside New customer when there are no customers", async () => {
    await open(
      "/customers",
      { ...editor, permissions: [...editor.permissions, "settings.server"] },
      page({ items: [], total: 0, counts: { all: 0, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "Add the first, or bring them across from another system with their invoices, payments and balances.",
    );
    expect(wrapper!.findAll(".bc-empty a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["New customer", "/customers/new"],
      ["Import from another system", "/settings/data/import"],
    ]);
    expect(wrapper!.get("a[href='/settings/data/import']").classes()).toContain("btn-outline-secondary");
  });

  it("has nothing to add for a viewer when there are no customers", async () => {
    await open(
      "/customers",
      viewer,
      page({ items: [], total: 0, counts: { all: 0, owing: 0, overdue: 0, archived: 0, autopay: 0 } }),
    );
    expect(wrapper!.find("a[href='/customers/new']").exists()).toBe(false);
    expect(wrapper!.find(".bc-empty .d-flex").exists()).toBe(false);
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

describe("inviting the customers on the list to the portal", () => {
  const acts = () => wrapper!.findAll(".bc-head .bc-acts > *").map((e) => e.text());
  const never = (total: number) => page({ total, counts: { all: 40, owing: 0, overdue: 0, archived: 1, autopay: 0 } });
  // The window, the last put on the page, and when it next says it has opened or closed: Bootstrap takes a moment over
  // each.
  const dialog = () => new DOMWrapper([...document.body.querySelectorAll<HTMLElement>(".modal")].at(-1)!);
  async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
    await new Promise<void>((resolve) => dialog().element.addEventListener(event, () => resolve(), { once: true }));
    await flushPromises();
  }
  async function opens(): Promise<void> {
    const shown = once("shown.bs.modal");
    await wrapper!
      .findAll(".bc-head button")
      .find((b) => b.text() === "Invite them to the portal")!
      .trigger("click");
    await shown;
  }
  const footer = () => dialog().findAll(".modal-footer button");
  const send = () => footer().at(-1)!;
  const sent = (n: number): unknown => JSON.parse(String(fetchMock.mock.calls[n]![1]!.body));
  const toasts = () => useToastsStore().items.map((t) => t.message);

  const offered = ["Invite them to the portal", "Export", "New customer"];
  it.each([
    ["the customers who never signed in", "/customers?portal=never", editor, 34, offered],
    ["the customers who never signed in and owe", "/customers?status=owing&portal=never", editor, 3, offered],
    ["any portal use", "/customers", editor, 34, ["Export", "New customer"]],
    ["those invited", "/customers?portal=invited", editor, 34, ["Export", "New customer"]],
    [
      "the archived, who cannot sign in",
      "/customers?status=archived&portal=never",
      editor,
      1,
      ["Export", "New customer"],
    ],
    ["nobody", "/customers?portal=never", editor, 0, ["Export", "New customer"]],
    ["a role that may not change customers", "/customers?portal=never", viewer, 34, ["Export"]],
  ])("is offered, or not, for %s: %s", async (_, at, me, total, want) => {
    await open(at, me, never(total));
    expect(acts()).toEqual(want);
  });

  it("asks first with how many, invites them, says so, and reads the list again", async () => {
    await open("/customers?portal=never&q=dental&autopay=off", editor, never(34));
    expect(wrapper!.get(".bc-head button i").classes()).toContain("bi-send");
    await opens();
    expect(dialog().get(".modal-title").text()).toBe("Invite 34 customers to the portal?");
    expect(dialog().get(".modal-body").text()).toBe(
      "Each one's billing contact gets an email with a link to sign in: 34 emails go now.",
    );
    expect(footer().map((b) => b.text())).toEqual(["Cancel", "Send 34 invitations"]);
    expect(send().classes()).toContain("btn-primary");

    fetchMock.mockResolvedValueOnce(json({ invited: 34 }));
    fetchMock.mockResolvedValueOnce(json(never(0)));
    const hidden = once("hidden.bs.modal");
    await send().trigger("submit");
    await hidden;
    await flushPromises();
    expect(String(fetchMock.mock.calls[1]![0])).toBe("/api/v1/admin/customers/invitations");
    expect(fetchMock.mock.calls[1]![1]!.method).toBe("POST");
    expect(sent(1)).toEqual({ status: "", q: "dental", portal: "never", autopay: "off", count: 34 });
    expect(toasts()).toEqual(["34 invitations to the portal are on their way."]);
    expect(asked(2)).toBe("/api/v1/admin/customers?q=dental&portal=never&autopay=off&limit=50&offset=0");
    expect(acts()).toEqual(["Export", "New customer"]);
  });

  it("says they were invited after its window was closed while they were being invited", async () => {
    await open("/customers?portal=never", editor, never(34));
    await opens();
    let release: (r: Response) => void = () => {};
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (release = resolve)));
    await send().trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal");
    await footer()[0]!.trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    fetchMock.mockResolvedValueOnce(json(never(0)));
    release(json({ invited: 34 }));
    await flushPromises();
    expect(toasts()).toEqual(["34 invitations to the portal are on their way."]);
    expect(acts()).toEqual(["Export", "New customer"]);
  });

  it("says when the list has changed, invites nobody, and asks again from the list as it then stands", async () => {
    await open("/customers?status=owing&portal=never", editor, never(34));
    await opens();
    fetchMock.mockResolvedValueOnce(
      json({ error: "The list has changed: 36 customers now. Look again.", code: "conflict" }, 409),
    );
    fetchMock.mockResolvedValueOnce(json(never(36)));
    await send().trigger("submit");
    await flushPromises();
    expect(sent(1)).toEqual({ status: "owing", q: "", portal: "never", autopay: "", count: 34 });
    expect(dialog().get(".alert-danger").text()).toBe("The list has changed: 36 customers now. Look again.");
    expect(asked(2)).toBe("/api/v1/admin/customers?status=owing&portal=never&limit=50&offset=0");
    // The window still asks about the 34 it showed, and Send waits for it to be opened again.
    expect(dialog().get(".modal-title").text()).toBe("Invite 34 customers to the portal?");
    expect(send().attributes("disabled")).toBeDefined();
    expect(toasts()).toEqual([]);

    const hidden = once("hidden.bs.modal");
    await footer()[0]!.trigger("click");
    await hidden;
    await opens();
    expect(dialog().get(".modal-title").text()).toBe("Invite 36 customers to the portal?");
    expect(dialog().find(".alert-danger").exists()).toBe(false);
    expect(send().text()).toBe("Send 36 invitations");
    expect(send().attributes("disabled")).toBeUndefined();
  });

  it("says one customer in the singular", async () => {
    await open("/customers?portal=never", editor, never(1));
    await opens();
    expect(dialog().get(".modal-title").text()).toBe("Invite 1 customer to the portal?");
    expect(dialog().get(".modal-body").text()).toBe(
      "Their billing contact gets an email with a link to sign in: 1 email goes now.",
    );
    expect(send().text()).toBe("Send 1 invitation");
    fetchMock.mockResolvedValueOnce(json({ invited: 1 }));
    fetchMock.mockResolvedValueOnce(json(never(0)));
    const hidden = once("hidden.bs.modal");
    await send().trigger("submit");
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["1 invitation to the portal is on its way."]);
  });
});

describe("Customers' export", () => {
  let saved: () => Saved | null;
  beforeEach(() => {
    saved = catchDownloads();
  });

  // dental is Harbor as the export reads it: owing, some of it late, with some credit, a subscription and a card on
  // autopay, and a visit to the portal at midday, the same day wherever the tests run.
  const dental: Listed = {
    ...harborListed,
    credit: 2500,
    portal: { ...harborListed.portal, standing: "visited", at: "2026-12-04T12:00:00Z" },
    subscription: {
      id: 1,
      name: "Website care",
      status: "active",
      currency: "USD",
      amount: 95000,
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: "2024-09-01",
      paused_until: null,
      cancelled: { ends_on: "2026-12-31" },
      ended_on: null,
      more: 0,
    },
    autopay: {
      status: "on",
      method: { method: "card", brand: "visa", bank: "", last4: "4242", expires_in: null },
      failing: null,
    },
  };
  const HEAD =
    '\uFEFF"Customer","Contact","Email","Phone","Address","Address line 2","City","State or region","Postcode",' +
    '"Country","Currency","Terms (days)","Customer since","Subscription","Autopay","Portal","Balance","Overdue","Credit"';

  it("gives the list as it stands, its tab, search, filters and order, with each customer's main facts", async () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 20, 12), toFake: ["Date"] });
    await open("/customers?status=owing&q=dental&portal=visited&autopay=on&sort=newest");
    fetchMock.mockResolvedValueOnce(json(page({ items: [dental, juniperListed], total: 2, limit: 500 })));
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(asked(1)).toBe(
      "/api/v1/admin/customers?status=owing&q=dental&portal=visited&autopay=on&sort=newest&limit=500&offset=0",
    );
    expect(saved()!.name).toBe("customers-2026-12-20.csv");
    expect(await saved()!.lines()).toEqual([
      HEAD,
      '"Harbor & Pine Dental","Dana Whitfield","billing@harborpine.example","(207) 555-0186","88 Commercial Street",' +
        '"Suite 2","Portland","ME","04101","United States","USD","15","2026-12-07",' +
        '"$950.00 a month · Cancelled, ends Dec 31","Visa ••4242","Visited 2026-12-04","3607.50","1200.00","25.00"',
      '"Juniper Ridge Veterinary","","office@juniper.example","","","","","","","","USD","0","2026-12-07","","Off",' +
        '"Never signed in","0.00","0.00","0.00"',
      "",
    ]);
    expect(wrapper!.find(".alert").exists()).toBe(false);
  });

  it("reads every page, a customer added while it reads given once, and leaves the tab's own order out", async () => {
    await open("/customers?status=overdue&sort=balance");
    const many = Array.from({ length: 500 }, (_, i): Listed => ({ ...juniperListed, slug: `c${i}`, name: `C${i}` }));
    fetchMock.mockResolvedValueOnce(json(page({ items: many, total: 502, limit: 500 })));
    fetchMock.mockResolvedValueOnce(
      json(page({ items: [many[499]!, { ...dental, autopay: { status: "paused", method: null, failing: null } }] })),
    );
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect([asked(1), asked(2)]).toEqual([
      "/api/v1/admin/customers?status=overdue&limit=500&offset=0",
      "/api/v1/admin/customers?status=overdue&limit=500&offset=500",
    ]);
    const lines = await saved()!.lines();
    expect(lines).toHaveLength(1 + 501 + 1);
    expect(lines[500]!.startsWith('"C499",')).toBe(true);
    expect(lines[501]!.startsWith('"Harbor & Pine Dental",')).toBe(true);
    expect(lines[501]).toContain(',"Paused","Visited 2026-12-04",');
  });

  it("says when the list could not be read for it, and gives nothing", async () => {
    await open();
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved()).toBeNull();
    expect(wrapper!.get(".alert-danger").text()).toBe(
      "Couldn't reach the server. Check your connection and try again.",
    );
    expect(wrapper!.get<HTMLButtonElement>(".bc-head .bc-acts button").element.disabled).toBe(false);
  });
});
