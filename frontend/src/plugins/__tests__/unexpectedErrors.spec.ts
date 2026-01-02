// SPDX-License-Identifier: Apache-2.0
import { createApp, type App } from "vue";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/http";
import { en } from "@/content/locales/en";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import { useToastsStore } from "@/stores/toasts";

// Installed once: the plugin listens on the window, and a second install would say everything twice. The plugin says
// the same error only once in a few seconds, so each test throws an error of its own.
let app: App;
const quiet = vi.spyOn(console, "error").mockImplementation(() => undefined);
beforeAll(() => {
  app = createApp({ render: () => null });
  app.use(unexpectedErrors);
});
afterAll(() => quiet.mockRestore());

const said = () => useToastsStore().items.map((t) => [t.message, t.detail]);

describe("an error nothing caught", () => {
  it("says what the server said, when it was a refusal", () => {
    app.config.errorHandler!(new ApiError(409, "That invoice is already paid."), null, "setup function");
    expect(said()).toEqual([["That invoice is already paid.", undefined]]);
  });

  it("says that something went wrong, and that reloading may help, when it was not the server's", () => {
    app.config.errorHandler!(new TypeError("x is undefined"), null, "render function");
    expect(said()).toEqual([[en.errors.unexpected, en.errors.reloadMayHelp]]);
  });

  it("is said once when it happens twice in a row", () => {
    app.config.errorHandler!(new Error("twice"), null, "render function");
    app.config.errorHandler!(new Error("twice"), null, "render function");
    expect(said()).toHaveLength(1);
  });

  it("is said when a script throws, but not for a fetch stopped because the page moved on", () => {
    window.dispatchEvent(new ErrorEvent("error", { message: "boom", error: new Error("boom") }));
    app.config.errorHandler!(new DOMException("The user aborted a request.", "AbortError"), null, "setup function");
    expect(said()).toEqual([[en.errors.unexpected, en.errors.reloadMayHelp]]);
  });

  it("is not said for a resize observer that could not finish in one frame", () => {
    window.dispatchEvent(
      new ErrorEvent("error", { message: "ResizeObserver loop completed with undelivered notifications." }),
    );
    expect(said()).toEqual([]);
  });
});
