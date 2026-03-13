<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { stamped } from "@/features/invoices/paid";
import { getInvoice, invoicePDF } from "@/features/portal-invoices/api";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { calendarDay, dayAndYear, daysApart, fromToday, longDay } from "@/utils/dates";

// One of the customer's invoices in the portal, as the drawing's portal-invoice has it in layout B: back to the
// invoices; the number with where it stands, what it is for and when it was sent; a box across the top with what is
// owed and by when, or how many days late it is, and Download PDF; the invoice as it was sent, as its PDF prints; and the
// other invoices open, each opening its own page.
//
// Once payments have paid some of it, it is badged Part paid beside where it stands, and the box says what is left,
// how much of what it came to is paid, with a bar of it, and when it is due. Paid in full, the box says what it came to
// and the day it was paid.
//
// What waits on later work is left out: Pay, what paying by each way would come to, each payment so far and the
// smallest part payment, the receipt, autopay's line, Pay both, and the late fee's lines and the next one's warning. An invoice the customer does not have (a void one is no longer theirs to
// see) is the not-found page, at the address asked for.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const account = usePortalAccountStore();
const words = useInvoiceWords();

const number = computed(() => String(route.params.number ?? ""));

const invoice = useLoad(async () => {
  try {
    return await getInvoice(number.value);
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const inv = computed(() => invoice.data.value);

// The invoice is read again when the address names another, as it does when one is opened from Also open.
watch(
  number,
  (now) => {
    if (now) {
      void invoice.load();
    }
  },
  { immediate: true },
);

usePageTitle(() => (inv.value ? t("portalInvoice.title", { number: inv.value.number }) : ""));

const late = computed(() =>
  inv.value?.status === "overdue" ? Math.max(1, daysApart(inv.value.due_on, inv.value.today)) : 0,
);
const paid = computed(() => inv.value?.status === "paid");
// Part paid is any invoice still owed that payments have paid some of, overdue or not, as the portal's drawing badges it.
const part = computed(() => !!inv.value && inv.value.amount_paid > 0 && inv.value.balance > 0);
// The box's label: what is left of one part paid is its balance due, late or not, as the drawing has it, under which
// the line says how late.
const label = computed(() =>
  paid.value
    ? t("portalInvoice.paid")
    : part.value
      ? t("portalInvoice.balanceDue")
      : late.value
        ? t("portalInvoice.overdue")
        : t("portalInvoice.amountDue"),
);
const alarmed = computed(() => late.value > 0 && !part.value);

const sub = computed(() => {
  const i = inv.value!;
  const day = dayAndYear(i.sent_on);
  return i.title ? t("portalInvoice.sub", { title: i.title, day }) : t("portalInvoice.subUntitled", { day });
});

const line = computed(() => {
  const i = inv.value!;
  if (paid.value) {
    return i.paid_on ? longDay(i.paid_on) : "";
  }
  const day = longDay(i.due_on);
  if (part.value) {
    const sums = { paid: amount(i.amount_paid, i.currency), total: amount(i.total, i.currency), day };
    return late.value ? t("portalInvoice.partLate", sums) : t("portalInvoice.partDue", sums);
  }
  return late.value
    ? t("portalInvoice.wasDue", { day, n: late.value }, late.value)
    : t("portalInvoice.due", { day, when: fromToday(i.due_on, i.today) });
});

// The other invoices open, from where the customer stands, which the frame has asked for.
const others = computed(() => (account.overview?.open ?? []).filter((o) => o.number !== number.value));

const amount = (minor: number, currency: string): string => words.amount(minor, currency);
</script>

<template>
  <div class="mb-2">
    <RouterLink
      :to="{ name: 'portal-invoices' }"
      class="small fw-semibold link-secondary text-decoration-none d-inline-flex align-items-center gap-1"
    >
      <i class="bi bi-arrow-left" aria-hidden="true"></i>{{ t("portalInvoice.back") }}
    </RouterLink>
  </div>
  <div v-if="invoice.error.value" class="alert alert-danger" role="alert">{{ invoice.error.value }}</div>
  <template v-if="inv">
    <PageHead :title="inv.number" :sub="sub">
      <template #title>
        <span class="text-nowrap">{{ inv.number }}</span>
        <StatusBadge :status="stamped(inv.status)">{{ words.status(inv.status) }}</StatusBadge>
        <StatusBadge v-if="part" status="due">{{ words.status("partial") }}</StatusBadge>
      </template>
    </PageHead>
    <div class="vstack gap-4">
      <div class="card">
        <div class="card-body">
          <div class="row g-4 align-items-center">
            <div class="col-md-4">
              <div class="bc-label" :class="{ 'text-danger': alarmed }">{{ label }}</div>
              <div class="bc-figure-plain">{{ amount(paid ? inv.total : inv.balance, inv.currency) }}</div>
              <div
                v-if="part"
                class="progress mt-2"
                role="progressbar"
                style="height: 6px"
                :aria-label="t('portalInvoice.paidPart')"
                :aria-valuenow="inv.amount_paid"
                aria-valuemin="0"
                :aria-valuemax="inv.total"
              >
                <div
                  class="progress-bar bg-success"
                  :style="{ width: `${(inv.amount_paid * 100) / inv.total}%` }"
                ></div>
              </div>
              <p
                class="small mb-0"
                :class="[part ? 'mt-2' : 'mt-1', alarmed ? 'text-danger fw-semibold' : 'text-body-secondary']"
              >
                {{ line }}
              </p>
            </div>
            <div class="col-md-3 ms-auto">
              <div class="d-grid gap-2">
                <a
                  :href="invoicePDF(inv.number)"
                  class="btn btn-outline-secondary d-inline-flex align-items-center justify-content-center gap-2"
                >
                  <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalInvoice.pdf") }}
                </a>
              </div>
            </div>
          </div>
        </div>
      </div>
      <InvoiceSheet
        :invoice="inv"
        :business="inv.sent_as.business"
        :customer="inv.sent_as.customer"
        :show-rates="inv.sent_as.show_rates"
        :foot-note="inv.sent_as.foot_note"
      />
      <div v-if="others.length > 0" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalInvoice.alsoOpen") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <ul class="list-group list-group-flush">
            <li v-for="o in others" :key="o.number" class="list-group-item d-flex align-items-center gap-3 px-0">
              <div class="flex-grow-1 min-w-0">
                <div class="fw-semibold text-nowrap">
                  <RouterLink
                    :to="{ name: 'portal-invoice', params: { number: o.number } }"
                    class="link-body-emphasis text-decoration-none"
                    >{{ o.number }}</RouterLink
                  >
                </div>
                <div class="small text-body-secondary">
                  {{
                    o.title
                      ? t("portalInvoice.alsoDue", { title: o.title, day: calendarDay(o.due_on) })
                      : t("portalInvoice.alsoDueUntitled", { day: calendarDay(o.due_on) })
                  }}
                </div>
              </div>
              <span class="fw-semibold bc-num">{{ amount(o.balance, o.currency) }}</span>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </template>
</template>
