// SPDX-License-Identifier: Apache-2.0
// What is overdue: how many invoices, which admin's rail counts beside Invoices, what they come to in each currency, and
// the days after the due date that reminders go out on their own and the first late fee is added, which the Overdue
// tab's notice says. The rail asks
// once it is drawn, for a role that may see invoices; a page that sends or voids an invoice asks again, since either
// can change the count, and the Overdue tab asks as it is shown. It is asked here rather than through the invoices' own
// calls because the rail, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

// Owed is what invoices come to in one currency, in its minor units (owedResponse).
export interface Owed {
  currency: string;
  total: number;
}

// Overdue is what is overdue (overdueResponse).
interface Overdue {
  count: number;
  totals: Owed[];
  remind_after: number[];
  fees_after: number | null;
}

export const useOverdueStore = defineStore("overdue", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  const totals = ref<Owed[]>([]);
  const remindAfter = ref<number[]>([]);
  // null while no late fees are added.
  const feesAfter = ref<number | null>(null);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<Overdue>("GET", "/admin/invoices/overdue");
      if (n === asking) {
        count.value = answer.count;
        totals.value = answer.totals;
        remindAfter.value = answer.remind_after;
        feesAfter.value = answer.fees_after;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has, and the
      // next send or void asks again.
    }
  }

  return { count, totals, remindAfter, feesAfter, load };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useOverdueStore, import.meta.hot));
}
