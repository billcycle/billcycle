// SPDX-License-Identifier: Apache-2.0
// How many payment events ran out of tries that nobody has dealt with, which admin's rail counts beside Payment events.
// The rail asks once it is drawn, for a role that may read the records. Payment events and the home page count the same
// events with what they read, and say what they counted, so that an event replayed or marked handled leaves the rail
// as it leaves the list. It is asked here rather than through the page's own calls because the rail, which shows it,
// sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

// Failed is how many events wait (failedResponse), which also names the latest, which the rail has no use for.
interface Failed {
  count: number;
}

export const useFailedEventsStore = defineStore("failedEvents", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer count.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<Failed>("GET", "/admin/payment-events/failed");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has, and the
      // next page that counts the events says.
    }
  }

  // heard is a count a page read with what it shows, newer than any answer still on its way.
  function heard(n: number): void {
    asking++;
    count.value = n;
  }

  return { count, load, heard };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useFailedEventsStore, import.meta.hot));
}
