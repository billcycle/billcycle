// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import ProductsView from "@/features/products/ProductsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { care, page, renewal, workstation } from "./products";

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

const editor: Staff = { ...sam, permissions: ["customers.read", "products.edit"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
const admin: Staff = { ...sam, role: "admin", permissions: ["customers.read", "products.edit", "settings.server"] };

const Blank = { template: "<p>page</p>" };
const makeRouter = (): Router =>
  createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/products", name: "admin-products", component: ProductsView },
      { path: "/products/new", name: "admin-product-new", component: ProductsView },
      { path: "/products/:slug", name: "admin-product", component: ProductsView },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/data/csv", name: "admin-settings-data-csv", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: Blank },
    ],
  });

async function open(at = "/products", answers: Answers = {}, me: Staff = editor): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/products": page(), ...answers });
  const router = makeRouter();
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const shownNow = () => document.body.querySelector(".modal")?.classList.contains("show") ?? false;
const button = (label: string) =>
  win()
    .findAll(".modal-footer button")
    .find((b) => b.text() === label)!;
const lists = () => asked(fetchMock).filter((a) => a.startsWith("GET /admin/products?"));
const rows = () =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr
      .findAll("td")
      .map((td) => td.text().replace(/\s+/g, " ").trim())
      .join(" | "),
  );

