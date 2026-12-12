<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import BaseFigure from "@/components/BaseFigure.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { receiptNumber } from "@/features/payments/receipt";
import { askAfter, getPay, payOnline, type PayMethod, type PayWay, type SavedMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import NotPaidHere from "@/features/portal-pay/components/NotPaidHere.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import PayPalButton from "@/features/portal-pay/components/PayPalButton.vue";
import { NOT_APPROVED, usePayOnline } from "@/features/portal-pay/composables/usePayOnline";
import { declined } from "@/features/portal-pay/declined";
import { expired, expiry, wayOf } from "@/features/portal-pay/saved";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay } from "@/utils/dates";
import { cardFee, feeTerms, payPalFee } from "@/utils/fees";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";
import { either, every, wayNames } from "@/utils/ways";
import { sentences } from "@/utils/lists";

// Paying invoices online, as the drawing's portal-pay has it: what the customer is paying (their open invoices, all
// ticked to start, and all of it or a part), how (a card, PayPal or a US bank account, as Settings › Payments offers
// them), and the summary, whose fee line follows the way chosen, so that the fee is shown before anything is charged.
// The total and the Pay button say the same amount. Opened from one invoice's Pay (?invoice= and its number), only that
// invoice is ticked to start.
//
// A part payment goes to the invoice due first, as the server shares it, so the summary's lines are the shares it
// will make. The fee is worked out as the server works it out (utils/fees.ts). A customer whose processing fees are
// waived pays none, and reads nothing of fees: no fee's line in the summary, and no way said to have none.
//
// Staff can turn ways to pay off for an invoice, and parts, so what is offered follows the invoices ticked: the ways
// every one of them takes, under which the page says which of them takes less, and a part only while each may be paid
// in part. What the customer chose comes back once it is theirs to choose again. Ticked together with no way in common,
// they are said to be paid one at a time. One that takes no way online, or none that takes payments now, is not listed,
// as it cannot be paid here: the page names it as paid by check or bank transfer, and leads to it.
//
// The cards, bank accounts and PayPal account the customer saved come first, each a way to pay of its own, the newest
// chosen to start, as the drawing's saved state has it; a card that has run out is left out. A saved PayPal account is
// shown by its address, with PayPal's fee, and Pay charges it at once, with no page of PayPal's between. Then PayPal,
// while PayPal takes payments, which is Another PayPal account while one is saved, and Another card or bank account,
// which opens the ways as Stripe's Payment Element draws them (PayElement): Stripe's own fields under Stripe, told the
// total, and BillCycle's under the development stand-in. With nothing saved and no PayPal, the field is all there is.
// Paying saves nothing, as the line under the field says, with the way to Payment methods, where one is saved, while
// Settings › Customer portal lets customers save one. A card
// and a bank account are offered, saved or not, while their provider takes payments, and PayPal, saved or not, while
// PayPal does, whichever the other is doing.
//
// PayPal chosen, the line under the ways says PayPal's button opens PayPal, and that paying saves no PayPal account,
// with the way to Payment methods for autopay to use one while one can be saved there and none is, as drawn; and
// PayPal's own button stands in place of Pay, saying what PayPal charges. It leaves for PayPal's page, which sends the customer back here with ?paying=, as a
// bank's own page does, and the payment is asked after, which captures it; back without having paid there
// (cancelled=1), the page says nothing was charged, with PayPal chosen again, and asks after nothing. A saved PayPal
// account PayPal wants approved once more leaves for PayPal's page the same way.
//
// While Settings › Customer portal has paying turned off, the page says whom to write to in place of the ways to pay,
// and asks the server for nothing, which would refuse it.
//
// Pay pays what the summary says (usePayOnline), and the page after paying follows: a bank payment's says it is on its
// way, as it takes days to clear. A card the bank declines is said plainly inside How you pay, with the number marked,
// as the drawing's declined state has it, and so are bank details the provider could not use. A payment the bank wants
// approved opens the bank's window over the page (Stripe's, or under the stand-in DevBankWindow), and is asked after
// once it is answered; a bank whose approval is a page of its own sends the customer back here with ?paying= and the
// payment's reference, which is asked after as the page opens.
//
// Staff viewing the portal as the customer's contact sees it see the page as the customer would, but Pay stays off, as
// the strip over the page says, and the server would refuse the payment.
//
// A person whose role does not keep the payment methods, as a bookkeeper's does not, is told only that paying saves
// nothing, without the way to Payment methods, which is not theirs to open. Whether they may pay with one the customer
// saved is the server's to say (services/portal/roles.go): it lists none for a role that may not.
const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const business = useBusinessStore();
const session = usePortalSessionStore();
const toasts = usePageToasts();
const viewing = computed(() => session.me?.viewing != null);
const ids = { much: useId(), all: useId(), part: useId(), partBox: useId(), partHelp: useId(), how: useId() };
// PAYPAL is what using is while PayPal is chosen, as no saved one has an ID below 1.
const PAYPAL = -1;

