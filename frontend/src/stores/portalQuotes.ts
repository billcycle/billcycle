// SPDX-License-Identifier: Apache-2.0
// How many quotes wait for the signed-in customer, which the portal's side nav counts beside Quotes: those sent to them
// and not yet answered, up to the last day each is valid. The frame asks once it is drawn, and Quotes puts in how many
// it listed each time it lists them. It is asked here rather than through the quotes' own calls because the frame,
// which shows it, sits below the features. It is asked only of a person whose role at the customer answers quotes, as
// the server refuses anybody else; until somebody is known, it is asked, and the server answers for itself.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";
import { usePortalSessionStore } from "@/stores/portalSession";

export const usePortalQuotesStore = defineStore("portalQuotes", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's, and
  // one that arrives after forget does not bring back what was forgotten.
  let asking = 0;

  const session = usePortalSessionStore();

  async function load(): Promise<void> {
    const n = ++asking;
    if (session.me && !session.can("quotes")) {
      count.value = 0;
      return;
    }
    try {
      const answer = await call<{ count: number }>("GET", "/portal/quotes/waiting");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the nav keeps the one it has until Quotes
      // counts again.
    }
  }

  // forget drops the count when whoever it was for signs out, so that nobody signing in after them sees it.
  function forget(): void {
    asking++;
    count.value = 0;
  }

  return { count, load, forget };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(usePortalQuotesStore, import.meta.hot));
}
