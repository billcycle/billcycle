// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Opened, Product, TaxBy } from "@/features/products/api";
import ProductModal from "@/features/products/components/ProductModal.vue";
import { useAdminSessionStore, type Permission } from "@/stores/adminSession";

import { care, renewal } from "./products";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each. Ask for it before
// what opens or closes the window.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = win()
    .findAll("label")
    .find((l) => l.text().replace(/\s*\*$/, "") === label || l.text().startsWith(`${label} (`));
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return win().find<HTMLInputElement>(`#${CSS.escape(found.attributes("for")!)}`);
}
// under is what is said under a field, in its column: its refusal, else its help.
const under = (label: string): string =>
  field(label)
    .element.closest("[class*=col]")!
    .querySelector(".invalid-feedback, .form-text")
    ?.textContent?.replace(/\s+/g, " ")
    .trim() ?? "";
const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());
const button = (label: string) =>
  win()
    .findAll(".modal-footer button")
    .find((b) => b.text() === label)!;

const editor: Permission[] = ["customers.read", "products.edit", "settings.read"];

// open opens the window on product, which no subscription bills unless it says how many do.
async function open(
  product: Product | Opened | null,
  o: { answers?: Answers; permissions?: Permission[]; taxBy?: TaxBy; currency?: string } = {},
) {
  useAdminSessionStore().me = { ...sam, permissions: o.permissions ?? editor };
  answer(fetchMock, o.answers ?? {});
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/products", name: "admin-products", component: { template: "<p>list</p>" } },
      { path: "/products/:slug", name: "admin-product", component: { template: "<p>product</p>" } },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: { template: "<p>taxes</p>" } },
    ],
  });
  await router.push("/products?kind=recurring");
  const permissions = o.permissions ?? editor;
  wrapper = mount(ProductModal, {
    props: {
      open: false,
      product: product && { subscriptions: 0, ...product },
      currency: o.currency ?? "USD",
      taxBy: o.taxBy ?? "location",
      canEdit: permissions.includes("products.edit"),
    },
    global: { plugins: [router] },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

async function submit(): Promise<void> {
  await win().get("form").trigger("submit");
  await flushPromises();
}

describe("a new product", () => {
  it("starts as a taxable product, priced in the business's currency, and adds it", async () => {
    const added = { ...care, slug: "it-hr", name: "IT support" };
    const w = await open(null, { answers: { "POST /admin/products": () => json(added, 201) } });
    expect(win().get(".modal-title").text()).toBe("New product");
    expect(document.activeElement).toBe(field("Name").element);
    expect((field("Kind").element as unknown as HTMLSelectElement).value).toBe("product");
    expect(win().get(".input-group-text").text()).toBe("$");
    expect(field("Price").element.value).toBe("");
    expect(under("Price")).toBe("");
    expect(under("Unit")).toBe("Printed after the quantity, such as 1 hour");
    expect(under("Description")).toBe("Printed under the line on invoices and quotes.");
    expect(footer()).toEqual(["Cancel", "Save product"]);

    await field("Name").setValue("IT support");
    await field("SKU").setValue("IT-HR");
    await field("Kind").setValue("time");
    await field("Unit").setValue(" hour ");
    expect(under("Unit")).toBe("Printed after the quantity: 1 hour");
    await field("Price").setValue("$125.5");
    await field("Tax").setValue("false");
    await field("Description").setValue("Remote or on site.");
    await submit();
    expect(sent(fetchMock, "POST /admin/products")).toEqual({
      name: "IT support",
      sku: "IT-HR",
      kind: "time",
      unit: " hour ",
      price: 12550,
      taxable: false,
      description: "Remote or on site.",
      subscriptions: false,
    });
    expect(w.emitted("saved")).toEqual([[added, true]]);
  });

  it("asks for a price it can read before sending anything", async () => {
    const w = await open(null);
    await field("Name").setValue("IT support");
    await submit();
    expect(under("Price")).toBe("A product needs a price: type 0 for one that costs nothing.");
    expect(field("Price").classes()).toContain("is-invalid");
    await field("Price").setValue("a lot");
    await submit();
    expect(under("Price")).toBe("Type the price as a number, such as 85.00.");
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.emitted("saved")).toBeUndefined();
  });

  it("writes the sign of a currency that is not the dollar", async () => {
    await open(null, { currency: "CAD" });
    expect(win().get(".input-group-text").text()).toBe("CA$");
  });

  it("starts afresh each time it opens", async () => {
    const w = await open(null);
    await field("Name").setValue("IT support");
    await submit();
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    expect(w.emitted("closed")).toHaveLength(1);
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(field("Name").element.value).toBe("");
    expect(under("Price")).toBe("");
  });
});

describe("changing a product", () => {
  it("shows it as it is kept, says the price it had while it changes, and saves it", async () => {
    const changed = { ...care, price: 8500 };
    const w = await open(care, { answers: { "PUT /admin/products/web-care": changed } });
    expect(win().get(".modal-title").text()).toBe("Edit Website care");
    expect(field("Name").element.value).toBe("Website care");
    expect(field("SKU").element.value).toBe("WEB-CARE");
    expect((field("Kind").element as unknown as HTMLSelectElement).value).toBe("recurring");
    expect(under("Unit")).toBe("Printed after the quantity: 1 month");
    expect(field("Price").element.value).toBe("79.00");
    expect(under("Price")).toBe("");
    expect((field("Tax").element as unknown as HTMLSelectElement).selectedOptions[0]!.text).toBe("Not taxable");
    expect(field("Description").element.value).toBe(care.description);
    expect(footer()).toEqual(["Archive", "Cancel", "Save product"]);

    await field("Price").setValue("85");
    expect(under("Price")).toBe("Was $79.00");
    await field("Price").setValue("79");
    expect(under("Price")).toBe("");
    await field("Price").setValue("85.00");
    await submit();
    expect(sent(fetchMock, "PUT /admin/products/web-care")).toMatchObject({ name: "Website care", price: 8500 });
    expect(w.emitted("saved")).toEqual([[changed, false]]);
  });

  it("asks whether the subscriptions that bill it change with a new price, and sends the answer", async () => {
    const w = await open({ ...care, subscriptions: 3 }, { answers: { "PUT /admin/products/web-care": care } });
    const box = () => win().find(".border.rounded.bg-body-tertiary");
    expect(box().exists()).toBe(false);
    await field("Price").setValue("85");
    expect(box().get("label").text()).toBe("Also change the 3 subscriptions that bill Website care");
    const help = box().get(".form-text");
    expect(help.text()).toBe(
      "Unticked, they keep $79.00, and only new lines use $85.00. Ticked, each changes from its next run, and the " +
        "customer is emailed first.",
    );
    const tick = box().get<HTMLInputElement>("input[type=checkbox]");
    expect(tick.element.checked).toBe(false);
    expect(tick.attributes("aria-describedby")).toBe(help.attributes("id"));
    await tick.setValue(true);
    await submit();
    expect(sent(fetchMock, "PUT /admin/products/web-care")).toMatchObject({ price: 8500, subscriptions: true });
    expect(w.emitted("saved")).toHaveLength(1);
  });

  it("asks of one in the singular, and answers no to what it no longer asks", async () => {
    await open({ ...care, subscriptions: 1 }, { answers: { "PUT /admin/products/web-care": care } });
    await field("Price").setValue("85");
    const box = () => win().find(".border.rounded.bg-body-tertiary");
    expect(box().get("label").text()).toBe("Also change the subscription that bills Website care");
    expect(box().get(".form-text").text()).toBe(
      "Unticked, it keeps $79.00, and only new lines use $85.00. Ticked, it changes from its next run, and its " +
        "customer is emailed first.",
    );
    await box().get("input[type=checkbox]").setValue(true);
    await field("Price").setValue("79");
    expect(box().exists()).toBe(false);
    await field("Description").setValue("Backups.");
    await submit();
    expect(sent(fetchMock, "PUT /admin/products/web-care")).toMatchObject({ price: 7900, subscriptions: false });
  });

  it("asks nothing of a product no subscription bills", async () => {
    await open(care);
    await field("Price").setValue("85");
    expect(under("Price")).toBe("Was $79.00");
    expect(win().find(".border.rounded.bg-body-tertiary").exists()).toBe(false);
  });

  it("says under the field which product has a name or a SKU, with the way to it", async () => {
    const clash =
      (field: string, slug: string, name: string, archived = false) =>
      () =>
        json(
          {
            error: archived ? `${name}, which is archived, has that SKU.` : "Another product is called that.",
            code: "conflict",
            details: { field, slug, name, archived },
          },
          409,
        );
    await open(care, { answers: { "PUT /admin/products/web-care": clash("name", "host-care", "Hosting & care") } });
    await field("Name").setValue("Hosting & care");
    await submit();
    expect(under("Name")).toBe("Another product is called that. Open Hosting & care");
    expect(win().get(".invalid-feedback a").attributes("href")).toBe("/products/host-care?kind=recurring");

    answer(fetchMock, { "PUT /admin/products/web-care": clash("sku", "domain-renewal", "Domain renewal", true) });
    await submit();
    expect(under("SKU")).toBe("Domain renewal, which is archived, has that SKU. Open Domain renewal");
    expect(under("Name")).toBe("");
  });

  it("names no other product when the clash is with this one, or says nothing of whom", async () => {
    await open(care, {
      answers: {
        "PUT /admin/products/web-care": () =>
          json({ error: "Another product is called that.", code: "conflict", details: { field: "name" } }, 409),
      },
    });
    await submit();
    expect(under("Name")).toBe("Another product is called that.");
    expect(win().find(".invalid-feedback a").exists()).toBe(false);
  });

  it("says a refusal of no field over the form, and what the server says of a field under it", async () => {
    await open(care, {
      answers: {
        "PUT /admin/products/web-care": () =>
          json({ error: "Another product was saved at the same moment. Save again.", code: "conflict" }, 409),
      },
    });
    await submit();
    expect(win().get(".alert-danger").text()).toBe("Another product was saved at the same moment. Save again.");
    for (const [name, label] of [
      ["kind", "Kind"],
      ["unit", "Unit"],
      ["description", "Description"],
    ] as const) {
      answer(fetchMock, {
        "PUT /admin/products/web-care": () =>
          json({ error: "That is too long.", code: "validation_failed", details: { field: name } }, 422),
      });
      await submit();
      expect(under(label)).toBe("That is too long.");
      expect(win().find(".alert-danger").exists()).toBe(false);
    }
  });

  it("archives it, as it is kept, and says why it could not", async () => {
    const archived = { ...care, archived_at: "2026-12-08T17:00:00Z" };
    const w = await open(care, {
      answers: {
        "PUT /admin/products/web-care/archive": () => json({ error: "The database is not answering." }, 503),
      },
    });
    await button("Archive").trigger("click");
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("The database is not answering.");
    answer(fetchMock, { "PUT /admin/products/web-care/archive": archived });
    await field("Name").setValue("Not saved");
    await button("Archive").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.startsWith("PUT"))).toEqual([
      "PUT /admin/products/web-care/archive",
      "PUT /admin/products/web-care/archive",
    ]);
    expect(w.emitted("archived")).toEqual([[archived]]);
  });

  it("brings an archived one back, saying when it was archived", async () => {
    const back = { ...renewal, archived_at: null };
    const w = await open(renewal, { answers: { "DELETE /admin/products/domain-renewal/archive": back } });
    expect(win().get(".alert-secondary").text()).toMatch(
      /^Archived on Dec 8(, 2026)?: it is off the price list, and the invoices it is on keep their lines\.$/,
    );
    expect(footer()).toEqual(["Bring back", "Cancel", "Save product"]);
    expect(under("Unit")).toBe("Printed after the quantity, such as 1 hour");
    await button("Bring back").trigger("click");
    await flushPromises();
    expect(w.emitted("restored")).toEqual([[back]]);
  });
});

describe("where a taxable product's rate comes from", () => {
  it("is where the customer is, by location, linked to Settings › Taxes for those who may see it", async () => {
    await open(care);
    expect(under("Tax")).toBe("The rate comes from where the customer is, as Settings › Taxes sets it.");
    expect(win().get(".form-text a").attributes("href")).toBe("/settings/taxes");
  });

  it("is the business's, at one rate, and not linked for those who may not see the settings", async () => {
    await open(care, { taxBy: "one_rate", permissions: ["customers.read", "products.edit"] });
    expect(under("Tax")).toBe("Taxed at the business’s rate, as Settings › Taxes sets it.");
    expect(win().find(".form-text a").exists()).toBe(false);
  });
});

describe("a product for a role that may not change it", () => {
  it("shows it by its name, changes nothing, and only closes", async () => {
    const w = await open(care, { permissions: ["customers.read"] });
    expect(win().get(".modal-title").text()).toBe("Website care");
    expect(win().get("fieldset").attributes("disabled")).toBeDefined();
    expect(document.activeElement).not.toBe(field("Name").element);
    expect(footer()).toEqual(["Close"]);
    await submit();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.emitted("saved")).toBeUndefined();
  });
});
