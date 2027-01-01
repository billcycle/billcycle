// SPDX-License-Identifier: Apache-2.0
// Approving a quote from the page that shows it, on its link or in the portal.

import { ref, type MaybeRefOrGetter } from "vue";

import { isRefusal, refusedField } from "@/api/http";
import { useWhyNot } from "@/composables/useWhyNot";
import type { Answer, OpenedQuote } from "@/features/links/api";

// useApproving approves the quote the page shows (quote) through send, the link's call or the portal's: signed with
// the name typed, which starts as the page offers it (start), and the box ticked, agreeing to the terms the page shows.
// The quote as it then stands is handed to done.
//
// A field the server refused is said under it (refused, said). Terms that changed while the page was open come back
// as they are now, and take the place of those shown, to be read and agreed to again, the box unticked. A quote
// answered, changed or run out since the page showed it is refused as a conflict, and handed to stale with what the
// server said, for the page to read it again and say so over it; anything else is said above the form (problem). seen is
// whether the form is on show, as a window's open is: what is refused once it is not is said in a notice (useWhyNot).
export function useApproving(
  quote: () => OpenedQuote | null,
  send: (a: Answer) => Promise<OpenedQuote>,
  done: (q: OpenedQuote) => void,
  stale: (said: string) => Promise<void>,
  seen: MaybeRefOrGetter<boolean> = true,
) {
  const name = ref("");
  const agreed = ref(false);
  const refused = ref("");
  const said = ref("");
  const problem = ref("");
  const busy = ref(false);
  const whyNot = useWhyNot(seen);
  const whyStale = useWhyNot();

  function start(): void {
    name.value = quote()?.signer ?? "";
    agreed.value = false;
    refused.value = "";
    said.value = "";
    problem.value = "";
  }

  async function submit(): Promise<void> {
    const q = quote();
    if (!q || busy.value) {
      return;
    }
    busy.value = true;
    refused.value = "";
    said.value = "";
    problem.value = "";
    try {
      done(await send({ version: q.version, name: name.value.trim(), agreed: agreed.value, terms: q.terms }));
    } catch (e) {
      const field = refusedField(e);
      if (field === "name" || field === "agreed") {
        refused.value = field;
        said.value = whyNot(e);
      } else if (isRefusal(e, "conflict")) {
        await stale(whyStale(e));
      } else {
        problem.value = whyNot(e);
        if (isRefusal(e, "words_changed") && typeof e.details.words === "string") {
          q.terms = e.details.words;
          agreed.value = false;
        }
      }
    } finally {
      busy.value = false;
    }
  }

  return { name, agreed, refused, said, problem, busy, start, submit };
}
