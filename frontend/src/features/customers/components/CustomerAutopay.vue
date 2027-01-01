<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Customer } from "@/features/customers/api";
import type { StaffAutopay } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { expiry, wayOf } from "@/features/portal-pay/saved";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// A customer's autopay on their Overview, as the drawing's card has it, while it is on or paused: how it was turned
// on, and Manage, which opens the Payment methods tab, where it is turned off; the card, bank account or PayPal account
// it charges, with a card's expiry or a PayPal account's address, and who saved it; the subscriptions it pays; its
// next charge, with the card fee, or PayPal's, when the method adds one; and the charges it made this year, where the
// business is, and how many of them failed, as the server counts its tries (this_year). Paused, it has no method, and
// says why it waits for another: the one it charged is gone, its last try at an invoice was declined, or autopay is kept
// from the one it charged, which stays saved; what it charged this year still stands.
const props = defineProps<{ customer: Customer; autopay: StaffAutopay }>();
const { t, locale } = useI18n();
const words = useAutopayWords();

const sub = computed(() => {
  const a = props.autopay;
  if (a.status === "paused") {
    return t("customers.autopay.paused");
  }
  return a.agreement?.how === "support_code" ? t("customers.autopay.onCode") : t("customers.autopay.onPortal");
});

// The line under the method: a card's expiry, that it is a bank account, or a PayPal account's address, and who saved
// it.
const savedLine = computed(() => {
  const m = props.autopay.method!;
  const until = expiry(m);
  if (m.method === "bank_account") {
    return t("customers.autopay.bankLine", { who: m.saved_by });
  }
  if (m.method === "paypal") {
    return t("customers.autopay.payPalLine", { email: m.email, who: m.saved_by });
  }
  return until
    ? t("customers.autopay.cardLine", { expiry: until, who: m.saved_by })
    : t("customers.autopay.savedLine", { who: m.saved_by });
});

const waits = computed(() => {
  const who = words.who(props.customer.contact, props.customer.name);
  const { gave_up: number, left_out: by } = props.autopay;
  if (by) {
    return t("customers.autopay.waitsLeftOut", { why: words.leftOut(by), who });
  }
  return number ? t("customers.autopay.waitsDeclined", { number, who }) : t("customers.autopay.waits", { who });
});

const pays = computed(() => {
  const all = props.autopay.subscriptions;
  const charged = all.filter((s) => s.charges).map((s) => s.name);
  if (charged.length > 0) {
    return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(charged);
  }
  return all.length > 0 ? t("customers.autopay.paysNone") : t("customers.autopay.noSubscriptions");
});

// The year's charges, "12 charges, none failed", or "No charges yet" while it has made none.
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const year = computed(() => {
  const { charges, failed } = props.autopay.this_year;
  return failed > 0
    ? t("customers.autopay.yearFailed", { n: count(charges), failed: count(failed) }, charges)
    : t("customers.autopay.yearCharges", { n: count(charges) }, charges);
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.autopay.title") }}</h2>
        <p class="bc-sub">{{ sub }}</p>
      </div>
      <div class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-customer-methods', params: { slug: customer.slug } }"
          class="btn btn-sm btn-outline-secondary"
        >
          {{ t("customers.autopay.manage") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <div v-if="autopay.method" class="d-flex align-items-center gap-3">
        <BrandMark :way="wayOf(autopay.method)" />
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ words.method(autopay.method) }}</div>
          <div class="small text-body-secondary">{{ savedLine }}</div>
        </div>
      </div>
      <p v-else class="small text-body-secondary mb-0">{{ waits }}</p>
      <div class="mt-3">
        <div class="bc-row-line">
          <span class="text-body-secondary">{{ t("customers.autopay.pays") }}</span>
          <span class="text-end">{{ pays }}</span>
        </div>
        <div v-if="autopay.method" class="bc-row-line">
          <span class="text-body-secondary">{{ t("customers.autopay.nextCharge") }}</span>
          <I18nT
            v-if="autopay.next"
            :keypath="autopay.next.fee > 0 ? 'customers.autopay.nextOnFee' : 'customers.autopay.nextOn'"
            tag="span"
            class="text-end"
            scope="global"
          >
            <template #amount>
              <span class="bc-money">{{ money(autopay.next.amount, autopay.next.currency, locale) }}</span>
            </template>
            <template #day>{{ calendarDay(autopay.next.on) }}</template>
            <template #fee>
              <span class="small text-body-secondary">{{
                autopay.method.method === "paypal"
                  ? t("customers.autopay.withPayPalFee")
                  : t("customers.autopay.withFee")
              }}</span>
            </template>
          </I18nT>
          <span v-else class="text-end text-body-secondary">{{ t("customers.autopay.noneToCome") }}</span>
        </div>
        <div class="bc-row-line">
          <span class="text-body-secondary">{{ t("customers.autopay.thisYear") }}</span>
          <span class="text-end">{{ year }}</span>
        </div>
      </div>
    </div>
  </div>
</template>
