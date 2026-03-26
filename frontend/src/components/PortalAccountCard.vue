<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StepsChart from "@/components/StepsChart.vue";
import type { PortalOverview } from "@/stores/portalAccount";
import type { PortalCustomer } from "@/stores/portalSession";
import { calendarDay, monthAndYear } from "@/utils/dates";
import { money } from "@/utils/money";

// The account card at the top of the portal's side (the drawings' layout B): the customer, since when the business has
// billed them, and the one large figure in the portal, what they owe, with how many invoices that is and when the next
// falls due; and under it their balance over the last year, drawn small, once they have been sent an invoice.
//
// The drawing's card says "next due" even of a day gone by; when any invoice is late, this says how many and since when
// instead, as the drawing's own correction for its other customers does (portalAs). What is owed in a currency other
// than the customer's own, which happens only when a customer who chooses theirs has changed it, follows the figure on
// a line of its own, as nothing is converted. Once something owed can be paid online (payable), Pay now opens the Pay
// page with every open invoice ticked. The autopay line joins the card with subscriptions.
const props = defineProps<{ customer: PortalCustomer; overview: PortalOverview | null; payable?: boolean }>();
const { t, locale } = useI18n();

const figure = computed(() => {
  const o = props.overview!;
  const own = o.owed[0];
  return own ? money(own.total, own.currency, locale.value) : money(0, o.currency, locale.value);
});

const others = computed(() =>
  new Intl.ListFormat(locale.value, { type: "conjunction" }).format(
    props.overview!.owed.slice(1).map((o) => money(o.total, o.currency, locale.value)),
  ),
);

const standing = computed(() => {
  const o = props.overview!;
  if (o.open.length === 0) {
    return t("portal.nothingToPay");
  }
  const invoices = t("portal.openCount", o.open.length);
  return o.overdue > 0
    ? t("portal.overdueSince", { invoices, n: o.overdue, day: calendarDay(o.overdue_since) })
    : t("portal.nextDue", { invoices, day: calendarDay(o.next_due) });
});
</script>

<template>
  <div class="card bc-acard">
    <div class="card-body">
      <div class="d-flex align-items-center gap-2 mb-3">
        <OrgTile :name="customer.name" />
        <div class="min-w-0">
          <div class="fw-semibold text-truncate">{{ customer.name }}</div>
          <div class="small text-body-secondary">
            {{ t("portal.accountSince", { month: monthAndYear(customer.since) }) }}
          </div>
        </div>
      </div>
      <div class="bc-label">{{ t("portal.balanceDue") }}</div>
      <template v-if="overview">
        <div class="bc-figure">{{ figure }}</div>
        <div v-if="overview.owed.length > 1" class="small fw-semibold mt-1">
          {{ t("portal.alsoOwed", { amounts: others }) }}
        </div>
        <div class="small text-body-secondary mt-1">{{ standing }}</div>
        <div v-if="overview.invoiced" class="bc-acard-wave">
          <StepsChart
            :history="overview.history"
            :currency="overview.currency"
            :label="t('portal.balanceYear')"
            :height="34"
            bare
          />
        </div>
        <RouterLink v-if="payable" :to="{ name: 'portal-pay' }" class="btn btn-primary w-100 mt-3">{{
          t("portal.payNow")
        }}</RouterLink>
      </template>
      <!-- Until the server has said, the figure keeps its room, so that the card does not grow when it comes. -->
      <div v-else class="bc-figure placeholder-glow" aria-hidden="true"><span class="placeholder col-7"></span></div>
    </div>
  </div>
</template>
