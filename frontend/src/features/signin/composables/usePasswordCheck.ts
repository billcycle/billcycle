// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, ref, watch, type Ref } from "vue";

import { app } from "@/content/app";

// PAUSE is how long typing stops before the server is asked: long enough not to ask at every key.
const PAUSE = 300;

// usePasswordCheck is what the server says of a password being chosen (ask), on the rules only it can check. It is
// asked once typing pauses, and only of a password long enough to be chosen. An answer about what was typed before is
// not kept: a change of the password forgets the last answer and stops the question in flight. An answer that does not
// come leaves those rules unknown, and saving checks them all again.
export function usePasswordCheck<T>(
  password: Ref<string>,
  ask: (password: string, signal: AbortSignal) => Promise<T>,
): Ref<T | null> {
  const answer = ref(null) as Ref<T | null>;
  let pause = 0;
  let asking: AbortController | null = null;

  watch(password, (typed) => {
    answer.value = null;
    window.clearTimeout(pause);
    // The question about what was typed before is stopped, and forgotten: an answer to it that comes all the same, such
    // as one already on its way, is not this password's.
    asking?.abort();
    asking = null;
    if ([...typed].length < app.minPasswordLength) {
      return;
    }
    pause = window.setTimeout(() => {
      const mine = new AbortController();
      asking = mine;
      ask(typed, mine.signal)
        .then((got) => {
          if (asking === mine) {
            answer.value = got;
          }
        })
        .catch(() => undefined);
    }, PAUSE);
  });
  onBeforeUnmount(() => {
    window.clearTimeout(pause);
    asking?.abort();
  });

  return answer;
}
