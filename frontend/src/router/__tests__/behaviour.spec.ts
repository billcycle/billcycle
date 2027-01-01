// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type RouteLocationNormalizedLoaded, type Router } from "vue-router";

import { focusTheContent, scrollBehavior } from "@/router/behaviour";

afterEach(() => {
  document.body.innerHTML = "";
  vi.useRealTimers();
});

const at = (path: string, hash = "") => ({ path, hash }) as RouteLocationNormalizedLoaded;

describe("where a page is scrolled to", () => {
  it("is its top when it is arrived at, at once", () => {
    expect(scrollBehavior(at("/customers"), at("/invoices"), null)).toEqual({ top: 0, behavior: "instant" });
  });

  it("is where it was left when it is gone back to, whatever its address names", () => {
    const left = { left: 0, top: 640 };
    expect(scrollBehavior(at("/customers", "#notes"), at("/invoices"), left)).toBe(left);
  });

  it("is where it is when only the query changes, as a filter or a list's next page does", () => {
    expect(scrollBehavior(at("/customers"), at("/customers"), null)).toBe(false);
  });

  // A link from an email carries its token after the #, which names no place on the page.
  it("is its top when what follows the # is a token, not a place", () => {
    expect(scrollBehavior(at("/reset", "#token=abc"), at("/"), null)).toEqual({ top: 0, behavior: "instant" });
  });

  it("is the place the address names, once the page has drawn it", async () => {
    vi.useFakeTimers();
    const said = vi.fn();
    void Promise.resolve(scrollBehavior(at("/profile", "#backup-codes"), at("/"), null)).then(said);
    await vi.advanceTimersByTimeAsync(400);
    expect(said).not.toHaveBeenCalled();

    document.body.innerHTML = '<section id="backup-codes"></section>';
    await vi.advanceTimersByTimeAsync(50);
    expect(said).toHaveBeenCalledWith({ el: "#backup-codes" });
  });

  it("is its top after a second when the page never draws the place", async () => {
    vi.useFakeTimers();
    const said = vi.fn();
    void Promise.resolve(scrollBehavior(at("/profile", "#nothing"), at("/"), null)).then(said);
    await vi.advanceTimersByTimeAsync(1000);
    expect(said).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(100);
    expect(said).toHaveBeenCalledWith({ top: 0 });
  });
});

describe("where the keyboard is once a page has opened", () => {
  const Blank = { template: "<p>page</p>" };
  let router: Router;

  // The page's content, with a field in it, below a link and the search box of the frame round it.
  beforeEach(() => {
    document.body.innerHTML = `
      <a id="link" href="/customers">Customers</a>
      <form role="search"><input id="q" /></form>
      <main id="main" tabindex="-1"><input id="name" /></main>`;
    router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/", component: Blank },
        { path: "/customers", component: Blank },
        { path: "/closed", component: Blank, beforeEnter: () => false },
      ],
    });
    focusTheContent(router);
  });
  const focus = (id: string) => document.getElementById(id)!.focus();
  const focused = () => document.activeElement?.id;

  it("is on the page's content, not on the link that led there", async () => {
    await router.push("/");
    focus("link");
    await router.push("/customers");
    await flushPromises();
    expect(focused()).toBe("main");
  });

  it("is where the page put it, as a form does with its first field", async () => {
    await router.push("/");
    focus("name");
    await router.push("/customers");
    await flushPromises();
    expect(focused()).toBe("name");
  });

  it("is still in the search box while somebody is typing there", async () => {
    await router.push("/");
    focus("q");
    await router.push("/customers");
    await flushPromises();
    expect(focused()).toBe("q");
  });

  it.each([
    ["the first page of a visit opens", "/customers", undefined],
    ["only the query changes", "/customers?status=owing", "/customers"],
    ["the page asked for does not open", "/closed", "/customers"],
  ])("is left alone when %s", async (_, to, from) => {
    if (from) {
      await router.push(from);
    }
    focus("link");
    await router.push(to);
    await flushPromises();
    expect(focused()).toBe("link");
  });

  it("is left alone on a page with no content marked as its main region", async () => {
    await router.push("/");
    document.getElementById("main")!.remove();
    focus("link");
    await router.push("/customers");
    await flushPromises();
    expect(focused()).toBe("link");
  });
});
