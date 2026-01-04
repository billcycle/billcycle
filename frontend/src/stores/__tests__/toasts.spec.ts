// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useToastsStore } from "@/stores/toasts";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("the notices", () => {
  it("lets one that went well go by itself after a few seconds", () => {
    const toasts = useToastsStore();
    toasts.success("Saved.");
    expect(toasts.items.map((t) => [t.kind, t.message])).toEqual([["success", "Saved."]]);
    vi.advanceTimersByTime(5000);
    expect(toasts.items).toEqual([]);
  });

  it("keeps an error, with its detail, until it is dismissed", () => {
    const toasts = useToastsStore();
    toasts.error("Couldn't save.", "req-9");
    vi.advanceTimersByTime(60_000);
    expect(toasts.items.map((t) => [t.kind, t.message, t.detail])).toEqual([["danger", "Couldn't save.", "req-9"]]);
    toasts.dismiss(toasts.items[0]!.id);
    expect(toasts.items).toEqual([]);
  });

  it("shows them oldest first, each dismissed on its own", () => {
    const toasts = useToastsStore();
    toasts.error("first");
    toasts.error("second");
    toasts.dismiss(toasts.items[0]!.id);
    expect(toasts.items.map((t) => t.message)).toEqual(["second"]);
  });
});
