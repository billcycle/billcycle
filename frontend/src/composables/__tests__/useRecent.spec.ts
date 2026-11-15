// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { onPage } from "@/__tests__/onPage";
import { sam } from "@/__tests__/staff";
import { ApiError } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import { useAdminSessionStore } from "@/stores/adminSession";

const recent = (): ApiError => new ApiError(403, "For this, type your password again.", "recent_sign_in_required");

describe("a change that may need the password typed lately", () => {
  it("goes ahead at once when the server takes it", async () => {
    const { withRecent } = onPage(useRecent).made;
    expect(await withRecent(() => Promise.resolve("added"))).toBe("added");
    expect(useAdminSessionStore().confirming).toBe(false);
  });

  it("asks for the password when the server wants it, and is made again once it is typed", async () => {
    const { withRecent } = onPage(useRecent).made;
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValueOnce(recent()).mockResolvedValueOnce("added");
    const done = withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    expect(await done).toBe("added");
    expect(change).toHaveBeenCalledTimes(2);
  });

  it("is not made when the password is put aside, and says what the server said", async () => {
    const { withRecent } = onPage(useRecent).made;
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValue(recent());
    const done = withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await expect(done).rejects.toThrow("For this, type your password again.");
    expect(change).toHaveBeenCalledTimes(1);
  });

  it("is not made when the page that asks is left before the password is typed, and says what the server said", async () => {
    const { made, leave } = onPage(useRecent);
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValue(recent());
    const done = made.withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    leave();
    expect(session.confirming).toBe(false);
    await expect(done).rejects.toThrow("For this, type your password again.");
    expect(change).toHaveBeenCalledTimes(1);
  });

  it("asks nothing over the page the person has gone on to by the time the server wants the password", async () => {
    const { made, leave } = onPage(useRecent);
    let refuse!: (why: unknown) => void;
    const done = made.withRecent(() => new Promise<string>((_, no) => (refuse = no)));
    leave();
    refuse(recent());
    await expect(done).rejects.toThrow("For this, type your password again.");
    expect(useAdminSessionStore().confirming).toBe(false);
  });

  it("leaves the question of the next page open as a page whose own was answered goes", async () => {
    const before = onPage(useRecent);
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValueOnce(recent()).mockResolvedValueOnce("added");
    const done = before.made.withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await done;
    void onPage(useRecent).made.withRecent(vi.fn<() => Promise<string>>().mockRejectedValue(recent())).catch(vi.fn());
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    before.leave();
    expect(session.confirming).toBe(true);
  });

  it("passes any other refusal on without asking", async () => {
    const { withRecent } = onPage(useRecent).made;
    await expect(
      withRecent(() => Promise.reject(new ApiError(409, "The last Admin stays an Admin.", "conflict"))),
    ).rejects.toThrow("The last Admin stays an Admin.");
    expect(useAdminSessionStore().confirming).toBe(false);
  });
});

describe("something the password is asked for first", () => {
  it("goes ahead at once while the password was typed lately", async () => {
    const session = useAdminSessionStore();
    session.me = { ...sam, recent_until: new Date(Date.now() + 60_000).toISOString() };
    expect(await onPage(useRecent).made.typedLately()).toBe(true);
    expect(session.confirming).toBe(false);
  });

  it.each([
    ["was typed too long ago", new Date(0).toISOString()],
    ["was not typed in this session", null],
  ])("waits for the password when it %s, and does not go ahead without it", async (_, recent_until) => {
    const session = useAdminSessionStore();
    session.me = { ...sam, recent_until };
    const { made, leave } = onPage(useRecent);
    const typed = made.typedLately();
    expect(session.confirming).toBe(true);
    session.answered(true);
    expect(await typed).toBe(true);

    const left = made.typedLately();
    leave();
    expect(await left).toBe(false);
    expect(session.confirming).toBe(false);
  });
});
