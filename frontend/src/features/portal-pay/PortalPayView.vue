<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getPay, type PayMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import DevCardField from "@/features/portal-pay/components/DevCardField.vue";
import { NOT_APPROVED, usePayOnline } from "@/features/portal-pay/composables/usePayOnline";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay } from "@/utils/dates";
import { cardFee, feeTerms } from "@/utils/fees";
import { currencySymbol, money, parseMoney } from "@/utils/money";

// Paying invoices online, as the drawing's portal-pay has it: what the customer is paying (their open invoices, all
// ticked to start, and all of it or a part), how (a card, or a US bank account, as Settings › Payments offers them),
// and the summary, whose fee line follows the way chosen, so that the fee is shown before anything is charged. The
// total and the Pay button say the same amount. Opened from one invoice's Pay (?invoice= and its number), only that
// invoice is ticked to start.
//
// A part payment goes to the invoice due first, as the server shares it, so the summary's lines are the shares it
// will make. The fee is worked out as the server works it out (utils/fees.ts).
//
// The saved card and PayPal rows wait for saved methods and PayPal, so the ways to pay are the card field's own two,
// drawn as Stripe's Payment Element draws them. Under the development stand-in the card field is BillCycle's own
// (DevCardField); Stripe's comes next, and until then Pay waits under Stripe.
//
// Pay pays what the summary says (usePayOnline), and the page after paying follows. A card the bank declines is said
// plainly inside How you pay, with the number marked, as the drawing's declined state has it. A payment the bank wants
// approved opens the bank's window over the page (under the stand-in, DevBankWindow), and is asked after once it is
// answered; a bank whose approval is a page of its own sends the customer back here with ?paying= and the payment's
// reference, which is asked after as the page opens.
//
// Staff viewing the portal as the customer's contact sees it see the page as the customer would, but Pay stays off, as
// the strip over the page says, and the server would refuse the payment.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const business = useBusinessStore();
const session = usePortalSessionStore();
const viewing = computed(() => session.me?.viewing != null);
const ids = { all: useId(), part: useId(), partBox: useId(), partHelp: useId(), how: useId() };

const load = useLoad(() => getPay());
const pay = computed(() => load.data.value);
const sum = (amounts: number[]) => amounts.reduce((n, a) => n + a, 0);
const say = (minor: number) => money(minor, pay.value?.currency ?? "USD", locale.value);
const symbol = computed(() => currencySymbol(pay.value?.currency ?? "USD", locale.value));

// ---- what is chosen: the invoices ticked, all of it or a part, and how
const chosen = ref<string[]>([]);
const whole = ref(true);
const part = ref("");
const method = ref<PayMethod>("card");
// Every invoice starts ticked, or only the one the page was opened for, and the first way offered chosen, once what is
// owed is first read: on opening, or on trying again after a read that failed. An invoice asked for that is not owed
// any more (paid since, say) ticks them all.
const only = typeof route.query.invoice === "string" ? route.query.invoice : "";
watch(pay, (p, before) => {
  if (p && !before) {
    chosen.value = p.invoices.some((i) => i.number === only) ? [only] : p.invoices.map((i) => i.number);
    method.value = p.methods[0] ?? "card";
  }
});
const card = useTemplateRef<InstanceType<typeof DevCardField>>("card");
const paying = usePayOnline({
  paid: async (number) => {
    await router.push({ name: "portal-paid", params: { number } });
  },
  changed: () => load.load(),
});
const bankOpen = ref(false);
watch(paying.waiting, (w) => (bankOpen.value = !!w));
watch(paying.declined, (code) => {
  if (code && code !== NOT_APPROVED) {
    card.value?.refuse();
  }
});
onMounted(async () => {
  const back = route.query.paying;
  if (typeof back === "string" && back) {
    await router.replace({ query: {} });
    void paying.returned(back);
  }
  await load.load();
});

const ticked = computed(() => (pay.value?.invoices ?? []).filter((i) => chosen.value.includes(i.number)));
const due = computed(() => sum(ticked.value.map((i) => i.owed)));
const partRead = computed(() => parseMoney(part.value, pay.value?.currency ?? "USD", locale.value));
const amount = computed(() => (whole.value ? due.value : (partRead.value ?? 0)));
// The part typed, said wrong only once something is typed: less than the least, or more than is owed.
const partWrong = computed(() => {
  if (whole.value || part.value.trim() === "" || !pay.value) {
    return "";
  }
  const read = partRead.value;
  if (read === null) {
    return t("portalPay.partUnread");
  }
  if (read < pay.value.least) {
    return t("portalPay.partLeast", { amount: say(pay.value.least) });
  }
  return read > due.value ? t("portalPay.partMore", { amount: say(due.value) }) : "";
});
// The shares a payment of amount makes, soonest due first, each up to what is owed of the invoice.
const shares = computed(() => {
  let left = amount.value;
  return ticked.value
    .map((i) => {
      const share = Math.min(left, i.owed);
      left -= share;
      return { number: i.number, amount: share };
    })
    .filter((s) => s.amount > 0);
});

