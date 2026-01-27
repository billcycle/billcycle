// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, ref, watch, type Ref } from "vue";

import { checkCustomer, type Clash } from "@/features/customers/api";

// Typed is what the check asks about: the name and the email as they are typed, and the slug of the customer being
// changed, who is never a clash with themself.
export interface Typed {
  name: string;
  email: string;
  except?: string;
}

// useClashCheck asks, as the name and the email are typed, whether another customer already has either, so that the
// form says so before a second record is made rather than after. It asks a moment after the typing stops, not at every
// key, and only the answer to the last question counts: one still on its way is called off when another is asked.
//
// A question that fails says nothing and lets Save be pressed, since the server refuses a clash itself and its refusal
// fills clashes as the check would have. A form with neither a name nor an email has nothing to ask about.
export function useClashCheck(typed: () => Typed, wait = 400): { clashes: Ref<Clash[]> } {
  const clashes = ref<Clash[]>([]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let asking: AbortController | null = null;

  function stop(): void {
    clearTimeout(timer);
    asking?.abort();
    asking = null;
  }

  async function ask(question: Typed): Promise<void> {
    const mine = new AbortController();
    asking = mine;
    try {
      const answer = await checkCustomer(question, mine.signal);
      if (asking === mine) {
        clashes.value = answer.clashes;
      }
    } catch {
      if (asking === mine) {
        clashes.value = [];
      }
    }
  }

  watch(
    () => {
      const now = typed();
      return { name: now.name.trim(), email: now.email.trim(), except: now.except };
    },
    (question, before) => {
      if (question.name === before?.name && question.email === before.email && question.except === before.except) {
        return;
      }
      stop();
      if (question.name === "" && question.email === "") {
        clashes.value = [];
        return;
      }
      timer = setTimeout(() => void ask(question), wait);
    },
  );

  onBeforeUnmount(stop);
  return { clashes };
}
