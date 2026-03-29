<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import { statementPDF } from "@/features/portal-invoices/api";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type OpenInvoice } from "@/stores/portalAccount";
import { longDay } from "@/utils/dates";
import { currencySymbol, money, moneyTyped } from "@/utils/money";

// The customer's invoices in the portal, as the drawing's portal-invoices lists them: under the head, what they owe and
// when the next is due, or since when they are late, with the statement of their account a click away; a search; and
// the invoices to pay, the soonest due first, each opening the invoice. A customer who has not been sent an invoice yet
// is told their invoices will show here, and one who owes nothing that all is paid.
//
// The invoices to pay are the overview's, which the frame asks for once, so this list and the card beside it always
// agree. Once something owed can be paid online, Pay all opens the Pay page with every open invoice ticked, saying what
// they come to, and Pay on a row with only that one. The Paid card is left out for now, and with it Show and When, which
// choose between the two and narrow the paid ones to a year.
const account = usePortalAccountStore();
const business = useBusinessStore();
const { t, locale } = useI18n();

const overview = computed(() => account.overview);
const query = ref("");

// What is owed, in each currency it is owed in, the customer's own first.
const owed = computed(() =>
  (overview.value?.owed ?? []).map((o) => money(o.total, o.currency, locale.value)).join(" + "),
);

const sub = computed(() => {
  const o = overview.value;
  if (!o?.invoiced) {
    return "";
  }
  if (o.open.length === 0) {
    return t("portalInvoices.allPaid");
  }
  return o.overdue_since
    ? t("portalInvoices.subOverdue", { amount: owed.value, day: longDay(o.overdue_since) })
    : t("portalInvoices.sub", { amount: owed.value, day: longDay(o.next_due) });
});

const count = computed(() => {
  const n = overview.value?.open.length ?? 0;
  return t("portalInvoices.count", { n, amount: owed.value }, n);
});

// The reader's decimal mark, which a figure typed into the search keeps; every other mark in it is taken away.
const decimal = computed(
  () => new Intl.NumberFormat(locale.value).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".",
);

// What the search finds: an invoice whose number or title has what was typed in it, or whose amount left to pay, as the
// list shows it, begins with the figure typed, with or without its sign and its thousands marked ("2,337", "$2337.30").
function finds(inv: OpenInvoice, typed: string): boolean {
  const words = typed.trim().toLowerCase();
  if (inv.number.toLowerCase().includes(words) || inv.title.toLowerCase().includes(words)) {
    return true;
  }
  const figure = [...words.replace(currencySymbol(inv.currency, locale.value).toLowerCase(), "")]
    .filter((ch) => /\d/.test(ch) || ch === decimal.value)
    .join("");
  return /\d/.test(figure) && moneyTyped(inv.balance, inv.currency, locale.value).startsWith(figure);
}

const found = computed(() => (overview.value?.open ?? []).filter((inv) => finds(inv, query.value)));

// What Pay all pays: everything owed that can be paid online, in the customer's currency.
const payAll = computed(() => {
  const o = account.offer;
  return account.payable && o ? t("portalInvoices.payAll", { amount: money(o.owed, o.currency, locale.value) }) : "";
});
</script>

<template>
  <PageHead :title="t('portalInvoices.title')" :sub="sub">
    <template v-if="overview?.invoiced" #actions>
      <a
        :href="statementPDF()"
        target="_blank"
        rel="noopener"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalInvoices.statement") }}
      </a>
    </template>
  </PageHead>
  <div v-if="account.problem && !overview" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ account.problem }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="account.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-else-if="overview?.invoiced">
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="query"
            type="search"
            class="form-control"
            :placeholder="t('portalInvoices.find')"
            :aria-label="t('portalInvoices.find')"
          />
        </div>
      </div>
    </div>
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalInvoices.toPay") }}</h2>
          <p v-if="overview.open.length > 0" class="bc-sub">{{ count }}</p>
        </div>
        <div v-if="payAll" class="bc-acts">
          <RouterLink :to="{ name: 'portal-pay' }" class="btn btn-sm btn-primary">{{ payAll }}</RouterLink>
        </div>
      </div>
      <PortalInvoiceTable
        v-if="overview.open.length > 0"
        :invoices="found"
        :today="overview.today"
        :empty="t('portalInvoices.noMatch', { query: query.trim() })"
        :payable="account.payableInvoice"
      />
      <p v-else class="text-body-secondary m-0 p-3">{{ t("portalInvoices.noneToPay") }}</p>
    </div>
  </template>
  <div v-else-if="overview" class="card">
    <div class="card-body">
      <EmptyState :title="t('portal.noInvoices')" :level="2">
        {{
          business.facts?.name
            ? t("portal.noInvoicesBody", { business: business.facts.name })
            : t("portal.noInvoicesBodyNoName")
        }}
      </EmptyState>
    </div>
  </div>
</template>