// ---- the fee, which follows the way chosen
const feeOn = computed(() => {
  const f = pay.value?.card_fee;
  return !!f && (f.percent > 0 || f.fixed > 0);
});
// The fee as a card's tag and the summary's line say it: "3%", "2.9% + $0.30", "$0.50".
const feeSaid = computed(() => {
  const f = pay.value!.card_fee;
  return feeTerms(f.percent, f.fixed, pay.value!.currency, locale.value);
});
const fee = computed(() =>
  method.value === "card" && pay.value
    ? cardFee(pay.value.card_fee.percent, pay.value.card_fee.fixed, amount.value)
    : 0,
);
const total = computed(() => amount.value + fee.value);
const bankSaves = computed(
  () => method.value === "card" && fee.value > 0 && !!pay.value?.methods.includes("bank_account"),
);
// Pay can be pressed once there is something to pay, by a card typed into a field this page draws: the stand-in's,
// until Stripe's comes; never by staff viewing as the customer.
const canPay = computed(
  () =>
    !!pay.value &&
    !viewing.value &&
    pay.value.provider === "dev" &&
    method.value === "card" &&
    ticked.value.length > 0 &&
    amount.value > 0 &&
    !partWrong.value,
);
function payNow(): void {
  const token = card.value?.token();
  if (!token || !canPay.value) {
    return;
  }
  void paying.pay({ invoices: ticked.value.map((i) => i.number), amount: amount.value, method: method.value, token });
}
// The declined alert, its first sentence in bold: what the bank said, and what to try instead.
const declinedSaid = computed(() => {
  const code = paying.declined.value;
  if (!code) {
    return null;
  }
  const said = te(`portalPay.declined.said.${code}`)
    ? t(`portalPay.declined.said.${code}`)
    : t("portalPay.declined.said.card_declined");
  let title = t("portalPay.declined.title");
  let next = pay.value?.methods.includes("bank_account")
    ? feeOn.value
      ? t("portalPay.declined.tryBankNoFee")
      : t("portalPay.declined.tryBank")
    : t("portalPay.declined.tryCard");
  if (code === NOT_APPROVED || code === "payment_intent_authentication_failure") {
    title = t("portalPay.declined.notApprovedTitle");
    next = code === NOT_APPROVED ? t("portalPay.declined.approveAgain") : next;
  } else if (code === "card_details") {
    title = t("portalPay.declined.cardDetailsTitle");
    next = t("portalPay.declined.typeAgain");
  }
  return { title, rest: `${said} ${next}` };
});
const sub = computed(() => {
  const p = pay.value;
  return p ? t("portalPay.sub", { n: p.invoices.length, amount: say(p.owed) }, p.invoices.length) : "";
});
</script>

