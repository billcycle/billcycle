// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { reloadForANewBuild } from "@/utils/newBuild";

// Each test has a window and a location of its own, so that what one test listens for never hears another's events.
function tab() {
  const page = new EventTarget();
  const location = { reload: vi.fn() };
  reloadForANewBuild(page, location);
  // failed is Vite saying that a page's code could not be fetched, and answers whether the event was taken care of.
  const failed = () => {
    const event = new Event("vite:preloadError", { cancelable: true });
    page.dispatchEvent(event);
    return event.defaultPrevented;
  };
  return { page, location, failed };
}

describe("reloadForANewBuild", () => {
  beforeEach(() => {
    sessionStorage.clear();
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-09T12:00:00Z"));
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("reloads a tab whose page's code is no longer on the server, once a minute at most", () => {
    const { location, failed } = tab();
    expect(failed()).toBe(true);
    expect(location.reload).toHaveBeenCalledTimes(1);

    // A server that really is down is not asked again at once: the error is left to be seen.
    vi.advanceTimersByTime(59_000);
    expect(failed()).toBe(false);
    expect(location.reload).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(1_000);
    expect(failed()).toBe(true);
    expect(location.reload).toHaveBeenCalledTimes(2);
  });

  it("leaves the error to be seen where nothing can be remembered", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage is off");
    });
    const { location, failed } = tab();
    expect(failed()).toBe(false);
    expect(location.reload).not.toHaveBeenCalled();
  });

  it("lets a tab that is being left go where it was going", () => {
    const { page, location, failed } = tab();
    page.dispatchEvent(new Event("beforeunload"));
    expect(failed()).toBe(true);
    expect(location.reload).not.toHaveBeenCalled();
    // Nothing was reloaded, so nothing is remembered: a reload the minute after is still made.
    expect(sessionStorage.length).toBe(0);
  });

  it.each(["pointerdown", "keydown"])("reloads again once a page that stayed is used (%s)", (used) => {
    const { page, location, failed } = tab();
    page.dispatchEvent(new Event("beforeunload"));
    page.dispatchEvent(new Event(used));
    expect(failed()).toBe(true);
    expect(location.reload).toHaveBeenCalledTimes(1);
  });
});
