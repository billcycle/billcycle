// SPDX-License-Identifier: Apache-2.0
// How many subscriptions autopay is failing for, with an invoice it is retrying, which admin's rail counts beside
// Subscriptions in the warning colour. The rail asks once it is drawn, for a role that may see subscriptions, and a page
// that tries an invoice again asks again, since that can change the count. It is asked here rather than through the
// subscriptions' own calls because the rail, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

export const useFailingAutopayStore = defineStore("failingAutopay", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<{ count: number }>("GET", "/admin/subscriptions/failing");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has.
    }
  }

  return { count, load };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useFailingAutopayStore, import.meta.hot));
}
