// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { call } from "@/api/http";
import { json, sam } from "@/__tests__/staff";
import { useAdminSessionStore } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const unauthorized = (): Promise<Response> =>
  Promise.resolve(json({ error: "Sign in to go on.", code: "unauthorized" }, 401));

describe("who is signed in to admin", () => {
  it("is asked of the server once, however many ask at once, and answered from memory after", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam })));
    const session = useAdminSessionStore();
    const [a, b] = await Promise.all([session.whoami(), session.whoami()]);
    expect([a?.username, b?.username]).toEqual(["sortiz", "sortiz"]);
    expect((await session.whoami())?.username).toBe("sortiz");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/session");
  });

  it("is nobody when the server says nobody is, and the server is not asked again", async () => {
    fetchMock.mockImplementation(unauthorized);
    const session = useAdminSessionStore();
    expect(await session.whoami()).toBeNull();
    expect(await session.whoami()).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("is not settled by a server that cannot be reached, which is asked again", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const session = useAdminSessionStore();
    await expect(session.whoami()).rejects.toThrow();
    expect(session.known).toBe(false);
  });

  it("is whoever signs in, and nobody once they sign out, which they did themselves", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam }, 201)));
    const session = useAdminSessionStore();
    await session.signIn("sortiz", "harbor-lantern-26-fig");
    expect(JSON.parse(fetchMock.mock.calls[0]![1]!.body as string)).toEqual({
      username: "sortiz",
      password: "harbor-lantern-26-fig",
    });
    expect(session.can("settings.team")).toBe(true);
    expect(session.can("payments.refund")).toBe(false);

    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.signOut();
    expect([session.me, session.ended]).toEqual([null, false]);
    expect(session.can("settings.team")).toBe(false);
  });

  it("is forgotten when any of admin's calls is answered 401, which the server did, and not for the portal's", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam }, 201)));
    const session = useAdminSessionStore();
    await session.signIn("sortiz", "harbor-lantern-26-fig");

    fetchMock.mockImplementation(unauthorized);
    await call("GET", "/portal/invoices").catch(() => undefined);
    expect(session.me?.username).toBe("sortiz");
    await call("GET", "/admin/team").catch(() => undefined);
    expect([session.me, session.ended]).toEqual([null, true]);
  });

  it("keeps what a page changed of the person, for the bar to say", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam }, 201)));
    const session = useAdminSessionStore();
    await session.signIn("sortiz", "harbor-lantern-26-fig");
    session.changed({ name: "Sam Ortiz-Reyes" });
    expect(session.me?.name).toBe("Sam Ortiz-Reyes");
  });
});

describe("the password asked for again", () => {
  it("is answered once, with whether it was typed, and closes", async () => {
    const session = useAdminSessionStore();
    const asked = session.askForPassword();
    expect(session.confirming).toBe(true);
    session.answered(true);
    expect(await asked).toBe(true);
    expect(session.confirming).toBe(false);
  });

  it("is put aside when the session ends while it is asked", async () => {
    const session = useAdminSessionStore();
    const asked = session.askForPassword();
    session.forget(true);
    expect(await asked).toBe(false);
  });
});
