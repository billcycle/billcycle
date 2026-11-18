// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, watch, type Ref } from "vue";

// useHandOn is how a window tells its page what came of what was asked in it. handOn is given it, as soon as the server
// has answered: the window closes, and only once it has gone (closed, on BaseModal) is the page told (hand), so that
// what the page says next is not hidden behind it.
//
// Cancel, Escape or a click beside it close the window while the server is still at it, and a link or the browser's
// Back takes it away with its page. What was asked is done all the same, and the page is told at once when the answer
// comes, or it would go on offering what has been done already.
export function useHandOn<Hand extends (...args: never[]) => void>(open: Ref<boolean>, hand: Hand) {
  let waiting: Parameters<Hand> | null = null;
  let left = false;

  function closed(): void {
    const args = waiting;
    waiting = null;
    if (args) {
      hand(...args);
    }
  }

  function handOn(...args: Parameters<Hand>): void {
    waiting = args;
    if (open.value && !left) {
      open.value = false;
    } else {
      closed();
    }
  }

  // A window opened again before it had gone, or taken away with its page while it closes, never says that it has gone.
  watch(open, (now) => {
    if (now) {
      closed();
    }
  });
  onBeforeUnmount(() => {
    left = true;
    closed();
  });

  return { handOn: handOn as Hand, closed };
}
