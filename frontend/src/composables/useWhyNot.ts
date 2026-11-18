// SPDX-License-Identifier: Apache-2.0
import { toValue, type MaybeRefOrGetter } from "vue";

import { errorMessage } from "@/api/http";
import { usePageToasts } from "@/composables/usePageToasts";

// useWhyNot is why what was asked for was not done, in the server's words, for the place that says it: under a field,
// over a window's buttons. What was asked goes on though its page is left meanwhile, or its window closed, and a refusal
// put there then is read by nobody, who take it to be done. So the words are said in a notice as well when that place is
// not seen: once the page has gone, and while seen, such as whether a window is open, is false. An action with no place
// of its own to say it has seen false from the start.
//
// Where the server's words are not the ones to say, said is.
export function useWhyNot(seen: MaybeRefOrGetter<boolean> = true): (e: unknown, said?: string) => string {
  const toasts = usePageToasts();
  return (e, said) => {
    const words = said || errorMessage(e);
    if (toasts.gone() || !toValue(seen)) {
      toasts.error(words);
    }
    return words;
  };
}
