// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, ref, type Ref } from "vue";

import { usePasswordCheck } from "@/features/signin/composables/usePasswordCheck";

beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

// A page asking of what is typed in password, with the answers it is given, by what was typed.
function asking(answers: Record<string, Promise<string>>) {
  const password = ref("");
  const ask = vi.fn((typed: string, signal: AbortSignal) => {
    void signal;
    return answers[typed] ?? Promise.reject(new Error("not asked for"));
  });
  let answer!: Ref<string | null>;
  wrapper = mount(
    defineComponent({
      setup() {
        answer = usePasswordCheck(password, ask);
        return () => null;
      },
    }),
  );
  return { password, ask, answer: () => answer.value };
}

describe("asking the server of a password being chosen", () => {
  it("asks once typing pauses, and only of a password long enough to be chosen", async () => {
    const page = asking({ "quiet-ledger-maple-77": Promise.resolve("fine") });
    page.password.value = "harbor26";
    await flushPromises();
    vi.advanceTimersByTime(1000);
    expect(page.ask).not.toHaveBeenCalled();

    page.password.value = "quiet-ledger-maple-7";
    await flushPromises();
    vi.advanceTimersByTime(200);
    page.password.value = "quiet-ledger-maple-77";
    await flushPromises();
    vi.advanceTimersByTime(299);
    expect(page.ask).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    await flushPromises();
    expect(page.ask.mock.calls.map((c) => c[0])).toEqual(["quiet-ledger-maple-77"]);
    expect(page.answer()).toBe("fine");
  });

  it("forgets an answer about what was typed before, and stops the question in flight", async () => {
    let late!: (answer: string) => void;
    const page = asking({
      "quiet-ledger-maple-77": new Promise((resolve) => (late = resolve)),
      "quiet-ledger-maple-78": Promise.resolve("second"),
    });
    page.password.value = "quiet-ledger-maple-77";
    await flushPromises();
    vi.advanceTimersByTime(300);
    const first = page.ask.mock.calls[0]![1];

    page.password.value = "quiet-ledger-maple-78";
    await flushPromises();
    expect(first.aborted).toBe(true);
    late("first");
    await flushPromises();
    expect(page.answer()).toBeNull();
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(page.answer()).toBe("second");

    // A change forgets the answer at once, and an answer that does not come leaves it forgotten.
    page.password.value = "unknown-to-the-server";
    await flushPromises();
    expect(page.answer()).toBeNull();
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(page.answer()).toBeNull();
  });
});
