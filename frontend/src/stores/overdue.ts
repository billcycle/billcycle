// SPDX-License-Identifier: Apache-2.0
// How many invoices are overdue, which admin's rail counts beside Invoices. The rail asks once it is drawn, for a role
// that may see invoices; a page that sends or voids an invoice asks again, since either can change the count. It is
// asked here rather than through the invoices' own calls because the rail, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

export const useOverdueStore = defineStore("overdue", () => {
  // count is what the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<{ count: number }>("GET", "/admin/invoices/overdue");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has, and the
      // next send or void asks again.
    }
  }

  return { count, load };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useOverdueStore, import.meta.hot));
}
