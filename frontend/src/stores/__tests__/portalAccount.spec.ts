// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked } from "@/__tests__/answer";
import { owing, paid } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { usePortalAccountStore } from "@/stores/portalAccount";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("where the signed-in customer stands", () => {
  it("keeps what the server said", async () => {
    answer(fetchMock, { "GET /portal/overview": owing });
    const account = usePortalAccountStore();
    expect(account.overview).toBeNull();
    await account.load();
    expect(asked(fetchMock)).toEqual(["GET /portal/overview"]);
    expect(account.overview).toEqual(owing);
    expect(account.problem).toBe("");
  });

  it("says why the server did not answer, keeping what it said before, until it answers again", async () => {
    const account = usePortalAccountStore();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    answer(fetchMock, {
      "GET /portal/overview": () => json({ error: "Something went wrong.", code: "internal_error" }, 500),
    });
    await account.load();
    expect(account.problem).toBe("Something went wrong.");
    expect(account.overview).toEqual(owing);
    answer(fetchMock, { "GET /portal/overview": paid });
    await account.load();
    expect(account.problem).toBe("");
    expect(account.overview).toEqual(paid);
  });

  it("keeps the newest answer when an older one comes late, and its problem too", async () => {
    const account = usePortalAccountStore();
    let late: (r: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const first = account.load();
    answer(fetchMock, { "GET /portal/overview": paid });
    await account.load();
    late(json(owing));
    await first;
    expect(account.overview).toEqual(paid);

    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const failing = account.load();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    late(json({ error: "Something went wrong.", code: "internal_error" }, 500));
    await failing;
    expect(account.problem).toBe("");
  });

  it("forgets what was said on signing out, and an answer still coming with it", async () => {
    const account = usePortalAccountStore();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    let late: (r: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const coming = account.load();
    account.forget();
    late(json(paid));
    await coming;
    expect(account.overview).toBeNull();
    expect(account.problem).toBe("");
  });
});
