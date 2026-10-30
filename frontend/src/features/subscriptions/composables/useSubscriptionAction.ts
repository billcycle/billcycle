// SPDX-License-Identifier: Apache-2.0
import { computed, ref, type Ref } from "vue";

import { errorMessage, refusedField } from "@/api/http";
import type { SubscriptionPage } from "@/features/subscriptions/api";

// useSubscriptionAction is what each window acting on a subscription shares. send sends the action, one at a time, and
// closes the window once it is done; the page as the action left it is handed on (done) only once the window has gone
// (closed), so that what the page says next is not hidden behind it; at once, when the window had been closed before the
// answer came. What the server refuses is said under the field it names, of fields, while that field still holds what
// was refused (held), and anything else under the fields (formError). reset starts the window afresh, each time it opens.
export function useSubscriptionAction(
  open: Ref<boolean>,
  fields: string[],
  held: (field: string) => string,
  done: (page: SubscriptionPage) => void,
) {
  const busy = ref(false);
  const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
  let page: SubscriptionPage | null = null;

  const standing = computed(() => {
    const r = refusal.value;
    return r && held(r.field) === r.seen ? r : null;
  });
  const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
  const formError = computed(() =>
    standing.value && !fields.includes(standing.value.field) ? standing.value.message : "",
  );

  async function send(action: () => Promise<SubscriptionPage>): Promise<void> {
    if (busy.value) {
      return;
    }
    busy.value = true;
    refusal.value = null;
    try {
      page = await action();
      if (open.value) {
        open.value = false;
      } else {
        // Closed before the answer came: it was done all the same, and is handed on now, or the page would go on
        // showing the subscription as it was.
        closed();
      }
    } catch (e) {
      const field = refusedField(e);
      refusal.value = { field, message: errorMessage(e), seen: held(field) };
    } finally {
      busy.value = false;
    }
  }

  function reset(): void {
    refusal.value = null;
    page = null;
  }

  function closed(): void {
    if (page) {
      done(page);
      page = null;
    }
  }

  return { busy, fieldError, formError, send, reset, closed };
}