describe("Products", () => {
  it("lists the price list by name, each product's kind, tax and price per unit", async () => {
    await open();
    expect(lists()).toEqual(["GET /admin/products?limit=50&offset=0"]);
    expect(wrapper!.find("h1").text()).toBe("Products");
    expect(wrapper!.find(".bc-sub").text()).toBe(
      "2 products and services · their prices fill in invoice and quote lines",
    );
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual(["Product", "Kind", "Tax", "Price"]);
    expect(rows()).toEqual([
      "Desktop workstation 7020HW-7020 | Product | Taxable | $620.00per each",
      "Website careWEB-CARE | Recurring | Not taxable | $79.00per month",
    ]);
    expect(wrapper!.find("tbody .badge .bi-box-seam").exists()).toBe(true);
    expect(wrapper!.find(".bc-head a").attributes("href")).toBe("/products/new");
    expect(wrapper!.find("tbody a").attributes("href")).toBe("/products/hw-7020");
  });

  it("offers an Admin Import CSV beside New product, which imports a CSV file of products", async () => {
    await open("/products", {}, admin);
    const links = wrapper!.findAll(".bc-head a");
    expect(links.map((a) => [a.text(), a.attributes("href"), a.classes().join(" ")])).toEqual([
      [
        "Import CSV",
        "/settings/data/csv?holds=products",
        "btn btn-outline-secondary d-inline-flex align-items-center gap-2",
      ],
      ["New product", "/products/new", "btn btn-primary d-inline-flex align-items-center gap-2"],
    ]);
    expect(links[0]!.find(".bi-upload").exists()).toBe(true);
    // Nobody else may import.
    wrapper!.unmount();
    await open();
    expect(wrapper!.find("[data-test=import-csv]").exists()).toBe(false);
  });

  it("has no New product for a role that may not add one, and says one product in the singular", async () => {
    await open(
      "/products",
      { "GET /admin/products": page({ items: [care], total: 1, counts: { all: 1, archived: 0 } }) },
      viewer,
    );
    expect(wrapper!.find(".bc-head a").exists()).toBe(false);
    expect(wrapper!.find(".bc-sub").text()).toBe("1 product or service · its price fills in invoice and quote lines");
  });

  it("puts the words typed in the address a moment after typing stops, and says how many matched", async () => {
    const router = await open();
    vi.useFakeTimers();
    answer(fetchMock, {
      "GET /admin/products": page(),
      "GET /admin/products?q=care&limit=50&offset=0": page({ items: [care], total: 1 }),
      "GET /admin/products?q=printer&limit=50&offset=0": page({ items: [], total: 0 }),
    });
    await wrapper!.find("input[type=search]").setValue(" care ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "care" });
    expect(lists().at(-1)).toBe("GET /admin/products?q=care&limit=50&offset=0");
    expect(wrapper!.find(".card .border-top").text()).toBe("1 product of 2 matches “care”, by name or SKU");
    await wrapper!.find("input[type=search]").setValue("printer");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(wrapper!.find("tbody").text()).toBe("No product matches “printer”.");
    await wrapper!.find("input[type=search]").setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
  });

  it("puts the words of an address it is sent back to in the box", async () => {
    const router = await open("/products?q=care");
    expect((wrapper!.find("input[type=search]").element as HTMLInputElement).value).toBe("care");
    await router.push("/products?q=hw");
    await flushPromises();
    expect((wrapper!.find("input[type=search]").element as HTMLInputElement).value).toBe("hw");
  });

  it("narrows the list to a kind, and lists the archived with the rest when asked", async () => {
    const router = await open();
    await wrapper!.find("select").setValue("time");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ kind: "time" });
    expect(lists().at(-1)).toBe("GET /admin/products?kind=time&limit=50&offset=0");
    answer(fetchMock, { "GET /admin/products": page({ items: [renewal, workstation, care], total: 3 }) });
    await wrapper!.find("input[type=checkbox]").setValue(true);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ kind: "time", archived: "1" });
    expect(lists().at(-1)).toBe("GET /admin/products?kind=time&archived=true&limit=50&offset=0");
    expect(rows()[0]).toBe("Domain renewalArchived | Recurring | Not taxable | $24.00");
    expect(wrapper!.find("tbody").text()).not.toContain("No product");
    await wrapper!.find("select").setValue("");
    await flushPromises();
    await wrapper!.find("input[type=checkbox]").setValue(false);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
  });

  it("takes a kind there is not in the address for every kind, and says when a filter finds nothing", async () => {
    await open("/products?kind=hardware", { "GET /admin/products": page({ items: [], total: 0 }) });
    expect(lists()).toEqual(["GET /admin/products?limit=50&offset=0"]);
    expect((wrapper!.find("select").element as HTMLSelectElement).value).toBe("");
    expect(wrapper!.find("tbody").text()).toBe("No product here. Try other filters.");
  });

  it("goes a page at a time, and back to the first when a filter changes", async () => {
    const many = page({ total: 120, counts: { all: 120, archived: 0 } });
    await open("/products", { "GET /admin/products": many });
    await wrapper!.find("button[aria-label='Next page']").trigger("click");
    await flushPromises();
    expect(lists().at(-1)).toBe("GET /admin/products?limit=50&offset=50");
    await wrapper!.find("select").setValue("service");
    await flushPromises();
    expect(lists().slice(2)).toEqual(["GET /admin/products?kind=service&limit=50&offset=0"]);
  });

  it("says how to begin when there are no products at all", async () => {
    await open("/products", { "GET /admin/products": page({ items: [], total: 0, counts: { all: 0, archived: 0 } }) });
    expect(wrapper!.text()).toContain("No products yet");
    expect(wrapper!.text()).toContain("Add what you sell, with its price, and invoice lines fill in from it.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-filters").exists()).toBe(false);
    expect(wrapper!.findAll("a[href='/products/new']")).toHaveLength(1);
    expect(wrapper!.find("[data-test=import-csv]").exists()).toBe(false);
  });

  it("offers an Admin Import CSV beside New product when there are no products", async () => {
    await open(
      "/products",
      { "GET /admin/products": page({ items: [], total: 0, counts: { all: 0, archived: 0 } }) },
      admin,
    );
    expect(wrapper!.find(".bc-head a").exists()).toBe(false);
    expect(
      wrapper!
        .find(".bc-empty")
        .findAll("a")
        .map((a) => [a.text(), a.attributes("href")]),
    ).toEqual([
      ["New product", "/products/new"],
      ["Import CSV", "/settings/data/csv?holds=products"],
    ]);
  });

  it("has nothing to add for a viewer when there are no products", async () => {
    await open(
      "/products",
      { "GET /admin/products": page({ items: [], total: 0, counts: { all: 0, archived: 0 } }) },
      viewer,
    );
    expect(wrapper!.find("a[href='/products/new']").exists()).toBe(false);
  });

  it("says when the list could not be read", async () => {
    await open("/products", { "GET /admin/products": () => json({ error: "The database is not answering." }, 503) });
    expect(wrapper!.find(".alert-danger").text()).toBe("The database is not answering.");
  });
});

