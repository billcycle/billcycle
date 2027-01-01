// SPDX-License-Identifier: Apache-2.0
// Short notices: "Saved", or what went wrong. A store and not a prop, because the thing that has something to report is
// rarely the thing that owns the place it is shown, and a page that deletes something navigates away before it could
// show its own.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

export type ToastKind = "success" | "danger";

export interface Toast {
  id: number;
  kind: ToastKind;
  message: string;
  // What more there is to say, after the message, which then leads in bold.
  detail?: string;
  // The Bootstrap icon in place of the kind's own mark, for a notice the drawing marks with one of its own, such as a
  // test email's sent: "send-check".
  icon?: string;
}

// How long a notice that went well stays on show.
const SHOWN_FOR = 5000;

export const useToastsStore = defineStore("toasts", () => {
  // items is what is on show, the oldest first.
  const items = ref<Toast[]>([]);
  let nextID = 1;

  function dismiss(id: number): void {
    items.value = items.value.filter((t) => t.id !== id);
  }

  function push(kind: ToastKind, message: string, detail?: string, icon?: string): void {
    const id = nextID++;
    items.value.push({ id, kind, message, detail, icon });
    // An error stays until it is dismissed: it is the notice most worth reading, and the one most likely to go while
    // somebody is still looking at the form it is about.
    if (kind !== "danger") {
      window.setTimeout(() => dismiss(id), SHOWN_FOR);
    }
  }

  return {
    items,
    dismiss,
    success: (message: string, detail?: string, icon?: string) => push("success", message, detail, icon),
    error: (message: string, detail?: string) => push("danger", message, detail),
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useToastsStore, import.meta.hot));
}
