// SPDX-License-Identifier: Apache-2.0
import { ref, type MaybeRefOrGetter, type Ref } from "vue";

import { useWhyNot } from "@/composables/useWhyNot";

export interface Action<Args extends unknown[]> {
  // run makes the call. It does not throw: what went wrong is in error, and run says whether it went well.
  run: (...args: Args) => Promise<boolean>;
  // busy is true from the moment run begins to the moment it is over, whichever way it ends, so that the button that
  // starts it can be disabled and is never left so.
  busy: Readonly<Ref<boolean>>;
  // error is what to tell the person of the last run that failed, in the server's words. It is empty before the first
  // run and after one that went well, and a page that has more to say than that clears it by assigning "".
  error: Ref<string>;
}

// useAction is the frame of a call that changes something and is made when a person presses a button: busy while it
// goes on, the error cleared as it begins, and what went wrong said in words rather than thrown at nobody. What is done
// when it goes well is the call's own, and the function given can be as long as the page needs.
//
// What went wrong is said in a notice as well when error is not seen (useWhyNot): once the page has been left, and
// while seen is false, as a window's open is once it is closed. A button with no room beside it for an alert has seen
// false from the start, and error is not shown at all.
//
// A call that has to do something else when it fails, such as go to a page that says there is no such thing, is
// written out with its own try and catch. This is for the ones that only say what went wrong.
export function useAction<Args extends unknown[]>(
  call: (...args: Args) => Promise<unknown>,
  { seen = true }: { seen?: MaybeRefOrGetter<boolean> } = {},
): Action<Args> {
  const busy = ref(false);
  const error = ref("");
  const whyNot = useWhyNot(seen);

  async function run(...args: Args): Promise<boolean> {
    busy.value = true;
    error.value = "";
    try {
      await call(...args);
      return true;
    } catch (e) {
      error.value = whyNot(e);
      return false;
    } finally {
      busy.value = false;
    }
  }

  return { run, busy, error };
}
