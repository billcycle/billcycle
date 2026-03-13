// SPDX-License-Identifier: Apache-2.0
// Where the signed-in customer stands: what they owe, the invoices that make it up and their balance over the year. The
// portal's frame shows it in the account card beside every page, and the overview shows the rest, so it is asked for
// here, once, by the frame, rather than by each page; a page that changes what is owed asks again. It is asked for here
// rather than through a feature's own calls because the frame, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call, errorMessage } from "@/api/http";

// Owed is what open invoices come to in one currency, in its minor units (api/v1/portal/overview, owedResponse).
export interface Owed {
  currency: string;
  total: number;
}

// OpenInvoice is an invoice still to pay, as the overview lists it under To pay (openResponse): what it came to, and
// what is left to pay of it once payments have paid some.
export interface OpenInvoice {
  number: string;
  title: string;
  issued_on: string;
  due_on: string;
  currency: string;
  total: number;
  balance: number;
}

// BalanceStep is the balance after a move on a day (stepResponse).
export interface BalanceStep {
  on: string;
  balance: number;
}

// BalanceHistory is the balance over the last year, in the customer's own currency: what it was as the year began, and
// after each move since, what rose first on a day (historyResponse).
export interface BalanceHistory {
  from: string;
  to: string;
  opening: number;
  steps: BalanceStep[];
}

// PortalOverview is where the customer stands (overviewResponse). today is the business's day, which says what is late
// and how long until the next is due. owed is empty when nothing is owed, the customer's own currency first otherwise.
// open is the soonest due first. next_due and overdue_since are "" when there is none. invoiced is whether they have
// been sent an invoice, which a customer new to the portal has not.
export interface PortalOverview {
  today: string;
  currency: string;
  owed: Owed[];
  open: OpenInvoice[];
  next_due: string;
  overdue_since: string;
  overdue: number;
  invoiced: boolean;
  history: BalanceHistory;
}

export const usePortalAccountStore = defineStore("portalAccount", () => {
  // What the server last said, and null until it has said.
  const overview = ref<PortalOverview | null>(null);
  // problem is why the last question went unanswered, for the overview to say, and "" when it was answered.
  const problem = ref("");
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<PortalOverview>("GET", "/portal/overview");
      if (n === asking) {
        overview.value = answer;
        problem.value = "";
      }
    } catch (e) {
      if (n === asking) {
        problem.value = errorMessage(e);
      }
    }
  }

  // forget drops what was said, when whoever it was said to signs out, so that nobody signing in after them in this
  // browser sees it, even for a moment.
  function forget(): void {
    asking++;
    overview.value = null;
    problem.value = "";
  }

  return { overview, problem, load, forget };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(usePortalAccountStore, import.meta.hot));
}
