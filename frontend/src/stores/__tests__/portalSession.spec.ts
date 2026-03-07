// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { call } from "@/api/http";
import { dana, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { usePortalSessionStore } from "@/stores/portalSession";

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
    });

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
