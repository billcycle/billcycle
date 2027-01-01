// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createApp, defineComponent, h, reactive } from "vue";

import { json } from "@/__tests__/staff";
import type { Clash } from "@/features/customers/api";
import { useClashCheck, type Typed } from "@/features/customers/composables/useClashCheck";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const clash: Clash = {
  field: "name",
  slug: "harbor-pine-dental",
  name: "Harbor & Pine Dental",
  added_by: "Sam Ortiz",
  added_at: "2026-11-02T14:00:00Z",
};

// Draws a form that checks what is typed in it, and gives back what it types and what the check says.
function form(start: Typed = { name: "", email: "" }) {
  const typed = reactive({ ...start });
  let found: ReturnType<typeof useClashCheck> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        found = useClashCheck(() => typed);
        return () => h("div");
      },
    }),
  );
  app.mount(document.createElement("div"));
  return { typed, clashes: found!.clashes, unmount: () => app.unmount() };
}

const asked = (n: number) => JSON.parse(String(fetchMock.mock.calls[n]![1]!.body)) as Typed;

describe("the check for a customer already there", () => {
  it("asks a moment after the typing stops, once, and says who has the name", async () => {
    const f = form();
    fetchMock.mockResolvedValue(json({ clashes: [clash] }));
    f.typed.name = "Harbor";
    await vi.advanceTimersByTimeAsync(200);
    f.typed.name = "Harbor & Pine Dental";
    await vi.advanceTimersByTimeAsync(399);
    expect(fetchMock).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/customers/checks");
    expect(asked(0)).toEqual({ name: "Harbor & Pine Dental", email: "" });
    expect(f.clashes.value).toEqual([clash]);
    f.unmount();
  });

  it("asks for the customer being changed with their slug, and not again for spaces typed round the words", async () => {
    const f = form({ name: "", email: "", except: "harbor-pine-dental" });
    fetchMock.mockResolvedValue(json({ clashes: [] }));
    f.typed.email = "billing@harborpine.example";
    await vi.advanceTimersByTimeAsync(400);
    expect(asked(0)).toEqual({ name: "", email: "billing@harborpine.example", except: "harbor-pine-dental" });
    f.typed.email = " billing@harborpine.example ";
    await vi.advanceTimersByTimeAsync(400);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    f.unmount();
  });

  it("keeps only the answer to the last question", async () => {
    const f = form();
    let answerFirst: (r: Response) => void = () => undefined;
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)));
    fetchMock.mockResolvedValueOnce(json({ clashes: [] }));
    f.typed.name = "Harbor & Pine Dental";
    await vi.advanceTimersByTimeAsync(400);
    f.typed.name = "Harbor & Pine Dental Group";
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(f.clashes.value).toEqual([]);
    expect((fetchMock.mock.calls[0]![1]!.signal as AbortSignal).aborted).toBe(true);
    answerFirst(json({ clashes: [clash] }));
    await flushPromises();
    expect(f.clashes.value).toEqual([]);
    f.unmount();
  });

  it("says nothing when the question fails, so that Save can be pressed", async () => {
    const f = form();
    fetchMock.mockResolvedValueOnce(json({ clashes: [clash] }));
    f.typed.name = "Harbor & Pine Dental";
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(f.clashes.value).toHaveLength(1);
    fetchMock.mockRejectedValueOnce(new TypeError("offline"));
    f.typed.name = "Harbor & Pine";
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(f.clashes.value).toEqual([]);
    f.unmount();
  });

  it("has nothing to ask about with neither a name nor an email, and asks nothing once the form has gone", async () => {
    const f = form();
    fetchMock.mockResolvedValueOnce(json({ clashes: [clash] }));
    f.typed.name = "Harbor & Pine Dental";
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    f.typed.name = "  ";
    await flushPromises();
    expect(f.clashes.value).toEqual([]);
    f.typed.name = "Birchwood Books";
    f.unmount();
    await vi.advanceTimersByTimeAsync(400);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("lets a refused save say who clashed", () => {
    const f = form();
    f.clashes.value = [clash];
    expect(f.clashes.value).toEqual([clash]);
    f.unmount();
  });
});
