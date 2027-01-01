// SPDX-License-Identifier: Apache-2.0
// How many quotes wait on customers, which admin's rail counts beside Quotes: those sent and not yet answered, up to the
// last day each is valid. The rail asks once it is drawn, for a role that may see quotes, and the Quotes page puts in
// what its figures counted each time it lists them, as what waits changes while somebody works. It is asked here
// rather than through the quotes' own calls because the rail, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

export const useWaitingQuotesStore = defineStore("waitingQuotes", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<{ count: number }>("GET", "/admin/quotes/waiting");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has until the
      // list counts again.
    }
  }

  return { count, load };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useWaitingQuotesStore, import.meta.hot));
}
