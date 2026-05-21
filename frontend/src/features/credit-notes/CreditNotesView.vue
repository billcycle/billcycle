<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import OrgTile from "@/components/OrgTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getCreditNotes, getHoldings, type Figure, type Holding } from "@/features/credit-notes/api";
import CreditNoteTable from "@/features/credit-notes/components/CreditNoteTable.vue";
import { useCreditNoteWords } from "@/features/credit-notes/composables/useCreditNoteWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";

// Credit notes: every credit note, the newest first, a page at a time, as the drawing's. Over the list, the figures:
// what this year's credit notes credit with their tax, and how many; what of them invoices took, counting the credit
// notes they took from; what of them went back to customers as money, counting the credit notes refunded from; and the
// account credit customers hold now, whatever it came from, counting the customers, which opens Account credit. Each figure is in the business's currency, with any other apart under it, never converted. The
// line under the title says how many were issued this year, and what is held as credit while anybody holds some.
//
// Account credit, the second tab (?show=credit), lists the customers holding credit in a card of its own, without the
// figures, as drawn: a row for each credit note with credit left, and one for what their payments left over (An
// overpayment); their next invoice, which a subscription makes and the credit comes off on its own; and Apply, for a
// role that may record payments, to the invoice the credit can go to now, which opens the invoice. A row opens where
// its credit came from: the credit note, or the customer's Credit tab for an overpayment. Each tab counts what it lists.
//
// With no credit note yet and nobody holding credit, the page says what a credit note is rather than show the tabs.
// New credit note is for the roles that may void invoices, as a credit note takes back part of one.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const words = useCreditNoteWords();

const LIMIT = 50;
const onCredit = computed(() => route.query.show === "credit");
const canIssue = computed(() => session.can("invoices.void"));
const canApply = computed(() => session.can("payments.record"));

const offset = ref(0);
const list = useLoad(() => getCreditNotes({ limit: LIMIT, offset: offset.value }));
const page = computed(() => list.data.value);
onMounted(() => void list.load());
watch(offset, () => void list.load());

// Account credit is read when its tab is shown, each time it is.
const holdings = useLoad(() => getHoldings());
watch(
  onCredit,
  (shown) => {
    if (shown) {
      void holdings.load();
    }
  },
  { immediate: true },
);

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const notes = (n: number): string => t("creditNotes.notes", { n: count(n) }, n);

// None at all: no credit note, and no credit held.
const none = computed(() => page.value !== null && page.value.total === 0 && page.value.figures.held.count === 0);

const sub = computed(() => {
  const f = page.value?.figures;
  if (!f || none.value) {
    return "";
  }
  return f.held.count > 0
    ? t("creditNotes.subHeld", { notes: notes(f.issued.count), amounts: words.amounts(f.held.amounts) })
    : t("creditNotes.sub", { notes: notes(f.issued.count) });
});

// tile is a figure as a tile shows it: in the business's currency, which always leads, and any other under it.
function tile(label: string, icon: string, f: Figure, sub: string, to: RouteLocationRaw | null = null) {
  const [first, ...others] = f.amounts;
  return {
    label,
    icon,
    value: first ? words.amount(first.amount, first.currency) : "",
    sub,
    extra: others.map((o) => `+ ${words.amount(o.amount, o.currency)}`),
    to,
  };
}
const tiles = computed(() => {
  const f = page.value?.figures;
  if (!f) {
    return [];
  }
  return [
    tile(t("creditNotes.issued"), "file-earmark-minus", f.issued, notes(f.issued.count)),
    tile(t("creditNotes.applied"), "receipt", f.applied, notes(f.applied.count)),
    tile(t("creditNotes.refunded"), "arrow-counterclockwise", f.refunded, notes(f.refunded.count)),
    tile(
      t("creditNotes.held"),
      "wallet2",
      f.held,
      t("creditNotes.customers", { n: count(f.held.count) }, f.held.count),
      { query: { show: "credit" } },
    ),
  ];
});

const tabs = computed(() => [
  { id: false, label: t("creditNotes.notesTab"), count: page.value?.total, query: {} },
  { id: true, label: t("creditNotes.creditTab"), count: page.value?.figures.held.count, query: { show: "credit" } },
]);

// ---- Account credit
// A row opens where its credit came from; Apply opens the invoice it can go to now.
const source = (h: Holding): RouteLocationRaw =>
  h.note
    ? { name: "admin-credit-note", params: { number: h.note.number } }
    : { name: "admin-customer-credit", params: { slug: h.customer.slug } };
