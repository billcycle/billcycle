// SPDX-License-Identifier: Apache-2.0
import { useToastsStore } from "@/stores/toasts";

// notices are the short notices on show as they read, the oldest first: what each leads with, then what follows it.
export const notices = (): string[] =>
  useToastsStore().items.map((n) => [n.message, n.detail].filter(Boolean).join(" "));