describe("a product's window", () => {
  it("opens over the list at the product's address, marks its row, and goes back to the list as it was", async () => {
    const router = await open("/products?kind=recurring", { "GET /admin/products/web-care": care });
    const shown = once("shown.bs.modal");
    await wrapper!.findAll("tbody tr")[1]!.find("td.bc-money").trigger("click");
    await shown;
    expect(router.currentRoute.value.fullPath).toBe("/products/web-care?kind=recurring");
    expect(win().get(".modal-title").text()).toBe("Edit Website care");
    expect(wrapper!.findAll("tbody tr")[1]!.classes()).toContain("bc-picked");
    expect(useTitleStore().own).toBe("Website care");
    expect(useTitleStore().crumb).toBe("Products");
    const hidden = once("hidden.bs.modal");
    await button("Cancel").trigger("click");
    await hidden;
    expect(router.currentRoute.value.fullPath).toBe("/products?kind=recurring");
    expect(wrapper!.find("tr.bc-picked").exists()).toBe(false);
    expect(useTitleStore().own).toBe("");
  });

  it("opens straight from its address, and closes when the address goes back", async () => {
    const router = await open("/products/web-care", { "GET /admin/products/web-care": care });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    expect(win().get(".modal-title").text()).toBe("Edit Website care");
    const hidden = once("hidden.bs.modal");
    await router.push("/products");
    await hidden;
    expect(router.currentRoute.value.fullPath).toBe("/products");
  });

  it("saves a product, says so, reads the list again and goes back to it", async () => {
    const changed = { ...care, price: 8500 };
    const router = await open("/products/web-care", {
      "GET /admin/products/web-care": care,
      "PUT /admin/products/web-care": changed,
    });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await hidden;
    expect(sent(fetchMock, "PUT /admin/products/web-care")).toMatchObject({ price: 7900 });
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Saved Website care."]);
    expect(lists()).toHaveLength(2);
    expect(router.currentRoute.value.fullPath).toBe("/products");
  });

  it("adds a new product from New product, priced in the business's currency", async () => {
    const added = { ...care, slug: "it-hr", name: "IT support" };
    const router = await open("/products", { "POST /admin/products": () => json(added, 201) });
    const shown = once("shown.bs.modal");
    await wrapper!.find(".bc-head a").trigger("click");
    await shown;
    expect(router.currentRoute.value.name).toBe("admin-product-new");
    expect(win().get(".modal-title").text()).toBe("New product");
    win().get<HTMLInputElement>("input.form-control").setValue("IT support");
    win().get<HTMLInputElement>("input.text-end").setValue("125");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await hidden;
    expect(sent(fetchMock, "POST /admin/products")).toMatchObject({
      name: "IT support",
      price: 12500,
      kind: "product",
    });
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Added IT support."]);
    expect(router.currentRoute.value.name).toBe("admin-products");
  });

  it("stays open on the way from a new product to the product with the name typed", async () => {
    const router = await open("/products/new", {
      "POST /admin/products": () =>
        json(
          {
            error: "Another product is called that.",
            code: "conflict",
            details: { field: "name", slug: "web-care", name: "Website care", archived: false },
          },
          409,
        ),
      "GET /admin/products/web-care": care,
    });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    expect(useTitleStore().own).toBe("New product");
    win().get<HTMLInputElement>("input.form-control").setValue("website care");
    win().get<HTMLInputElement>("input.text-end").setValue("79");
    await win().get("form").trigger("submit");
    await flushPromises();
    let hides = 0;
    document.body.querySelector(".modal")!.addEventListener("hide.bs.modal", () => hides++);
    await win().get(".invalid-feedback a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/products/web-care");
    await vi.waitFor(() => expect(win().get(".modal-title").text()).toBe("Edit Website care"));
    expect(hides).toBe(0);
    expect(shownNow()).toBe(true);
  });

  it("archives a product, says how to bring it back, and goes back to the list", async () => {
    const archived = { ...care, archived_at: "2026-12-08T17:00:00Z" };
    const router = await open("/products/web-care", {
      "GET /admin/products/web-care": care,
      "PUT /admin/products/web-care/archive": archived,
    });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    const hidden = once("hidden.bs.modal");
    await button("Archive").trigger("click");
    await hidden;
    expect(useToastsStore().items.map((t) => [t.message, t.detail])).toEqual([
      ["Website care is archived.", "Show archived lists it, to bring it back."],
    ]);
    expect(router.currentRoute.value.fullPath).toBe("/products");
  });

  it("brings an archived product back, and keeps it open, with the subscriptions that bill it", async () => {
    const back = { ...renewal, archived_at: null };
    const router = await open("/products/domain-renewal?archived=1", {
      "GET /admin/products/domain-renewal": { ...renewal, subscriptions: 2 },
      "DELETE /admin/products/domain-renewal/archive": back,
    });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    await button("Bring back").trigger("click");
    await flushPromises();
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Domain renewal is back on the price list."]);
    expect(router.currentRoute.value.fullPath).toBe("/products/domain-renewal?archived=1");
    expect(win().find(".alert-secondary").exists()).toBe(false);
    expect(button("Archive")).toBeDefined();
    await win().get("input[inputmode=decimal]").setValue("30");
    expect(win().get(".bg-body-tertiary label").text()).toBe(
      "Also change the 2 subscriptions that bill Domain renewal",
    );
  });

  it("keeps what is typed in the form of an archived product that is brought back meanwhile", async () => {
    await open("/products/domain-renewal?archived=1", {
      "GET /admin/products/domain-renewal": { ...renewal, subscriptions: 2 },
      "DELETE /admin/products/domain-renewal/archive": { ...renewal, archived_at: null },
    });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    await win().get("input.form-control").setValue("Domain renewal, a year");
    await button("Bring back").trigger("click");
    await flushPromises();
    expect(win().find(".alert-secondary").exists()).toBe(false);
    expect(win().get<HTMLInputElement>("input.form-control").element.value).toBe("Domain renewal, a year");
  });

  // The window stays open as its address goes from one product to another, by the browser's Back or by a link to the
  // product with the name typed.
  it.each([
    ["saved", "Save product", "PUT /admin/products/web-care", care, "Saved Website care."],
    [
      "archived",
      "Archive",
      "PUT /admin/products/web-care/archive",
      { ...care, archived_at: "2026-12-08T17:00:00Z" },
      "Website care is archived. Show archived lists it, to bring it back.",
    ],
    [
      "brought back",
      "Bring back",
      "DELETE /admin/products/web-care/archive",
      care,
      "Website care is back on the price list.",
    ],
  ])("stays on the product opened since when the one before is %s late", async (_, label, call, answered, said) => {
    let late = held();
    const router = await open("/products/web-care", {
      "GET /admin/products/web-care": { ...care, archived_at: label === "Bring back" ? "2026-12-08T16:00:00Z" : null },
      "GET /admin/products/hw-7020": workstation,
      [call]: () => late.answer(),
    });
    const other = async (): Promise<void> => {
      await vi.waitFor(() => expect(shownNow()).toBe(true));
      await button(label).trigger(label === "Save product" ? "submit" : "click");
      await router.push("/products/hw-7020");
      await vi.waitFor(() => expect(win().get(".modal-title").text()).toBe("Edit Desktop workstation 7020"));
      await win().get("input.form-control").setValue("Desktop workstation 7030");
    };
    const typed = () => win().get<HTMLInputElement>("input.form-control").element.value;
    await other();
    await late.give(answered);
    expect(notices()).toEqual([said]);
    expect(router.currentRoute.value.fullPath).toBe("/products/hw-7020");
    expect(win().get(".modal-title").text()).toBe("Edit Desktop workstation 7020");
    expect(typed()).toBe("Desktop workstation 7030");

    late = held();
    await router.push("/products/web-care");
    await vi.waitFor(() => expect(win().get(".modal-title").text()).toBe("Edit Website care"));
    await other();
    await late.give(
      json({ error: "Another product was saved at the same moment. Save again.", code: "conflict" }, 409),
    );
    expect(notices().at(-1)).toBe("Website care Another product was saved at the same moment. Save again.");
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(typed()).toBe("Desktop workstation 7030");
  });

  it("leaves the next new product open when the one before is added late", async () => {
    const late = held();
    const router = await open("/products/new", { "POST /admin/products": () => late.answer() });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    await win().get("input.form-control").setValue("IT support");
    await win().get("input.text-end").setValue("125");
    await win().get("form").trigger("submit");
    const hidden = once("hidden.bs.modal");
    await button("Cancel").trigger("click");
    await hidden;
    const shown = once("shown.bs.modal");
    await router.push("/products/new");
    await shown;
    await win().get("input.form-control").setValue("Cabling");
    await late.give(json({ ...care, slug: "it-hr", name: "IT support" }, 201));
    expect(notices()).toEqual(["Added IT support."]);
    expect(router.currentRoute.value.fullPath).toBe("/products/new");
    expect(win().get<HTMLInputElement>("input.form-control").element.value).toBe("Cabling");
  });

  it.each([
    ["IT support", "Another product is called that.", "IT support Another product is called that."],
    ["", "A product needs a name.", "New product A product needs a name."],
  ])("says why a new product was refused once its window is closed, by the name typed: %o", async (name, why, said) => {
    const late = held();
    await open("/products/new", { "POST /admin/products": () => late.answer() });
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    await win().get("input.form-control").setValue(name);
    await win().get("input.text-end").setValue("125");
    await win().get("form").trigger("submit");
    const hidden = once("hidden.bs.modal");
    await button("Cancel").trigger("click");
    await hidden;
    await late.give(json({ error: why, code: "validation_failed", details: { field: "name" } }, 422));
    expect(notices()).toEqual([said]);
  });

  it("is the not-found page for a product nobody has", async () => {
    const router = await open("/products/nothing", {
      "GET /admin/products/nothing": () => json({ error: 'There is no product "nothing".', code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/products/nothing");
  });

  it("says when a product could not be read, and opens no window", async () => {
    await open("/products/web-care", {
      "GET /admin/products/web-care": () => json({ error: "The database is not answering." }, 503),
    });
    expect(wrapper!.find(".alert-danger").text()).toBe("The database is not answering.");
    expect(shownNow()).toBe(false);
  });

  it("keeps only the product the address names last, when it changes while one is read", async () => {
    let release: (r: Response) => void = () => {};
    answer(fetchMock, {
      "GET /admin/products": page(),
      "GET /admin/products/web-care": () => new Promise<Response>((r) => (release = r)) as unknown as Response,
      "GET /admin/products/hw-7020": workstation,
    });
    useAdminSessionStore().me = editor;
    const router = makeRouter();
    await router.push("/products/web-care");
    wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
    await flushPromises();
    await router.push("/products/hw-7020");
    await vi.waitFor(() => expect(shownNow()).toBe(true));
    release(json(care));
    await flushPromises();
    expect(win().get(".modal-title").text()).toBe("Edit Desktop workstation 7020");
  });
});
