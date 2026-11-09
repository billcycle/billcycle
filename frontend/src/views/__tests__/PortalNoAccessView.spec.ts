// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { jamie, nora, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";
import { leaveFor } from "@/utils/leave";
import PortalNoAccessView from "@/views/PortalNoAccessView.vue";

// Leaving the portal for admin is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  answer(fetchMock, {
    "GET /business": {},
    "DELETE /portal/sessions/current": () => new Response(null, { status: 204 }),
  });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.mocked(leaveFor).mockClear();
});

const Blank = { template: "<p>page</p>" };

// open shows the page at path for who is signed in, as the guard does for a role that does not open the page there,
// the business reached at email.
async function open(path: string, me: PortalSession, email = "billing@fjord.example") {
  usePortalSessionStore().me = me;
  useBusinessStore().facts = {
    name: "Fjord Works",
    email,
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  const router: Router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "portal-invoices", component: Blank, meta: { can: "invoices" } },
      { path: "/payments", name: "portal-payments", component: Blank, meta: { can: "payments" } },
      { path: "/payment-methods", name: "portal-methods", component: Blank, meta: { can: "methods" } },
      { path: "/sign-in", name: "portal-signin", component: Blank },
      { path: "/:pathMatch(.*)*", name: "portal-no-access", component: PortalNoAccessView },
    ],
  });
  await router.push({ name: "portal-no-access", params: { pathMatch: path.slice(1).split("/") } });
  wrapper = mount(PortalNoAccessView, { global: { plugins: [router] } });
  await flushPromises();
  return { w: wrapper, router };
}

const said = (w: VueWrapper) => w.findAll("p").map((p) => p.text());

describe("the portal's page for a role that does not open the page", () => {
  it("says who is signed in and for whom, what their sign-in allows and not, and who decides, as drawn", async () => {
    const { w, router } = await open("/payment-methods", jamie);
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(w.get("h1").text()).toBe("You can't open this page");
    expect(w.find(".bi-shield-lock").exists()).toBe(true);
    expect(said(w)).toEqual([
      "You're signed in as Jamie Cole for Harbor & Pine Dental. Your sign-in lets you see and pay invoices, but not " +
        "change payment methods.",
      "Dana Whitlock decides what each person can do. Ask Dana, or write to billing@fjord.example.",
    ]);
    expect(w.get("p b").text()).toBe("Jamie Cole");
    expect(w.get("a.btn-primary").text()).toBe("Go to invoices");
    expect(w.get("a.btn-primary").attributes("href")).toBe("/invoices");
    expect(w.get("button.btn-outline-secondary").text()).toBe("Sign out");
  });

  it("says what each role allows, and what the page asked for needs", async () => {
    const { w } = await open("/payments", nora);
    expect(said(w)[0]).toBe(
      "You're signed in as Dr. Nora Fields for Harbor & Pine Dental. Your sign-in lets you see invoices and quotes, " +
        "and approve or decline quotes, but not see payments and receipts.",
    );
  });

  it("names a contact known by their address, and leaves out what the business has not given", async () => {
    const byAddress = {
      ...jamie,
      contact: { name: "", first_name: "", email: "office@harborpine.example", firm: "" },
    };
    let { w } = await open("/payment-methods", byAddress, "");
    expect(said(w)[1]).toBe(
      "office@harborpine.example decides what each person can do. Ask office@harborpine.example.",
    );
    w.unmount();
    ({ w } = await open("/payment-methods", { ...jamie, contact: null }));
    expect(said(w)[1]).toBe("Write to billing@fjord.example to ask.");
    w.unmount();
    ({ w } = await open("/payment-methods", { ...jamie, contact: null }, ""));
    expect(said(w)).toHaveLength(1);
  });

  it("names somebody known by their address alone, and says who decides before the business's facts come", async () => {
    const byAddress = { ...jamie, person: { ...jamie.person, name: "", first_name: "" } };
    const { w } = await open("/payment-methods", byAddress);
    expect(w.get("p b").text()).toBe("jamie.cole@bookkeeping.example");
    useBusinessStore().facts = null;
    await flushPromises();
    expect(said(w)[1]).toBe("Dana Whitlock decides what each person can do. Ask Dana.");
  });

  it("signs out, even when the server cannot be told, and goes to sign-in", async () => {
    const { w, router } = await open("/payment-methods", jamie);
    await w.get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
    expect(usePortalSessionStore().me).toBeNull();
    expect(router.currentRoute.value.name).toBe("portal-signin");
    w.unmount();

    answer(fetchMock, {
      "DELETE /portal/sessions/current": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const again = await open("/payment-methods", jamie);
    await again.w.get("button").trigger("click");
    await flushPromises();
    expect(again.router.currentRoute.value.name).toBe("portal-signin");
  });

  it.each([
    ["", () => new Response(null, { status: 204 })],
    [", even when the server cannot be told", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("stops staff's view and goes back to admin, rather than signing anybody out%s", async (_, answered) => {
    answer(fetchMock, { "GET /business": {}, "DELETE /portal/sessions/current": answered });
    const { w } = await open("/payment-methods", { ...viewed, ...jamie, viewing: viewed.viewing });
    await w.get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
    expect(leaveFor).toHaveBeenCalledWith("/admin/customers/harbor-pine-dental");
    expect(usePortalSessionStore().me).not.toBeNull();
  });
});
