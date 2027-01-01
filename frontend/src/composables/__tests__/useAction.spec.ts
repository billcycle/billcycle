// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { ref } from "vue";

import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { ApiError } from "@/api/http";
import { useAction } from "@/composables/useAction";
import { en } from "@/content/locales/en";

// A call that is answered when the test says so.
function pending<T = void>(): { promise: Promise<T>; resolve: (value: T) => void; reject: (reason: unknown) => void } {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("an action", () => {
  it("is not busy, and has nothing to say, until it is run", () => {
    const { busy, error } = onPage(() => useAction(async () => undefined)).made;
    expect([busy.value, error.value]).toEqual([false, ""]);
  });

  it("is busy while the call goes on and not after it, and says it went well", async () => {
    const call = pending();
    const { run, busy, error } = onPage(() => useAction(() => call.promise)).made;
    const done = run();
    expect(busy.value).toBe(true);
    call.resolve();
    expect(await done).toBe(true);
    expect([busy.value, error.value]).toEqual([false, ""]);
  });

  it("says what the server said when it refused, says that it did not go well, and is not busy", async () => {
    const { run, busy, error } = onPage(() =>
      useAction(async () => {
        throw new ApiError(409, "There is already a product with that name.");
      }),
    ).made;
    expect(await run()).toBe(false);
    expect([busy.value, error.value]).toEqual([false, "There is already a product with that name."]);
    expect(notices()).toEqual([]);
  });

  it("says that the server could not be reached when it was not what refused", async () => {
    const { run, error } = onPage(() =>
      useAction(async () => {
        throw new TypeError("Failed to fetch");
      }),
    ).made;
    expect(await run()).toBe(false);
    expect(error.value).toBe(en.errors.unreachable);
  });

  it("clears what it said of the last run as the next one begins", async () => {
    const answers = [pending(), pending()];
    let asked = 0;
    const { run, error } = onPage(() => useAction(() => answers[asked++]!.promise)).made;
    const first = run();
    answers[0]!.reject(new ApiError(400, "no"));
    await first;
    expect(error.value).toBe("no");
    const second = run();
    expect(error.value).toBe("");
    answers[1]!.resolve();
    await second;
    expect(error.value).toBe("");
  });

  it("gives the call what it is run with", async () => {
    const seen: unknown[][] = [];
    const { run } = onPage(() =>
      useAction(async (number: string, copies: number) => {
        seen.push([number, copies]);
      }),
    ).made;
    expect(await run("INV-0007", 2)).toBe(true);
    expect(seen).toEqual([["INV-0007", 2]]);
  });

  it("says what went wrong in a notice too, once the window or the page that would say it has gone", async () => {
    const open = ref(true);
    const calls = [pending(), pending()];
    let asked = 0;
    const {
      made: { run, error },
      leave,
    } = onPage(() => useAction(() => calls[asked++]!.promise, { seen: open }));
    const first = run();
    open.value = false;
    calls[0]!.reject(new ApiError(409, "This invoice has been paid."));
    expect(await first).toBe(false);
    expect([error.value, notices()]).toEqual(["This invoice has been paid.", ["This invoice has been paid."]]);
    open.value = true;
    const second = run();
    leave();
    calls[1]!.reject(new ApiError(409, "This invoice has been voided."));
    expect(await second).toBe(false);
    expect(notices()).toEqual(["This invoice has been paid.", "This invoice has been voided."]);
  });
});
