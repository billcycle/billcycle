// SPDX-License-Identifier: Apache-2.0
import type { App, Plugin } from "vue";

import { ApiError, errorMessage } from "@/api/http";
import { t } from "@/i18n";
import { useToastsStore } from "@/stores/toasts";

// What nothing caught, in a component, in a script or in a promise nobody waited for, is said on the page as well as in
// the console, where somebody looking at the page would never see it. A refusal by the server that nothing handled says
// what the server said; the rest are not the server's to explain, and say that something went wrong.
//
// A page whose code could not be fetched does not open, and the router says so in the console alone, as it catches the
// error itself. Vite says so on the window first, and it is said from there, unless the tab reloads for it or is being
// left, which reloadForANewBuild (utils/newBuild.ts) has settled by then, as it starts to listen first (main.ts).
//
// The same error twice in quick succession is said once, and a fetch stopped because the page moved on is no error.
const REPEAT = 5000;

export const unexpectedErrors: Plugin = {
  install(app: App): void {
    let last = "";
    let lastAt = 0;

    function say(error: unknown, where: string): void {
      if (error instanceof DOMException && error.name === "AbortError") {
        return;
      }
      console.error(`BillCycle: something went wrong (${where})`, error);
      const same = error instanceof Error ? error.message : String(error);
      const now = Date.now();
      if (same === last && now - lastAt < REPEAT) {
        return;
      }
      [last, lastAt] = [same, now];
      if (error instanceof ApiError) {
        useToastsStore().error(errorMessage(error));
      } else {
        useToastsStore().error(t("errors.unexpected"), t("errors.reloadMayHelp"));
      }
    }

    app.config.errorHandler = (error, _instance, info) => say(error, info);
    window.addEventListener("unhandledrejection", (event) => say(event.reason, "a promise nobody waited for"));
    window.addEventListener("vite:preloadError", (event) => {
      if (!event.defaultPrevented) {
        say(event.payload, "a page's code");
      }
    });
    window.addEventListener("error", (event) => {
      // A browser reports a resize observer that could not finish before the next frame as an error of the page, and
      // it is nobody's.
      if (!event.message.startsWith("ResizeObserver loop")) {
        say(event.error ?? event.message, "a script");
      }
    });
  },
};
