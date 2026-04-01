// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import ReceiptLinkView from "@/features/links/ReceiptLinkView.vue";
import { useTitleStore } from "@/stores/title";
import { replaceWith } from "@/utils/leave";

vi.mock("@/utils/leave", () => ({ replaceWith: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(replaceWith).mockClear();
  vi.unstubAllGlobals();
});

const LINK = "/receipt-links/9-Rc4Tq1";
// What a link that has run out says of itself, as the server refuses it.
const expired = () =>
  json(
    {
      error: "This link to receipt RCT-2026-0415 has run out.",
      code: "link_expired",
      details: { number: "RCT-2026-0415", stopped_at: "2026-11-30T17:00:00Z", sent_to: "o•••e@harborpine.example" },
    },
    410,
  );

async function open(answers: Answers, at = "/r/9-Rc4Tq1"): Promise<Router> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>front</p>" } },
      { path: "/sign-in", name: "portal-signin", component: { template: "<p>Sign in</p>" } },
      { path: "/r/:token", name: "receipt-link", component: ReceiptLinkView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

describe("a receipt opened from its email", () => {
  it("sends the browser on to the receipt's PDF in its place, saying which receipt it opens meanwhile", async () => {
    await open({ [`GET ${LINK}`]: { number: "RCT-2026-0415" } });
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`]);
    expect(replaceWith).toHaveBeenCalledWith("/api/v1/receipt-links/9-Rc4Tq1/pdf");
    expect(useTitleStore().own).toBe("Receipt RCT-2026-0415");
    expect(wrapper!.get("h1").text()).toBe("Opening receipt RCT-2026-0415…");
    // Should the browser not go on by itself, the receipt is a click away.
    const pdf = wrapper!.get(".card .d-grid a.btn");
    expect(pdf.text()).toBe("Open the receipt");
    expect(pdf.attributes("href")).toBe("/api/v1/receipt-links/9-Rc4Tq1/pdf");
  });

  it("says when its link has run out, which receipt it opened and when, and leads to signing in", async () => {
    await open({ [`GET ${LINK}`]: expired });
    expect(replaceWith).not.toHaveBeenCalled();
    expect(useTitleStore().own).toBe("This link has expired");
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-warning-subtle");
    const said = wrapper!.findAll(".card-body > p").map((p) => p.text());
    expect(said[0]).toMatch(
      /^The link to receipt RCT-2026-0415 stopped working on (November 30|December 1), 2026\. Links in emails work for 90 days\.$/,
    );
    expect(wrapper!.get(".card-body > p b").text()).toBe("RCT-2026-0415");
    expect(said[1]).toBe(
      "The receipt is still there. Sign in to see your account, or ask whoever sent it for it again.",
    );
    const signIn = wrapper!.get(".card .d-grid a.btn");
    expect(signIn.text()).toBe("Sign in");
    expect(signIn.attributes("href")).toBe("/sign-in");
  });

  it("reads a refusal that does not say what it should as plainly as it can", async () => {
    await open({
      [`GET ${LINK}`]: () =>
        json({ error: "This link has expired.", code: "link_expired", details: { number: 4 } }, 410),
    });
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "The link to receipt  stopped working on . Links in emails work for 90 days.",
    );
  });

  it("is the not-found page, at the address asked for, for a link that opens nothing", async () => {
    const router = await open(
      { "GET /receipt-links/nope": () => json({ error: "There is no such link.", code: "not_found" }, 404) },
      "/r/nope?utm=mail#token=x",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/r/nope?utm=mail#token=x");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when the receipt could not be found", async () => {
    await open({
      [`GET ${LINK}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(useTitleStore().own).toBe("");
    expect(replaceWith).not.toHaveBeenCalled();
  });

  it("opens the receipt another link names, and leaves an answer for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /receipt-links/5-Zx9": { number: "RCT-2026-0416" },
    });
    await router.push("/r/5-Zx9");
    await flushPromises();
    first(json({ number: "RCT-2026-0415" }));
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("Opening receipt RCT-2026-0416…");
    expect(vi.mocked(replaceWith).mock.calls).toEqual([["/api/v1/receipt-links/5-Zx9/pdf"]]);
  });

  it("leaves a refusal for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /receipt-links/5-Zx9": { number: "RCT-2026-0416" },
    });
    await router.push("/r/5-Zx9");
    await flushPromises();
    first(expired());
    await flushPromises();
    expect(wrapper!.find(".bc-entry-icon.bg-warning-subtle").exists()).toBe(false);
    expect(wrapper!.get("h1").text()).toBe("Opening receipt RCT-2026-0416…");
  });
});