const applyTo = (number: string): RouteLocationRaw => ({
  name: "admin-invoice",
  params: { number },
  query: { apply: "credit" },
});
function openHolding(h: Holding, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(source(h));
  }
}
</script>

<template>
  <PageHead :title="t('creditNotes.title')" :sub="sub">
    <template v-if="canIssue && !none" #actions>
      <RouterLink
        :to="{ name: 'admin-credit-note-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("creditNotes.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="none" class="card">
    <div class="card-body">
      <EmptyState :title="t('creditNotes.none')">
        {{ t("creditNotes.noneMore") }}
        <template v-if="canIssue" #actions>
          <RouterLink
            :to="{ name: 'admin-credit-note-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("creditNotes.new") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else-if="page">
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('creditNotes.tabs')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.label"
          :to="{ query: tab.query }"
          class="nav-link"
          :class="{ active: tab.id === onCredit }"
          :aria-current="tab.id === onCredit ? 'page' : undefined"
        >
          {{ tab.label }}
          <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(tab.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>

    <template v-if="!onCredit">
      <div class="mb-4">
        <div class="bc-kpis">
          <KpiTile v-for="x in tiles" :key="x.label" v-bind="x" />
        </div>
      </div>
      <div class="card">
        <CreditNoteTable :notes="page.items" :empty="t('creditNotes.none')" />
        <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      </div>
    </template>

    <template v-else>
      <div v-if="holdings.error.value" class="alert alert-danger" role="alert">{{ holdings.error.value }}</div>
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("creditNotes.holders") }}</h2>
            <p class="bc-sub">{{ t("creditNotes.holdersSub") }}</p>
          </div>
        </div>
        <div v-if="holdings.data.value" class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open" data-test="holdings">
            <thead>
              <tr>
                <th scope="col">{{ t("creditNotes.customer") }}</th>
                <th scope="col" class="d-none d-md-table-cell">{{ t("creditNotes.from") }}</th>
                <th scope="col" class="d-none d-lg-table-cell">{{ t("creditNotes.nextInvoice") }}</th>
                <th scope="col" class="bc-money">{{ t("creditNotes.credit") }}</th>
                <th scope="col">
                  <span class="visually-hidden">{{ t("creditNotes.apply") }}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="h in holdings.data.value.items"
                :key="`${h.customer.slug}:${h.note?.number ?? ''}`"
                @click="openHolding(h, $event)"
              >
                <td>
                  <span class="d-inline-flex align-items-center gap-2">
                    <OrgTile :name="h.customer.name" />
                    <span class="min-w-0">
                      <RouterLink :to="source(h)" class="fw-semibold text-reset text-decoration-none">{{
                        h.customer.name
                      }}</RouterLink>
                      <span v-if="h.customer.contact" class="bc-cell-sub">{{ h.customer.contact }}</span>
                    </span>
                  </span>
                </td>
                <td class="d-none d-md-table-cell">
                  <template v-if="h.note">
                    {{ h.note.number }}<span class="bc-cell-sub">{{ h.note.reason }}</span>
                  </template>
                  <template v-else>{{ t("creditNotes.overpayment") }}</template>
                </td>
                <td class="d-none d-lg-table-cell">
                  <template v-if="h.next">
                    {{
                      t("creditNotes.nextOn", {
                        day: calendarDay(h.next.on),
                        amount: words.amount(h.next.amount, h.currency),
                      })
                    }}<span class="bc-cell-sub">{{ t("creditNotes.nextSub") }}</span>
                  </template>
                  <span v-else class="text-body-secondary">{{ t("creditNotes.nothing") }}</span>
                </td>
                <td class="bc-money">{{ words.amount(h.amount, h.currency) }}</td>
                <td>
                  <div v-if="canApply && h.use_on" class="text-end">
                    <RouterLink :to="applyTo(h.use_on)" class="btn btn-outline-secondary btn-sm"
                      ><span class="d-md-none">{{ t("creditNotes.apply") }}</span
                      ><span class="d-none d-md-inline">{{
                        t("creditNotes.applyTo", { number: h.use_on })
                      }}</span></RouterLink
                    >
                  </div>
                </td>
              </tr>
              <tr v-if="holdings.data.value.items.length === 0">
                <td colspan="5" class="text-center text-body-secondary py-4">{{ t("creditNotes.nobody") }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </template>
</template>
