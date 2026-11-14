// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, ref, watch, type Ref } from "vue";

import { errorMessage } from "@/api/http";
import { useLoad } from "@/composables/useLoad";
import { useToastsStore } from "@/stores/toasts";

// Say is the notices of what became of a record: what was done, or what went wrong, and what more there is to say.
export type Say = Record<"success" | "error", (message: string, detail?: string) => void>;

// useBeside is the record open beside its list, in a panel (BasePanel): the one the page's address names, whose ID is
// opened, or none while that is null. read reads it, each time the address names another. The page and its list stay
// from one record to the next, so it is here that what was asked for one is kept from the others: what is read of a
// record counts only until another is opened.
//
// act does something with a record, from the panel or from its row in the list, one thing at a time (busy is the ID of
// the record it is done with). What the server answers is the record as it is then, and that takes its place in the
// panel, or what the server refuses is said there (refused) over the record read again, only while the record is the
// one open. Whether it was done or refused is said to the person wherever they are by then: somebody who has opened
// another record, closed the panel or left the page is told in a notice that leads with the record's name. after is
// what follows either way, such as reading the list again.
export function useBeside<Id extends string | number, T>(
  opened: Ref<Id | null>,
  read: (id: Id) => Promise<T>,
  after: () => void = () => {},
) {
  const open = ref(false);
  const record = useLoad(() => read(opened.value!));
  const busy = ref(null) as Ref<Id | null>;
  const refused = ref("");
  const toasts = useToastsStore();
  let left = false;
  onBeforeUnmount(() => (left = true));
  // there is whether the person still has id open, or nothing when it is null, on a page they have not left.
  const there = (id: Id | null): boolean => !left && opened.value === id;

  watch(
    opened,
    (id) => {
      refused.value = "";
      open.value = id !== null;
      if (id !== null) {
        record.data.value = null;
        record.error.value = "";
        void record.load();
      }
    },
    { immediate: true },
  );

  // done is given what the server answered, and the notices to say it with.
  async function act(
    of: { id: Id; name: string },
    call: () => Promise<T>,
    done: (now: T, say: Say) => void,
  ): Promise<void> {
    if (busy.value !== null) {
      return;
    }
    const from = opened.value;
    const words = (message: string, detail?: string): [string, string?] =>
      there(from) ? [message, detail] : [of.name, detail ? `${message} ${detail}` : message];
    const say: Say = {
      success: (message, detail) => toasts.success(...words(message, detail)),
      error: (message, detail) => toasts.error(...words(message, detail)),
    };
    busy.value = of.id;
    refused.value = "";
    try {
      const now = await call();
      if (there(of.id)) {
        record.data.value = now;
      }
      done(now, say);
    } catch (e) {
      if (there(of.id)) {
        refused.value = errorMessage(e);
        void record.load();
      } else {
        say.error(errorMessage(e));
      }
    } finally {
      busy.value = null;
    }
    after();
  }

  return { open, record, busy, refused, act };
}