const load = useLoad(() => getPay());
const pay = computed(() => load.data.value);
const words = usePaymentWords();
const sum = (amounts: number[]) => amounts.reduce((n, a) => n + a, 0);
const say = (minor: number) => money(minor, pay.value?.currency ?? "USD", locale.value);
const symbol = computed(() => currencySymbol(pay.value?.currency ?? "USD", locale.value));
const zero = computed(() => moneyTyped(0, pay.value?.currency ?? "USD", locale.value));

// The ways that can be paid by now: a card and a bank account while their provider takes payments, and PayPal, which
// the server lists only while PayPal does.
const ways = computed<PayWay[]>(() => (pay.value?.methods ?? []).filter((m) => m === "paypal" || pay.value!.ready));
// The invoices that can be paid here, by one of those, and the numbers of the rest, which cannot.
const payable = computed(() =>
  (pay.value?.invoices ?? []).filter((i) => ways.value.some((w) => i.methods.includes(w))),
);
const elsewhere = computed(() => {
  const p = pay.value;
  return p ? [...p.invoices.filter((i) => !payable.value.includes(i)).map((i) => i.number), ...p.not_online] : [];
});

// ---- what is chosen: the invoices ticked, all of it or a part, and how: a card or bank account saved (using, its ID),
// PayPal (using PAYPAL), or another typed into the field (using 0), by the way of the field's tab chosen (tab)
const numbers = ref<string[]>([]);
const chosen = computed({
  get: () => numbers.value,
  // The way shown chosen stays so as the ticks change, as though the customer had chosen it.
  set: (ticks: string[]) => {
    lastUsed.value ??= using.value;
    lastTab.value ??= tab.value;
    numbers.value = ticks;
  },
});
const ticked = computed(() => payable.value.filter((i) => chosen.value.includes(i.number)));
// The ways every invoice ticked takes; those of them the field takes; and whether PayPal is one.
const taken = computed(() => ways.value.filter((w) => ticked.value.every((i) => i.methods.includes(w))));
const fieldWays = computed(() => taken.value.filter((m): m is PayMethod => m !== "paypal"));
const palOffered = computed(() => taken.value.includes("paypal"));
// The saved ones that can pay them, but for a card that has run out. A saved PayPal account makes PayPal's own row
// another one.
const usable = computed(() => (pay.value?.saved ?? []).filter((m) => taken.value.includes(m.method) && !expired(m)));
const palSaved = computed(() => usable.value.some((m) => m.method === "paypal"));
// How: what was chosen last, while it can pay the invoices ticked, or else the first that can, as when the page opens:
// the newest saved, or the field, or PayPal's own row while it is all there is. The field's tab is chosen the same way.
const lastUsed = ref<number | null>(null);
const using = computed({
  get: () => {
    const last = lastUsed.value;
    if (last === PAYPAL ? palOffered.value : last === 0 ? field.value : usable.value.some((m) => m.id === last)) {
      return last!;
    }
    return usable.value[0]?.id ?? (palOffered.value && !field.value ? PAYPAL : 0);
  },
  set: (id: number) => (lastUsed.value = id),
});
const field = computed(() => fieldWays.value.length > 0);
const lastTab = ref<PayMethod | null>(null);
const tab = computed({
  get: () => fieldWays.value.find((m) => m === lastTab.value) ?? fieldWays.value[0] ?? "card",
  set: (m: PayMethod) => (lastTab.value = m),
});
// How much: all of it, or a part, of least or more, while each of the invoices ticked may be paid in part.
const least = computed(() => (ticked.value.every((i) => i.parts) ? (pay.value?.least ?? 0) : 0));
const all = ref(true);
const whole = computed({ get: () => all.value || least.value === 0, set: (w: boolean) => (all.value = w) });
const part = ref("");
const savedChosen = computed(() => usable.value.find((m) => m.id === using.value) ?? null);
const method = computed<PayWay>(() => savedChosen.value?.method ?? (using.value === PAYPAL ? "paypal" : tab.value));
// PayPal sends the customer back with a query of its own beside the server's (its token, and PayerID once approved),
// and one who gave up there with cancelled=1, which the server put in the address it gave PayPal.
const fromPayPal = typeof route.query.token === "string";
const leftPayPal = ref(false);
// Every invoice starts ticked, or only the one the page was opened for, once what is owed is first read: on opening, or
// on trying again after a read that failed. An invoice asked for that is not owed any more (paid since, say) ticks them
// all. Back from PayPal's page, PayPal's own row is chosen.
const only = typeof route.query.invoice === "string" ? route.query.invoice : "";
watch(pay, (p, before) => {
  if (p && !before) {
    const all = payable.value.map((i) => i.number);
    numbers.value = all.includes(only) ? [only] : all;
    lastUsed.value = fromPayPal ? PAYPAL : null;
  }
});
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");
const paying = usePayOnline(
  {
    // The page after paying says what came of it. A customer who has gone on to another page meanwhile stays there, and
    // is told in its first words, by the number of the receipt, as the portal names a payment.
    paid: async (tried) => {
      if (!(await router.push({ name: "portal-paid", params: { number: tried.number } }))) {
        const said = tried.status === "processing" ? "paymentDone.onItsWay" : "paymentDone.title";
        toasts.success(t(said), receiptNumber(tried.number));
      }
    },
    changed: () => load.load(),
  },
  {
    pay: payOnline,
    askAfter,
    stripeKey: () => (pay.value?.provider === "stripe" ? pay.value.publishable_key : ""),
  },
);
const bankOpen = ref(false);
watch(paying.waiting, (w) => (bankOpen.value = !!w));
// What was typed into the field is marked as refused, unless it was a saved one that was, or PayPal declined it.
let paidSaved = false;
watch(paying.declined, (code) => {
  const way = paying.method.value;
  if (code && code !== NOT_APPROVED && !paidSaved && way !== "paypal") {
    element.value?.refuse(way);
  }
});
onMounted(async () => {
  const back = route.query.paying;
  if (typeof back === "string" && back) {
    const left = route.query.cancelled === "1";
    await router.replace({ query: {} });
    if (left) {
      leftPayPal.value = true;
    } else {
      void paying.returned(back, fromPayPal ? "paypal" : "card");
    }
  }
  if (business.portal.pay) {
    await load.load();
  }
});

