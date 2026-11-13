// SPDX-License-Identifier: Apache-2.0
import { computed, ref, type Ref } from "vue";

import { refusedField } from "@/api/http";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import type { SubscriptionPage } from "@/features/subscriptions/api";

// useSubscriptionAction is what each window acting on a subscription shares. send sends the action, one at a time, and
// hands the page as the action left it on (done) once the window has gone (useHandOn). What the server refuses is said
// under the field it names, of fields, while that field still holds what was refused (held), and anything else under
// the fields (formError). reset starts the window afresh, each time it opens.
export function useSubscriptionAction(
  open: Ref<boolean>,
  fields: string[],
  held: (field: string) => string,
  emit: (event: "done", page: SubscriptionPage) => void,
) {
  const busy = ref(false);
  const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
  const { handOn, closed } = useHandOn(open, useLateEmit(emit));
  const whyNot = useWhyNot(open);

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
      handOn("done", await action());
    } catch (e) {
      const field = refusedField(e);
      refusal.value = { field, message: whyNot(e), seen: held(field) };
    } finally {
      busy.value = false;
    }
  }

  function reset(): void {
    refusal.value = null;
  }

  return { busy, fieldError, formError, send, reset, closed };
}
