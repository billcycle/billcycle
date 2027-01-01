// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";

import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { ApiError } from "@/api/http";
import { useBeside } from "@/composables/useBeside";

interface Email {
  id: number;
  subject: string;
  handled: boolean;
}
const invoice: Email = { id: 8, subject: "New invoice: Website redesign", handled: false };
const reset: Email = { id: 4, subject: "Choose a new password", handled: false };

// later is an answer given when the test says so.
function later<T>() {
  let give!: (value: T) => void;
  let refuse!: (why: unknown) => void;
  const promise = new Promise<T>((yes, no) => ([give, refuse] = [yes, no]));
  return { promise, give, refuse };
}

// besides is a page whose address names the email opened, and what marking one handled does on it.
function besides(first: number | null = 8, read = async (id: number) => [invoice, reset].find((e) => e.id === id)!) {
  const opened = ref<number | null>(first);
  const listed = vi.fn<() => void>();
  const { made, leave } = onPage(() => useBeside(opened, read, listed));
  const mark = (e: Email, call: () => Promise<Email>) =>
    made.act({ id: e.id, name: e.subject }, call, (now, say) =>
      now.handled ? say.success("Marked as handled.") : say.error("It failed again.", "Mailbox full."),
    );
  return { ...made, opened, listed, leave, mark };
}

describe("a record open beside its list", () => {
  it("is the one the address names, and its panel closes when it names none", async () => {
    const { open, record, opened } = besides(null);
    expect([open.value, record.data.value]).toEqual([false, null]);
    opened.value = 8;
    await flushPromises();
    expect([open.value, record.data.value]).toEqual([true, invoice]);
    opened.value = null;
    await flushPromises();
    expect(open.value).toBe(false);
  });

  it("shows nothing of the one before while it is read, nor keeps an answer about that one", async () => {
    const reads: Record<number, ReturnType<typeof later<Email>>> = { 4: later(), 8: later(), 9: later() };
    const { record, opened } = besides(9, (id) => reads[id]!.promise);
    reads[9]!.refuse(new ApiError(404, "There is no email 9."));
    await flushPromises();
    expect(record.error.value).toBe("There is no email 9.");
    opened.value = 8;
    await flushPromises();
    expect([record.data.value, record.error.value]).toEqual([null, ""]);

    opened.value = 4;
    await flushPromises();
    reads[4]!.give(reset);
    await flushPromises();
    reads[8]!.give(invoice);
    await flushPromises();
    expect(record.data.value).toEqual(reset);
  });

  it("is what was done with it once that is done, and the list is read again", async () => {
    const { record, busy, listed, mark } = besides();
    await flushPromises();
    const answer = later<Email>();
    const marking = mark(invoice, () => answer.promise);
    expect(busy.value).toBe(8);
    expect(listed).not.toHaveBeenCalled();
    answer.give({ ...invoice, handled: true });
    await marking;
    expect([record.data.value!.handled, busy.value]).toEqual([true, null]);
    expect(listed).toHaveBeenCalledTimes(1);
    expect(notices()).toEqual(["Marked as handled."]);
  });

  it("is read again when the server refuses, which the panel says until another is opened", async () => {
    let now = invoice;
    const { record, opened, refused, listed, mark } = besides(8, async () => now);
    await flushPromises();
    now = { ...invoice, handled: true };
    await mark(invoice, () => Promise.reject(new ApiError(409, "Lee Chen dealt with this email already.")));
    await flushPromises();
    expect(refused.value).toBe("Lee Chen dealt with this email already.");
    expect(record.data.value!.handled).toBe(true);
    expect(listed).toHaveBeenCalledTimes(1);
    expect(notices()).toEqual([]);

    opened.value = 4;
    await flushPromises();
    expect(refused.value).toBe("");
  });

  it.each<[string, (page: ReturnType<typeof besides>) => unknown]>([
    ["another record has been opened", (page) => (page.opened.value = 4)],
    ["its panel has been closed", (page) => (page.opened.value = null)],
    ["the page has been left", (page) => page.leave()],
  ])("is named by what became of it once %s, and kept out of the panel", async (_, move) => {
    for (const [answer, said] of [
      [{ ...invoice, handled: true }, "New invoice: Website redesign Marked as handled."],
      [invoice, "New invoice: Website redesign It failed again. Mailbox full."],
      [
        new ApiError(409, "Lee Chen dealt with this email already."),
        "New invoice: Website redesign Lee Chen dealt with this email already.",
      ],
    ] as const) {
      const page = besides();
      await flushPromises();
      const asked = later<Email>();
      const marking = page.mark(invoice, () => asked.promise);
      move(page);
      await flushPromises();
      const shown = page.record.data.value;
      if (answer instanceof ApiError) {
        asked.refuse(answer);
      } else {
        asked.give(answer);
      }
      await marking;
      expect(notices().at(-1)).toBe(said);
      expect(page.refused.value).toBe("");
      expect(page.record.data.value).toEqual(shown);
    }
  });

  it("goes unnamed by what became of a row of the list, with nothing else opened since", async () => {
    const { made } = onPage(() => useBeside(ref<number | null>(null), async () => invoice));
    const row = { id: 8, name: invoice.subject };
    await made.act(
      row,
      async () => ({ ...invoice, handled: true }),
      (_, say) => say.success("Marked as handled."),
    );
    await made.act(row, () => Promise.reject(new ApiError(409, "Lee Chen dealt with this email already.")), vi.fn());
    expect(notices()).toEqual(["Marked as handled.", "Lee Chen dealt with this email already."]);
    expect(made.record.data.value).toBeNull();
  });

  it("has one thing done with it at a time", async () => {
    const { mark, busy } = besides();
    await flushPromises();
    const first = later<Email>();
    const second = vi.fn<() => Promise<Email>>();
    const marking = mark(invoice, () => first.promise);
    await mark(reset, second);
    expect(second).not.toHaveBeenCalled();
    expect(busy.value).toBe(8);
    first.give({ ...invoice, handled: true });
    await marking;
  });
});
