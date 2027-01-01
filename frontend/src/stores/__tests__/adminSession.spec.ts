// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { watch } from "vue";

import { call } from "@/api/http";
import { json, lee, sam } from "@/__tests__/staff";
import { FIRST_RULES, stepFor, useAdminSessionStore, type Staff, type TwoStep } from "@/stores/adminSession";
import { useLanguageStore } from "@/stores/language";
import { setBusinessZone, timeOfDay } from "@/utils/dates";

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

  it("keeps how staff sign in as the server says it, and as BillCycle starts until it has", async () => {
    const session = useAdminSessionStore();
    expect(session.rules).toEqual(FIRST_RULES);
    expect(session.rules).toEqual({
      password_length: 12,
      refuse_common: true,
      idle_minutes: 60,
      session_minutes: 720,
      recent_minutes: 15,
      temporary_minutes: 1440,
    });
    const rules = { ...FIRST_RULES, password_length: 20, recent_minutes: 10 };
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam, rules })));
    await session.whoami();
    expect(session.rules).toEqual(rules);
    // An answer without them, as a test's may be, leaves them as they were.
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: sam }, 201)));
    await session.signIn("sortiz", "harbor-lantern-26-fig");
    expect(session.rules).toEqual(rules);
  });

  it("reads the session again once a page has changed how staff sign in", async () => {
    const session = useAdminSessionStore();
    const rules = { ...FIRST_RULES, refuse_common: false };
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: { ...sam, name: "Sam O." }, rules })));
    await session.reread();
    expect(fetchMock.mock.calls.map(([path, init]) => [String(path), init?.method ?? "GET"])).toEqual([
      ["/api/v1/admin/session", "GET"],
    ]);
    expect([session.me?.name, session.rules, session.known]).toEqual(["Sam O.", rules, true]);
  });

  it("has admin in the language they chose, and leaves it so once they sign out", async () => {
    const read = vi.spyOn(useLanguageStore(), "read").mockImplementation(() => undefined);
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: { ...sam, language: "pl" } })));
    const session = useAdminSessionStore();
    await session.whoami();
    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await session.signOut();
    expect(read.mock.calls).toEqual([[{ language: "pl", country: "" }]]);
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
    // A change answered once the session has ended makes nobody of it.
    session.forget(true);
    session.changed({ name: "Sam Ortiz" });
    expect(session.me).toBeNull();
  });

  it("sees times in the zone they chose, from the moment they are known until they are signed out", async () => {
    const moment = "2026-12-08T03:30:00Z";
    setBusinessZone("America/New_York");
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: { ...sam, time_zone: "America/Chicago" } })));
    const session = useAdminSessionStore();
    expect(timeOfDay(moment)).toBe("10:30 PM");
    // What waits on the same answer writes its times in it, though nothing has been drawn since.
    const heard: string[] = [];
    watch(
      () => session.me?.name,
      () => heard.push(timeOfDay(moment)),
      { flush: "sync" },
    );
    await session.whoami();
    expect(heard).toEqual(["9:30 PM"]);

    session.changed({ time_zone: "Asia/Kolkata" });
    expect(timeOfDay(moment)).toBe("9:00 AM");
    session.changed({ time_zone: "" });
    expect(timeOfDay(moment)).toBe("10:30 PM");
    session.changed({ time_zone: "Asia/Kolkata" });
    session.forget(true);
    expect(timeOfDay(moment)).toBe("10:30 PM");
  });

  it("is whoever chose a password in place of a temporary one, as themselves again", async () => {
    const session = useAdminSessionStore();
    session.me = lee;
    fetchMock.mockResolvedValue(json({ staff: { ...lee, must_choose_password: false } }));
    await session.choosePassword("harbor-lantern-26-fig");
    const [path, init] = fetchMock.mock.calls[0]!;
    expect([init!.method, path, JSON.parse(String(init!.body))]).toEqual([
      "PUT",
      "/api/v1/admin/first-password",
      { password: "harbor-lantern-26-fig" },
    ]);
    expect(session.me.must_choose_password).toBe(false);
  });
});