<template>
  <div class="mb-2">
    <RouterLink
      :to="{ name: 'portal-invoices' }"
      class="small fw-semibold link-secondary text-decoration-none d-inline-flex align-items-center gap-1"
    >
      <i class="bi bi-arrow-left" aria-hidden="true"></i>{{ t("portalPay.back") }}
    </RouterLink>
  </div>
  <PageHead :title="t('portalPay.title')" :sub="sub" />
  <div v-if="load.error.value && !pay" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="pay">
    <div v-if="!pay.ready || pay.methods.length === 0" class="alert alert-info d-flex gap-2 align-items-start">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="min-w-0">{{ t("portalPay.notOnline", { business: business.facts?.name ?? "" }) }}</div>
    </div>
    <div v-else-if="pay.invoices.length === 0" class="card">
      <div class="card-body">
        <EmptyState :title="t('portalPay.nothing')">{{ t("portalPay.nothingSub") }}</EmptyState>
      </div>
    </div>
    <div v-else class="row g-4">
      <div class="col-lg-7">
        <div class="vstack gap-4">
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("portalPay.what") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div class="list-group mb-3">
                <label
                  v-for="inv in pay.invoices"
                  :key="inv.number"
                  class="list-group-item d-flex align-items-center gap-3"
                >
                  <input
                    v-model="chosen"
                    :value="inv.number"
                    class="form-check-input flex-none m-0"
                    type="checkbox"
                    :aria-label="t('portalPay.payThis', { number: inv.number })"
                  />
                  <span class="flex-grow-1 min-w-0">
                    <span class="d-block fw-semibold text-nowrap">{{ inv.number }}</span>
                    <span class="d-block small text-body-secondary">
                      <template v-if="inv.title">{{ inv.title }} · </template>
                      <span class="text-nowrap">{{ t("portalPay.due", { day: calendarDay(inv.due_on) }) }}</span>
                    </span>
                  </span>
                  <span class="fw-semibold text-nowrap">{{ say(inv.owed) }}</span>
                </label>
              </div>
              <div class="form-check">
                <input :id="ids.all" v-model="whole" class="form-check-input" type="radio" :value="true" />
                <label class="form-check-label" :for="ids.all">{{ t("portalPay.all", { amount: say(due) }) }}</label>
              </div>
              <template v-if="pay.least > 0">
                <div class="form-check mt-1">
                  <input :id="ids.part" v-model="whole" class="form-check-input" type="radio" :value="false" />
                  <label class="form-check-label" :for="ids.part">{{ t("portalPay.part") }}</label>
                </div>
                <div class="ps-4 mt-2" style="max-width: 16rem">
                  <div class="input-group" :class="{ 'has-validation': partWrong }">
                    <span class="input-group-text">{{ symbol }}</span>
                    <input
                      :id="ids.partBox"
                      v-model="part"
                      class="form-control text-end"
                      :class="{ 'is-invalid': partWrong }"
                      :placeholder="t('portalPay.partPlaceholder')"
                      inputmode="decimal"
                      :disabled="whole"
                      :aria-label="t('portalPay.partAmount')"
                      :aria-describedby="ids.partHelp"
                    />
                  </div>
                </div>
                <div :id="ids.partHelp" class="form-text ps-4" :class="{ 'text-danger': partWrong }">
                  {{ partWrong || t("portalPay.partHelp", { amount: say(pay.least) }) }}
                </div>
              </template>
            </div>
          </div>
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2 :id="ids.how">{{ t("portalPay.how") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div v-if="declinedSaid" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
                <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">
                  <b>{{ declinedSaid.title }}</b> {{ declinedSaid.rest }}
                </div>
              </div>
              <div class="bc-payel">
                <div class="bc-paytabs" role="radiogroup" :aria-labelledby="ids.how">
                  <label v-for="m in pay.methods" :key="m" class="bc-paytab" :class="{ on: method === m }">
                    <input v-model="method" class="visually-hidden" type="radio" :value="m" />
                    <i class="bi" :class="m === 'card' ? 'bi-credit-card' : 'bi-bank'" aria-hidden="true"></i>
                    {{ t(`portalPay.methods.${m}`) }}
                    <span class="fw-normal small">
                      {{ m === "card" && feeOn ? t("portalPay.feeTag", { fee: feeSaid }) : t("portalPay.noFee") }}
                    </span>
                  </label>
                </div>
                <DevCardField v-if="method === 'card' && pay.provider === 'dev'" ref="card" class="mt-3" />
                <p v-if="method === 'bank_account'" class="small text-body-secondary mt-3 mb-0">
                  <i class="bi bi-info-circle" aria-hidden="true"></i> {{ t("portalPay.bankClears") }}
                </p>
                <div class="bc-secure">
                  <i class="bi bi-lock-fill" aria-hidden="true"></i>
                  {{ t("portalPay.secure", { business: business.facts?.name ?? "" }) }}
                </div>
              </div>
              <p class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
                <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
                <span>{{ method === "card" ? t("portalPay.notSavedCard") : t("portalPay.notSavedBank") }}</span>
              </p>
            </div>
          </div>
        </div>
      </div>
      <div class="col-lg-5">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("portalPay.summary") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="bc-label">{{ t("portalPay.youPay") }}</div>
            <div class="bc-figure-plain">{{ say(total) }}</div>
            <div class="mt-3">
              <div v-for="s in shares" :key="s.number" class="bc-row-line">
                <span class="text-body-secondary">{{ s.number }}</span>
                <span class="text-end">{{ say(s.amount) }}</span>
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary">
                  {{
                    method === "card"
                      ? feeOn
                        ? t("portalPay.feeLine", { fee: feeSaid })
                        : t("portalPay.methods.card")
                      : t("portalPay.bankLine")
                  }}
                </span>
                <span class="text-end">{{ fee > 0 ? say(fee) : t("portalPay.noFeeLine") }}</span>
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary"
                  ><b>{{ t("portalPay.total") }}</b></span
                >
                <span class="text-end"
                  ><b>{{ say(total) }}</b></span
                >
              </div>
            </div>
            <div
              v-if="paying.problem.value"
              class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0"
              role="alert"
            >
              <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">{{ paying.problem.value }}</div>
            </div>
            <div
              v-if="paying.processing.value"
              class="alert alert-info small d-flex gap-2 align-items-start mt-3 mb-0"
              role="status"
            >
              <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">{{ t("portalPay.processing") }}</div>
            </div>
            <button
              type="button"
              class="btn btn-primary w-100 mt-3 d-inline-flex align-items-center justify-content-center gap-2"
              :disabled="!canPay || paying.busy.value"
              @click="payNow"
            >
              <template v-if="paying.busy.value">
                <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalPay.paying") }}
              </template>
              <template v-else>{{ t("portalPay.pay", { amount: say(total) }) }}</template>
            </button>
            <p v-if="method === 'bank_account'" class="small text-body-secondary mt-3 mb-0">
              {{ t("portalPay.bankClearsInvoices") }}
            </p>
            <p v-else-if="bankSaves" class="small text-body-secondary mt-3 mb-0">
              {{ t("portalPay.bankSaves", { amount: say(fee) }) }}
            </p>
          </div>
        </div>
      </div>
    </div>
    <DevBankWindow
      v-if="pay.provider === 'dev'"
      v-model:open="bankOpen"
      :amount="say(total)"
      :business="business.facts?.name ?? ''"
      @answer="paying.answer"
    />
  </template>
</template>
