// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { ApiError } from "@/api/http";
import { useLoad } from "@/composables/useLoad";
import { en } from "@/content/locales/en";

// A read that is answered when the test says so.
function pending<T>(): { promise: Promise<T>; resolve: (value: T) => void; reject: (reason: unknown) => void } {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("a read", () => {
  it("has read nothing, and has nothing to say, until it is asked", () => {
    const { data, error } = useLoad(async () => ["INV-0001"]);
    expect([data.value, error.value]).toEqual([null, ""]);
  });

  it("keeps what it read", async () => {
    const { data, error, load } = useLoad(async () => ["INV-0001", "INV-0002"]);
    await load();
    expect([data.value, error.value]).toEqual([["INV-0001", "INV-0002"], ""]);
  });

  it("says what the server said when it refused, and has read nothing", async () => {
    const { data, error, load } = useLoad(async (): Promise<string[]> => {
      throw new ApiError(403, "Viewers cannot see payments.");
    });
    await load();
    expect([data.value, error.value]).toEqual([null, "Viewers cannot see payments."]);
  });

  it("says that the server could not be reached when it was not what refused", async () => {
    const { error, load } = useLoad(async (): Promise<string[]> => {
      throw new TypeError("Failed to fetch");
    });
    await load();
    expect(error.value).toBe(en.errors.unreachable);
  });

  it("keeps what it had when a later read fails, says so, and says nothing once one goes well again", async () => {
    let fail = false;
    const { data, error, load } = useLoad(async () => {
      if (fail) {
        throw new ApiError(500, "The server is unwell.");
      }
      return ["INV-0001"];
    });
    await load();
    fail = true;
    await load();
    expect([data.value, error.value]).toEqual([["INV-0001"], "The server is unwell."]);
    fail = false;
    await load();
    expect([data.value, error.value]).toEqual([["INV-0001"], ""]);
  });

  it("keeps the answer to the last read asked for, when the answers come back the other way round", async () => {
    const answers = [pending<string>(), pending<string>()];
    let asked = 0;
    const { data, load } = useLoad(() => answers[asked++]!.promise);
    const first = load();
    const second = load();
    answers[1]!.resolve("the second");
    await second;
    answers[0]!.resolve("the first");
    await first;
    expect(data.value).toBe("the second");
  });

  it("does not say that an earlier read failed when a later one is the one that counts", async () => {
    const answers = [pending<string>(), pending<string>()];
    let asked = 0;
    const { data, error, load } = useLoad(() => answers[asked++]!.promise);
    const first = load();
    const second = load();
    answers[1]!.resolve("the second");
    await second;
    answers[0]!.reject(new ApiError(500, "too late to matter"));
    await first;
    expect([data.value, error.value]).toEqual(["the second", ""]);
  });
});
