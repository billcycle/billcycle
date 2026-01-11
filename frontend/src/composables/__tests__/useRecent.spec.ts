// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import { useAdminSessionStore } from "@/stores/adminSession";

const recent = (): ApiError => new ApiError(403, "For this, type your password again.", "recent_sign_in_required");

describe("a change that may need the password typed lately", () => {
  it("goes ahead at once when the server takes it", async () => {
    const withRecent = useRecent();
    expect(await withRecent(() => Promise.resolve("added"))).toBe("added");
    expect(useAdminSessionStore().confirming).toBe(false);
  });

  it("asks for the password when the server wants it, and is made again once it is typed", async () => {
    const withRecent = useRecent();
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValueOnce(recent()).mockResolvedValueOnce("added");
    const done = withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    expect(await done).toBe("added");
    expect(change).toHaveBeenCalledTimes(2);
  });

  it("is not made when the password is put aside, and says what the server said", async () => {
    const withRecent = useRecent();
    const session = useAdminSessionStore();
    const change = vi.fn<() => Promise<string>>().mockRejectedValue(recent());
    const done = withRecent(change);
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await expect(done).rejects.toThrow("For this, type your password again.");
    expect(change).toHaveBeenCalledTimes(1);
  });

  it("passes any other refusal on without asking", async () => {
    const withRecent = useRecent();
    await expect(
      withRecent(() => Promise.reject(new ApiError(409, "The last Admin stays an Admin.", "conflict"))),
    ).rejects.toThrow("The last Admin stays an Admin.");
    expect(useAdminSessionStore().confirming).toBe(false);
  });
});
