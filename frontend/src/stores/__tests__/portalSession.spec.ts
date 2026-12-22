// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { call } from "@/api/http";
import { dana, jamie, jamiesAccounts, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { useLanguageStore } from "@/stores/language";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const unauthorized = (): Promise<Response> =>
  Promise.resolve(json({ error: "Sign in to go on.", code: "unauthorized" }, 401));

describe("who is signed in to the portal", () => {
  it("is asked of the server once, however many ask at once, and answered from memory after", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(dana)));
    const session = usePortalSessionStore();
    const [a, b] = await Promise.all([session.whoami(), session.whoami()]);
    expect([a?.person.name, b?.person.name]).toEqual(["Dana Whitlock", "Dana Whitlock"]);
    expect((await session.whoami())?.customer.name).toBe("Harbor & Pine Dental");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/portal/session");
  });

  it("has the portal in their language, the one they last wrote in Company details, and leaves it so after", async () => {
    const language = useLanguageStore();
    const read = vi.spyOn(language, "read").mockImplementation(() => undefined);
    const choose = vi.spyOn(language, "choose").mockResolvedValue(undefined);
    const customer = { ...dana.customer, language: "de", country: "AT" };
    fetchMock.mockImplementation(() => Promise.resolve(json({ ...dana, customer })));
    const session = usePortalSessionStore();
    session.written("fr");
    expect(choose).not.toHaveBeenCalled();
    await session.whoami();
    expect(read.mock.lastCall).toEqual([expect.objectContaining({ language: "de", country: "AT" })]);
    session.written("fr");
    expect(read.mock.lastCall).toEqual([expect.objectContaining({ language: "fr", country: "AT" })]);
    expect(choose.mock.calls).toEqual([[""]]);
    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.signOut();
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("is nobody when the server says nobody is, and the server is not asked again", async () => {
    fetchMock.mockImplementation(unauthorized);
    const session = usePortalSessionStore();
    expect(await session.whoami()).toBeNull();
    expect(await session.whoami()).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("is not settled by a server that cannot be reached, which is asked again", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const session = usePortalSessionStore();
    await expect(session.whoami()).rejects.toThrow();
    expect(session.known).toBe(false);
  });

  it("is whoever signs in with a link or a password, and nobody once they sign out", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(dana, 201)));
    const session = usePortalSessionStore();
    await session.signInWithLink("a-token-from-the-link");
    expect(JSON.parse(fetchMock.mock.calls[0]![1]!.body as string)).toEqual({ token: "a-token-from-the-link" });
    expect(session.me?.person.email).toBe("office@harborpine.example");
    await session.signInWithPassword("office@harborpine.example", "harbor-pine-front-desk");
    expect(JSON.parse(fetchMock.mock.calls[1]![1]!.body as string)).toEqual({
      email: "office@harborpine.example",
      password: "harbor-pine-front-desk",
      remember: false,
    });
    // Ticked "Keep me signed in on this device", it says so.
    await session.signInWithPassword("office@harborpine.example", "harbor-pine-front-desk", true);
    expect(JSON.parse(fetchMock.mock.calls[2]![1]!.body as string)).toMatchObject({ remember: true });

    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.signOut();
    expect(fetchMock.mock.calls.at(-1)![1]!.method).toBe("DELETE");
    expect([session.me, session.ended]).toEqual([null, false]);
  });

  it("is nobody after signing out even when the server cannot be told", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(dana, 201)));
    const session = usePortalSessionStore();
    await session.signInWithLink("a-token-from-the-link");
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(session.signOut()).rejects.toThrow();
    expect(session.me).toBeNull();
  });

  it("stops staff's view without forgetting it, the page going back to admin rather than to the sign-in", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(viewed)));
    const session = usePortalSessionStore();
    expect((await session.whoami())?.viewing?.back).toBe("/admin/customers/harbor-pine-dental");
    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.stopViewing();
    expect(fetchMock.mock.calls.at(-1)![0]).toBe("/api/v1/portal/sessions/current");
    expect(fetchMock.mock.calls.at(-1)![1]!.method).toBe("DELETE");
    expect(session.me).toEqual(viewed);
  });

  it("asks afresh who is looking once a view admin handed over is opened", async () => {
    const back = "https://admin.fjord.example/customers/harbor-pine-dental";
    const viewed = { ...dana, viewing: { back, ends_at: "2026-12-28T17:00:00Z" } };
    fetchMock.mockImplementation(() => Promise.resolve(json(jamie)));
    const session = usePortalSessionStore();
    await session.whoami();
    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.openView("a-ticket");
    expect(fetchMock.mock.calls.at(-1)![0]).toBe("/api/v1/portal/views");
    expect(fetchMock.mock.calls.at(-1)![1]).toMatchObject({ method: "POST", body: '{"ticket":"a-ticket"}' });
    expect([session.me, session.known]).toEqual([null, false]);
    fetchMock.mockImplementation(() => Promise.resolve(json(viewed)));
    expect((await session.whoami())?.viewing?.back).toBe(back);
  });

  it("names the customer by the name saved in Company details, once somebody is signed in", async () => {
    const session = usePortalSessionStore();
    session.renamed("Harbor & Pine Family Dental");
    expect(session.me).toBeNull();
    fetchMock.mockImplementation(() => Promise.resolve(json(dana, 201)));
    await session.signInWithLink("a-token-from-the-link");
    session.renamed("Harbor & Pine Family Dental");
    expect(session.me?.customer.name).toBe("Harbor & Pine Family Dental");
    expect(dana.customer.name).toBe("Harbor & Pine Dental");
  });

  it("says what the person may do at the customer open, and nothing while nobody is signed in", async () => {
    const session = usePortalSessionStore();
    expect(session.can("invoices")).toBe(false);
    fetchMock.mockImplementation(() => Promise.resolve(json(jamie)));
    await session.whoami();
    expect([session.can("invoices"), session.can("pay"), session.can("methods"), session.can("quotes")]).toEqual([
      true,
      true,
      false,
      false,
    ]);
  });

  it("says where a sign-in goes on to: the page a link opens, or Choose an account first", async () => {
    const session = usePortalSessionStore();
    fetchMock.mockImplementation(() => Promise.resolve(json({ ...jamie, opens: "", choose: true }, 201)));
    expect(await session.signInWithPassword("jamie.cole@bookkeeping.example", "cole-books")).toEqual({
      opens: "",
      choose: true,
    });
    expect(session.me).toEqual(jamie);
    fetchMock.mockImplementation(() => Promise.resolve(json({ ...dana, opens: "/subscriptions/7" }, 201)));
    expect(await session.signInWithLink("an-autopay-link")).toEqual({ opens: "/subscriptions/7", choose: false });
    fetchMock.mockImplementation(() => Promise.resolve(json(dana, 201)));
    expect(await session.signInWithLink("a-token")).toEqual({ opens: "", choose: false });
  });

  it("lists the customers the person signs in for, switches to one, and forgets them on signing out", async () => {
    const session = usePortalSessionStore();
    fetchMock.mockImplementation(() => Promise.resolve(json({ items: jamiesAccounts })));
    expect(await session.loadAccounts()).toEqual(jamiesAccounts);
    expect(fetchMock.mock.calls.at(-1)![0]).toBe("/api/v1/portal/accounts");

    const bluebird: PortalSession = {
      ...jamie,
      customer: { ...jamie.customer, slug: "bluebird-bakery", name: "Bluebird Bakery" },
    };
    fetchMock.mockImplementation(() => Promise.resolve(json(bluebird)));
    expect((await session.switchTo("bluebird-bakery")).customer.name).toBe("Bluebird Bakery");
    expect(fetchMock.mock.calls.at(-1)![0]).toBe("/api/v1/portal/session/customer");
    expect(fetchMock.mock.calls.at(-1)![1]!.method).toBe("PUT");
    expect(JSON.parse(fetchMock.mock.calls.at(-1)![1]!.body as string)).toEqual({ slug: "bluebird-bakery" });
    expect(session.me).toEqual(bluebird);
    expect(session.accounts!.filter((a) => a.open).map((a) => a.slug)).toEqual(["bluebird-bakery"]);

    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.signOut();
    expect(session.accounts).toBeNull();

    // A switch made before the list was asked for has no list to mark.
    fetchMock.mockImplementation(() => Promise.resolve(json(bluebird)));
    await session.switchTo("bluebird-bakery");
    expect([session.me?.customer.slug, session.accounts]).toEqual(["bluebird-bakery", null]);
  });

  it("is forgotten when any of the portal's calls is answered 401, which the server did, and not for admin's", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(dana, 201)));
    const session = usePortalSessionStore();
    await session.signInWithLink("a-token-from-the-link");

    fetchMock.mockImplementation(unauthorized);
    await call("GET", "/admin/team").catch(() => undefined);
    expect(session.me?.person.name).toBe("Dana Whitlock");
    await call("GET", "/portal/overview").catch(() => undefined);
    expect([session.me, session.ended]).toEqual([null, true]);
  });
});