const due = computed(() => sum(ticked.value.map((i) => i.owed)));
const partRead = computed(() => parseMoney(part.value, pay.value?.currency ?? "USD", locale.value));
const amount = computed(() => (whole.value ? due.value : (partRead.value ?? 0)));
// The part typed, said wrong only once something is typed: less than the least, or more than is owed.
const partWrong = computed(() => {
  if (whole.value || part.value.trim() === "") {
    return "";
  }
  const read = partRead.value;
  if (read === null) {
    return t("portalPay.partUnread");
  }
  if (read < least.value) {
    return t("portalPay.partLeast", { amount: say(least.value) });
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

// What the invoices ticked do not take: which cannot be paid by one of the ways, "INV-2026-0406 can't be paid by card.",
// and, ticked with one that can, which cannot be paid in part.
const notBy = computed(() => {
  const numbers = new Map<string, string[]>();
  for (const i of ticked.value) {
    const left = ways.value.filter((w) => !i.methods.includes(w));
    if (left.length > 0) {
      const by = either(wayNames(left));
      numbers.set(by, [...(numbers.get(by) ?? []), i.number]);
    }
  }
  return sentences([...numbers].map(([by, of]) => t("portalPay.notBy", { numbers: every(of), ways: by })));
});
const notInPart = computed(() =>
  ticked.value.some((i) => i.parts) ? every(ticked.value.filter((i) => !i.parts).map((i) => i.number)) : "",
);

// ---- the fee, which follows the way chosen, and none at all while the customer's fees are waived
const feesOff = computed(() => !!pay.value?.fees_off);
const feeOn = computed(() => {
  const f = pay.value?.card_fee;
  return !!f && (f.percent > 0 || f.fixed > 0);
});
const palFeeOn = computed(() => {
  const f = pay.value?.paypal_fee;
  return !!f && (f.percent > 0 || f.fixed > 0);
});
// The fee as a card's tag and the summary's line say it: "3%", "2.9% + $0.30", "$0.50"; and PayPal's.
const feeSaid = computed(() => {
  const f = pay.value!.card_fee;
  return feeTerms(f.percent, f.fixed, pay.value!.currency, locale.value);
});
const palFeeSaid = computed(() => {
  const f = pay.value!.paypal_fee;
  return feeTerms(f.percent, f.fixed, pay.value!.currency, locale.value);
});
const fee = computed(() => {
  const p = pay.value;
  if (!p || taken.value.length === 0) {
    return 0;
  }
  if (method.value === "card") {
    return cardFee(p.card_fee.percent, p.card_fee.fixed, amount.value);
  }
  return method.value === "paypal" ? payPalFee(p.paypal_fee.percent, p.paypal_fee.fixed, amount.value) : 0;
});
const total = computed(() => amount.value + fee.value);
const bankSaves = computed(
  () => method.value !== "bank_account" && fee.value > 0 && fieldWays.value.includes("bank_account"),
);
// Pay can be pressed once there is something to pay, and a way to pay it, with a saved one or PayPal chosen, or the
// field of the way chosen ready to take one; never by staff viewing as the customer.
const canPay = computed(
  () =>
    !viewing.value &&
    (savedChosen.value !== null || using.value === PAYPAL || (field.value && (element.value?.ready ?? false))) &&
    ticked.value.length > 0 &&
    amount.value > 0 &&
    !partWrong.value,
);
function payNow(): void {
  if (!canPay.value || paying.busy.value) {
    return;
  }
  leftPayPal.value = false;
  const invoices = ticked.value.map((i) => i.number);
  const [paid, how, saved] = [amount.value, method.value, savedChosen.value];
  paidSaved = saved !== null;
  void paying.pay(how, async () => {
    if (saved) {
      return { invoices, amount: paid, method: how, token: "", saved: saved.id };
    }
    if (how === "paypal") {
      return { invoices, amount: paid, method: how, token: "" };
    }
    const token = await element.value?.token();
    return token ? { invoices, amount: paid, method: how, token } : null;
  });
}
// A saved one as its row says it: "Visa ••4242", and under it "Expires 04/28 · saved", or "PayPal", and under it its
// address, with ", and autopay uses it" after the one autopay charges; and the fee it adds, beside it: "+3% fee", "No
// fee" for a bank account, nothing while fees are waived.
const savedName = (m: SavedMethod) => words.how(wayOf(m));
const savedLine = (m: SavedMethod): string => {
  const said = m.autopay ? "autopay" : "saved";
  if (m.method === "paypal") {
    return t(`portalPay.${said}PayPal`, { email: m.email });
  }
  return m.method === "card" && expiry(m)
    ? t(`portalPay.${said}Card`, { expiry: expiry(m) })
    : t(`portalPay.${said}Bank`);
};
const savedTag = (m: SavedMethod): string => {
  switch (m.method) {
    case "card":
      return feeOn.value ? t("portalPay.feeTag", { fee: feeSaid.value }) : "";
    case "paypal":
      return palFeeOn.value ? t("portalPay.feeTag", { fee: palFeeSaid.value }) : "";
    default:
      return feesOff.value ? "" : t("portalPay.noFee");
  }
};
// The row of the field, under the saved ones and PayPal: what may be typed into it, and what it costs, which is not
// said while fees are waived. With nothing saved it is not another one.
const anotherTitle = computed(() => {
  const w = fieldWays.value;
  const words = usable.value.length > 0 ? "another" : "field";
  return w.length > 1 ? t(`portalPay.${words}.both`) : t(`portalPay.${words}.${w[0] ?? "card"}`);
});
const anotherSub = computed(() => {
  if (feesOff.value) {
    return "";
  }
  if (!feeOn.value || !fieldWays.value.includes("card")) {
    return t("portalPay.noFee");
  }
  return fieldWays.value.includes("bank_account")
    ? t("portalPay.anotherFee", { fee: feeSaid.value })
    : t("portalPay.anotherCardFee", { fee: feeSaid.value });
});
// The summary's fee line, by the way chosen: "Card processing fee, 3%", "PayPal processing fee, 3.5%", or the way's
// name while it costs nothing more, which is no line at all while fees are waived.
const feeLine = computed(() => {
  switch (method.value) {
    case "card":
      return feeOn.value ? t("portalPay.feeLine", { fee: feeSaid.value }) : t("portalPay.methods.card");
    case "paypal":
      return palFeeOn.value ? t("portalPay.payPalFeeLine", { fee: palFeeSaid.value }) : t("portalPay.methods.paypal");
    default:
      return t("portalPay.bankLine");
  }
});
// The note under Pay: what a saved one is charged, or what PayPal charges, then how long a bank payment takes to
// clear, or what a bank account would save.
const payNote = computed(() => {
  const said: string[] = [];
  if (savedChosen.value) {
    said.push(
      savedChosen.value.method === "paypal"
        ? t("portalPay.chargedToPayPal")
        : t("portalPay.chargedTo", { method: savedName(savedChosen.value) }),
    );
  } else if (method.value === "paypal") {
    said.push(t("portalPay.payPalCharges", { amount: say(total.value) }));
  }
  if (method.value === "bank_account") {
    said.push(t("portalPay.bankClearsInvoices"));
  } else if (bankSaves.value) {
    said.push(t("portalPay.bankSaves", { amount: say(fee.value) }));
  }
  return sentences(said);
});
// Under the summary, paying with one saved, or with PayPal, as no field says where the details go: through whom it
// is paid, and what the business never sees.
const secure = computed(() => {
  const way = savedChosen.value?.method ?? (method.value === "paypal" ? "paypal" : "");
  if (!way) {
    return "";
  }
  const name = business.facts?.name;
  return name ? t(`portalPay.paidThrough.${way}`, { business: name }) : t(`portalPay.paidThroughNoName.${way}`);
});
// The declined alert, its first sentence in bold: what the bank, or PayPal, said, and what to try instead.
const declinedSaid = computed(() => declined(paying.declined.value, paying.method.value, taken.value, feeOn.value));
const sub = computed(() => {
  const n = payable.value.length;
  return pay.value ? t("portalPay.sub", { n, amount: say(sum(payable.value.map((i) => i.owed))) }, n) : "";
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
  <div v-if="!business.portal.pay" class="card">
    <div class="card-body">
      <PortalTurnedOff what="pay" />
    </div>
  </div>
  <div v-else-if="load.error.value && !pay" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="pay && business.portal.pay">
    <div v-if="ways.length === 0" class="alert alert-info d-flex gap-2 align-items-start">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="min-w-0">
        {{
          business.facts?.name
            ? t("portalPay.notOnline", { business: business.facts.name })
            : t("portalPay.notOnlineNoName")
        }}
      </div>
    </div>
    <div v-else-if="payable.length === 0" class="card">
      <div class="card-body">
        <EmptyState v-if="elsewhere.length > 0" :title="t('portalPay.nothingOnline')">
          <NotPaidHere :numbers="elsewhere" />
        </EmptyState>
        <EmptyState v-else :title="t('portalPay.nothing')">{{ t("portalPay.nothingSub") }}</EmptyState>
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
                <label v-for="inv in payable" :key="inv.number" class="list-group-item d-flex align-items-center gap-3">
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
                <input
                  :id="ids.all"
                  v-model="whole"
                  class="form-check-input"
                  type="radio"
                  :name="ids.much"
                  :value="true"
                />
                <label class="form-check-label" :for="ids.all">{{ t("portalPay.all", { amount: say(due) }) }}</label>
              </div>
              <template v-if="least > 0">
                <div class="form-check mt-1">
                  <input
                    :id="ids.part"
                    v-model="whole"
                    class="form-check-input"
                    type="radio"
                    :name="ids.much"
                    :value="false"
                  />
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
                      :placeholder="zero"
                      inputmode="decimal"
                      :disabled="whole"
                      :aria-label="t('portalPay.partAmount')"
                      :aria-describedby="ids.partHelp"
                    />
                  </div>
                </div>
                <div :id="ids.partHelp" class="form-text ps-4" :class="{ 'text-danger': partWrong }">
                  {{ partWrong || t("portalPay.partHelp", { amount: say(least) }) }}
                </div>
              </template>
              <div v-else-if="notInPart" class="form-text ps-4">
                {{ t("portalPay.notInPart", { numbers: notInPart }) }}
              </div>
              <p v-if="elsewhere.length > 0" class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
                <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
                <span><NotPaidHere :numbers="elsewhere" /></span>
              </p>
            </div>
          </div>
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2 :id="ids.how">{{ t("portalPay.how") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div v-if="leftPayPal" class="alert alert-info d-flex gap-2 align-items-start mb-3" role="status">
                <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">{{ t("portalPay.leftPayPal") }}</div>
              </div>
              <div v-if="declinedSaid" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
                <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">
                  <b>{{ declinedSaid.title }}</b> {{ declinedSaid.rest }}
                </div>
              </div>
              <div v-if="taken.length === 0" class="alert alert-info d-flex gap-2 align-items-start mb-0" role="status">
                <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">
                  <b>{{ t("portalPay.notTogether") }}</b> {{ notBy }} {{ t("portalPay.oneAtATime") }}
                </div>
              </div>
              <div
                v-if="usable.length > 0 || palOffered"
                class="d-grid gap-2"
                role="radiogroup"
                :aria-labelledby="ids.how"
              >
                <label v-for="m in usable" :key="m.id" class="bc-method" :class="{ on: using === m.id }">
                  <input
                    v-model="using"
                    class="form-check-input flex-none m-0"
                    type="radio"
                    :name="ids.how"
                    :value="m.id"
                    :aria-label="savedName(m)"
                  />
                  <BrandMark :way="wayOf(m)" />
                  <span class="grow">
                    <span class="d-block fw-semibold">{{ savedName(m) }}</span>
                    <span class="d-block small text-body-secondary" :class="{ 'text-break': m.method === 'paypal' }">{{
                      savedLine(m)
                    }}</span>
                  </span>
                  <span class="small text-body-secondary text-nowrap">{{ savedTag(m) }}</span>
                </label>
                <label v-if="palOffered" class="bc-method" :class="{ on: using === PAYPAL }">
                  <input
                    v-model="using"
                    class="form-check-input flex-none m-0"
                    type="radio"
                    :name="ids.how"
                    :value="PAYPAL"
                    :aria-label="palSaved ? t('portalPay.paypal.another') : t('portalPay.methods.paypal')"
                  />
                  <BrandMark :way="{ method: 'paypal', reference: '' }" />
                  <span class="grow">
                    <span class="d-block fw-semibold">{{
                      palSaved ? t("portalPay.paypal.another") : t("portalPay.methods.paypal")
                    }}</span>
                    <span class="d-block small text-body-secondary">{{
                      palSaved ? t("portalPay.paypal.anotherSub") : t("portalPay.paypal.sub")
                    }}</span>
                  </span>
                  <span v-if="palFeeOn" class="small text-body-secondary text-nowrap">
                    {{ t("portalPay.feeTag", { fee: palFeeSaid }) }}
                  </span>
                </label>
                <label v-if="field" class="bc-method" :class="{ on: using === 0 }">
                  <input
                    v-model="using"
                    class="form-check-input flex-none m-0"
                    type="radio"
                    :name="ids.how"
                    :value="0"
                    :aria-label="anotherTitle"
                  />
                  <span class="bc-brand" aria-hidden="true"><i class="bi bi-plus-lg"></i></span>
                  <span class="grow">
                    <span class="d-block fw-semibold">{{ anotherTitle }}</span>
                    <span v-if="anotherSub" class="d-block small text-body-secondary">{{ anotherSub }}</span>
                  </span>
                </label>
              </div>
              <PayElement
                v-if="ways.some((w) => w !== 'paypal')"
                v-show="using === 0 && field"
                ref="element"
                v-model:method="tab"
                :class="{ 'mt-3': usable.length > 0 || palOffered }"
                :methods="fieldWays"
                :fee="feeOn ? feeSaid : ''"
                :fees-off="feesOff"
                :provider="pay.provider"
                :publishable-key="pay.publishable_key"
                :amount="total"
                :currency="pay.currency"
                :labelledby="ids.how"
              />
              <p v-if="using === PAYPAL" class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
                <i class="bi bi-box-arrow-up-right flex-none mt-1" aria-hidden="true"></i>
                <I18nT
                  v-if="pay.paypal_saving && !palSaved && session.can('methods') && business.portal.save_methods"
                  keypath="portalPay.paypal.opensSave"
                  tag="span"
                  scope="global"
                >
                  <template #methods>
                    <RouterLink :to="{ name: 'portal-methods' }">{{ t("portal.methods") }}</RouterLink>
                  </template>
                </I18nT>
                <span v-else>{{ t("portalPay.paypal.opens") }}</span>
              </p>
              <p v-if="using === 0 && field" class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
                <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
                <I18nT
                  v-if="session.can('methods') && business.portal.save_methods"
                  :keypath="tab === 'card' ? 'portalPay.notSavedCard' : 'portalPay.notSavedBank'"
                  tag="span"
                  scope="global"
                >
                  <template #methods>
                    <RouterLink :to="{ name: 'portal-methods' }">{{ t("portal.methods") }}</RouterLink>
                  </template>
                </I18nT>
                <span v-else>{{
                  tab === "card" ? t("portalPay.notSavedCardOnly") : t("portalPay.notSavedBankOnly")
                }}</span>
              </p>
              <p v-if="notBy && taken.length > 0" class="small text-body-secondary d-flex gap-2 mt-2 mb-0">
                <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
                <span>{{ notBy }}</span>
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
            <BaseFigure :said="say(total)" plain />
            <div class="mt-3">
              <div v-for="s in shares" :key="s.number" class="bc-row-line">
                <span class="text-body-secondary">{{ s.number }}</span>
                <span class="text-end">{{ say(s.amount) }}</span>
              </div>
              <div v-if="taken.length > 0 && (fee > 0 || !feesOff)" class="bc-row-line">
                <span class="text-body-secondary">{{ feeLine }}</span>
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
              <div class="flex-grow-1 min-w-0">
                {{ paying.method.value === "paypal" ? t("portalPay.processingPayPal") : t("portalPay.processing") }}
              </div>
            </div>
            <div v-if="using === PAYPAL" class="d-grid mt-3">
              <PayPalButton :disabled="!canPay" :busy="paying.busy.value" @pay="payNow" />
            </div>
            <button
              v-else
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
            <p v-if="payNote" class="small text-body-secondary mt-3 mb-0">{{ payNote }}</p>
            <div v-if="secure" class="bc-secure">
              <i class="bi bi-lock-fill" aria-hidden="true"></i>
              {{ secure }}
            </div>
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