describe("two-step sign-in", () => {
  const two = (needs: TwoStep["needs"]): TwoStep => ({
    on: true,
    since: "2026-11-20T15:05:00Z",
    by: "Sam Ortiz",
    set_up: needs !== "set_up",
    backup_codes_left: 10,
    needs,
  });
  const as = (me: Staff, needs: TwoStep["needs"]): Staff => ({ ...me, two_step: two(needs) });

  it("takes the code, a backup code, or the set-up, and keeps who the server says is signed in", async () => {
    const session = useAdminSessionStore();
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: as(sam, "") }, 201)));
    await session.typeCode("482 913");
    await session.typeBackupCode("7kq2-m9xd");
    fetchMock.mockImplementation(() => Promise.resolve(json({ staff: as(sam, "") })));
    await session.finishTwoStep("sealed", "482913");
    expect(fetchMock.mock.calls.map(([path, init]) => [init!.method, path, JSON.parse(String(init!.body))])).toEqual([
      ["POST", "/api/v1/admin/sessions/current/codes", { code: "482 913" }],
      ["POST", "/api/v1/admin/sessions/current/backup-codes", { code: "7kq2-m9xd" }],
      ["PUT", "/api/v1/admin/two-step", { set_up: "sealed", code: "482913" }],
    ]);
    expect([session.me?.two_step.needs, session.known]).toEqual(["", true]);
  });

  it("asks for each step of signing in in the order the server does", () => {
    expect([
      stepFor(as(sam, "code")),
      stepFor(as(lee, "code")),
      stepFor(as(lee, "set_up")),
      stepFor(as(sam, "set_up")),
      stepFor(lee),
      stepFor(as(sam, "")),
      stepFor(sam),
    ]).toEqual(["admin-sign-in", "admin-sign-in", "admin-password", "admin-two-step", "admin-password", null, null]);
  });

  it("keeps new backup codes, for the profile to count", () => {
    const session = useAdminSessionStore();
    session.me = { ...as(sam, ""), two_step: { ...two(""), backup_codes_left: 0 } };
    session.changed({ two_step: two("") });
    expect(session.me.two_step.backup_codes_left).toBe(10);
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

describe("setting BillCycle up", () => {
  const empty = {
    required: true,
    closed: false,
    open_until: "2026-12-07T15:42:00Z",
    database: { engine: "sqlite", name: "billcycle.db", host: "" },
  };
  const setUp = { required: false, closed: false, open_until: null, database: null };
  const typed = {
    name: "Sam Ortiz",
    username: "SOrtiz",
    email: "sam@harborpine.example",
    password: "harbor-lantern-26-fig",
  };

  it("is asked of the server at every page until there is an account, and not after", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(empty)));
    const session = useAdminSessionStore();
    expect([await session.needsSetup(), await session.needsSetup()]).toEqual([true, true]);
    fetchMock.mockImplementation(() => Promise.resolve(json(setUp)));
    expect([await session.needsSetup(), await session.needsSetup()]).toEqual([false, false]);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual(Array(3).fill("/api/v1/admin/setup"));
  });

  it("makes the first Admin and signs in as them, by the username the server made", async () => {
    fetchMock.mockResolvedValueOnce(json({ username: "sortiz" }, 201)).mockResolvedValueOnce(json({ staff: sam }, 201));
    const session = useAdminSessionStore();
    session.setup = empty;
    expect((await session.setUp(typed)).username).toBe("sortiz");
    const asked = fetchMock.mock.calls.map(([path, init]) => [init!.method, path, JSON.parse(String(init!.body))]);
    expect(asked).toEqual([
      ["POST", "/api/v1/admin/setup", typed],
      ["POST", "/api/v1/admin/sessions", { username: "sortiz", password: "harbor-lantern-26-fig" }],
    ]);
    expect(session.me?.username).toBe("sortiz");
    // Set up, it is not asked again.
    expect(await session.needsSetup()).toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("signs nobody in when the server makes nobody", async () => {
    fetchMock.mockResolvedValueOnce(json({ error: "Setup has closed.", code: "setup_closed" }, 403));
    const session = useAdminSessionStore();
    session.setup = empty;
    await expect(session.setUp(typed)).rejects.toMatchObject({ code: "setup_closed" });
    expect([session.me, session.setup?.required]).toEqual([null, true]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
