<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onMounted, useId, useTemplateRef, type WritableComputedRef } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords, type Way } from "@/features/payments/composables/usePaymentWords";
import type { ExpiringCard, Setting, Value } from "@/features/settings/api";
import AutopayNow from "@/features/settings/components/AutopayNow.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { getSubscriptions } from "@/features/subscriptions/api";
import ChoiceRadios from "@/features/taxes/components/ChoiceRadios.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { addDays, calendarDay, longDay, shortDay } from "@/utils/dates";
import { feeTerms } from "@/utils/fees";
import { readWhole } from "@/utils/numbers";
import { todayIn } from "@/utils/zones";

// Settings › Autopay & retries: how a customer's saved card, bank account or PayPal account pays their subscriptions'
// invoices, with nobody at the keyboard. Admins and Billing change it (settings.payments, "the payment methods, the
// fees and autopay"); the other roles that may see settings see it.
//
// The rules can be set before a payment provider is connected, as the drawing has it: the page says above them that
// autopay charges nobody until Stripe or PayPal is, and leads to Payments, where they are.
//
// The customer's words are BillCycle's own until somebody writes others, as the card fee's are on Payments, and
// BillCycle's follow the business's name, what autopay charges, when, and the fees: the box shows them, so that what
// the customer agrees to is always in front of whoever changes these. Written back exactly as BillCycle would put them,
// they are BillCycle's own again. While each customer chooses, they are the words of a customer who starts on the issue
// date. While customers can save a PayPal account, as the server says they can in the business's currency, the words
// name one, and PayPal's fee beside the card's.
//
// Under Charge bank accounts too is how many customers' autopay charges one now, and, once it is turned off but not
// saved yet, what saving it does to them (AutopayNow).
//
// PayPal accounts are charged whenever customers can save one, which Payments decides (Saved PayPal accounts), so the
// row has nothing to change: it says so, or that they are not while nobody can save one, how many customers' autopay
// charges one now, and, before PayPal is connected, that it waits for it.
//
// Telling the customer first is one row of two settings, whether and how long before, and so is what happens after the
// last try, the invoice and the subscription: each row is changed when either of its settings is, and the bar counts it
// once. The days to try again are boxes, as many as there are days, kept as one setting ("3,7,14"): a box left empty
// is dropped, and Add a try adds one, up to six. The boxes hold what is typed in them, so that emptying one does not
// move the others under the cursor; what is read, saved, discarded or reset fills them afresh, in order. As it plays
// out works the days out from today, where the business is, as the boxes stand.
//
// Expiring soon lists the saved cards that stop working in the next two months, the soonest first, each by its card and
// its customer, who is a link for those who may see customers.
//
// On autopay now counts, from the subscriptions, how many of the active ones autopay charges, and what share, with the
// way to them; it is for those who may see customers, whose subscriptions they are. Before a payment provider is
// connected it says no one can be yet. Under the support code's switch is the last time staff turned autopay on with
// one, the customer a link to their page and See how to their Payment methods, for those who may see customers. Under
// When to charge, as drawn, is how many customers autopay charges on each day now: the day each chose, or, while an
// Admin fixes one for everyone, that one. It says what is saved, and so changes with a save, not with the choice before
// it is saved. As it plays out takes a charge declined today, where the drawing takes an invoice being tried.
const BEFORE = ["email_before", "email_before_days"];
const LAST = ["after_last", "pause_subscription"];
const MAX_TRIES_AGAIN = 6;
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = [
  "support_code",
  "agreement",
  "bank_accounts",
  "charge_on",
  ...BEFORE,
  "retry_days",
  "email_failed",
  ...LAST,
  "tell_staff",
  "expiry_reminder",
];

const { t, te, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("autopay");
const { values, settings, refused } = form;
const ids = { code: useId(), banks: useId(), before: useId(), failed: useId(), pause: useId(), staff: useId() };
const canSeeCustomers = computed(() => session.can("customers.read"));
const onNow = useLoad(() => getSubscriptions({ limit: 1 }));
onMounted(() => {
  void form.load();
  if (canSeeCustomers.value) {
    void onNow.load();
  }
});
const onNowSaid = computed(() => {
  const f = onNow.data.value?.figures;
  if (!f) {
    return null;
  }
  const share = new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 0 }).format(
    f.active > 0 ? f.autopay_count / f.active : 0,
  );
  return {
    count: t("autopaySettings.onNowCount", { n: f.autopay_count, of: f.active }, f.active),
    share: t("autopaySettings.onNowShare", { share }),
  };
});

const canChange = computed(() => session.can("settings.payments"));

// switchOf is a switch's setting as its checkbox holds it.
function switchOf(name: string): WritableComputedRef<boolean> {
  return computed({
    get: () => values[name] === true,
    set: (on: boolean) => (values[name] = on),
  });
}
const code = switchOf("support_code");
const banks = switchOf("bank_accounts");
const before = switchOf("email_before");
const failed = switchOf("email_failed");
const pause = switchOf("pause_subscription");
const staff = switchOf("tell_staff");
// choiceOf is a setting of a fixed few as its radios or select hold it: text, or a whole number.
function choiceOf(name: string): WritableComputedRef<string> {
  return computed({
    get: () => String(values[name] ?? ""),
    set: (v: string) => (values[name] = typeof settings.value[name]?.default === "number" ? Number(v) : v),
  });
}
const chargeOn = choiceOf("charge_on");
const beforeDays = choiceOf("email_before_days");
const afterLast = choiceOf("after_last");
const remind = choiceOf("expiry_reminder");
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];

const onOff = (v: Value | null | undefined): string =>
  v === true ? t("autopaySettings.on") : t("autopaySettings.off");
const known = (key: string, v: Value | null | undefined): string => {
  const k = `autopaySettings.${key}.${String(v ?? "")}`;
  return te(k) ? t(k) : String(v ?? "");
};

// BillCycle's own words for the agreement, as the settings and the fees stand: what the portal shows a customer turning
// autopay on before they choose a card, a bank account or a PayPal account, which the server writes in the same words
// (documents.Agreement), the fees a paragraph of their own. A PayPal account is named, and PayPal's fee, while one can
// be saved.
const business = computed(() => String(form.other("general", "business_name")?.value ?? ""));
const pal = computed(() => form.paypal.value?.saving === true);
// feeOf is the fee Payments adds to each payment by card ("card_fee") or PayPal ("paypal_fee"), in words ("3% +
// $0.30"); "" while it is off, or nothing, as the server has it.
function feeOf(name: "card_fee" | "paypal_fee"): string {
  const percent = Number(form.other("payments", `${name}_percent`)?.value ?? 0);
  const fixed = Number(form.other("payments", `${name}_fixed`)?.value ?? 0);
  if (form.other("payments", name)?.value !== true || (percent <= 0 && fixed <= 0)) {
    return "";
  }
  return feeTerms(percent, fixed, String(form.other("general", "currency")?.value ?? "USD"), locale.value);
}
const fee = computed(() => {
  const card = feeOf("card_fee");
  const paypal = pal.value ? feeOf("paypal_fee") : "";
  const bank = banks.value ? "Bank" : "";
  if (card && paypal) {
    return t(`autopaySettings.agreementFeeBoth${bank}`, { fee: card, paypal });
  }
  if (paypal) {
    return t("autopaySettings.agreementFeePayPal", { fee: paypal });
  }
  return card ? t(`autopaySettings.agreementFee${bank}`, { fee: card }) : "";
});
const methodsSaid = computed(() => {
  if (pal.value) {
    return banks.value ? t("autopaySettings.agreementAny") : t("autopaySettings.agreementCardOrPayPal");
  }
  return banks.value ? t("autopaySettings.agreementCardOrBank") : t("autopaySettings.agreementCard");
});
const ownAgreement = computed(() => {
  const said = t("autopaySettings.agreementWords", {
    business: business.value,
    methods: methodsSaid.value,
    when: chargeOn.value === "due" ? t("autopaySettings.agreementDue") : t("autopaySettings.agreementIssued"),
  });
  return fee.value ? `${said}\n\n${fee.value}` : said;
});

// PayPal accounts: how autopay charges one, with PayPal's fee while Payments adds one; and how many customers' autopay
// charges one now, which the server counts.
const palHelp = computed(() => {
  const named = business.value || t("autopaySettings.yourBusiness");
  const paypal = feeOf("paypal_fee");
  return paypal
    ? t("autopaySettings.paypalHelp", { fee: paypal, business: named })
    : t("autopaySettings.paypalHelpNoFee", { business: named });
});
const palCount = computed(() => form.paypal.value?.autopay ?? null);
// palCharged is whether it charges them at all: saving says it of the business's own currency, and a customer billed in
// another may have one it charges all the same.
const palCharged = computed(() => pal.value || !!palCount.value);
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const chargeNow = computed(() => {
  const d = form.chargeDays.value;
  return d
    ? t("autopaySettings.chargeNow", {
        issued: t("autopaySettings.chargeNowIssued", { n: count(d.issued) }, d.issued),
        due: t("autopaySettings.chargeNowDue", { n: count(d.due) }, d.due),
      })
    : "";
});
const agreement = computed({
  get: () => String(values.agreement ?? "") || ownAgreement.value,
  set: (s: string) => (values.agreement = s.trim() === ownAgreement.value ? "" : s),
});
const agreementSaid = (v: Value | null | undefined): string => String(v ?? "") || t("autopaySettings.ownAgreement");

// The days to try again, as the setting keeps them and as the boxes show them.
const itemsOf = (v: Value | null | undefined): string[] =>
  String(v ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
const joined = (list: string[]): string =>
  list
    .map((b) => readWhole(b, locale.value))
    .filter(Boolean)
    .join(",");
const boxes = form.boxOf(
  "retry_days",
  (v) => {
    const items = itemsOf(v);
    return items.length > 0 ? items : [""];
  },
  joined,
);
const boxList = useTemplateRef<HTMLElement>("boxList");
function typed(i: number, e: Event): void {
  boxes.value = boxes.value.map((b, at) => (at === i ? (e.target as HTMLInputElement).value : b));
}
async function addTry(): Promise<void> {
  boxes.value = [...boxes.value, ""];
  await nextTick();
  boxList.value?.querySelectorAll("input")[boxes.value.length - 1]?.focus();
}
// The days are listed as drawn, "3, 7 and 14".
const list = useDayList();
function retriesSaid(v: Value | null | undefined): string {
  const items = itemsOf(v);
  if (items.length === 0) {
    return t("autopaySettings.noRetries");
  }
  return t("autopaySettings.retriesSaid", { list: list(items) }, items.length === 1 ? Number(items[0]) : 2);
}
// The tries in all, as the boxes stand: the first, and each day to try again that reads as a day.
const retries = computed(() =>
  itemsOf(values.retry_days)
    .map(Number)
    .filter((n) => Number.isInteger(n) && n > 0),
);

// As it plays out: a charge declined today, where the business is, and each day it would be tried again.
const today = computed(() => todayIn(String(form.other("general", "time_zone")?.value ?? "UTC")));
const tries = computed(() => [today.value, ...retries.value.map((n) => addDays(today.value, n))]);
const playsOut = computed(() => {
  const [, next] = tries.value;
  const last = tries.value[tries.value.length - 1]!;
  if (!next) {
    return t("autopaySettings.notAgain");
  }
  return next === last
    ? t("autopaySettings.nextIsLast", { next: longDay(next) })
    : t("autopaySettings.nextAndLast", { next: longDay(next), last: longDay(last) });
});
const tryTone = (i: number) => (i === 0 ? "danger" : i === 1 ? "primary" : "secondary");
const tryIcon = (i: number) => (i === 0 ? "x-lg" : i === 1 ? "clock" : "");

// The choices in words, as the radios and selects offer them and the source lines say them.
const chargeOns = computed(() =>
  choicesOf("charge_on").map((c) => ({
    value: c,
    label: known("chargeOns", c),
    help: known("chargeOnHelps", c),
  })),
);
const afterLasts = computed(() => choicesOf("after_last").map((c) => ({ value: c, label: known("afterLasts", c) })));
const daysBefore = (n: Value | null | undefined): string =>
  t("autopaySettings.daysBefore", { n: Number(n) }, Number(n));
const reminderSaid = (n: Value | null | undefined): string =>
  Number(n) === 0 ? t("autopaySettings.remindOff") : t("autopaySettings.remindDays", { n: Number(n) });
function beforeSaid(on: Value | null | undefined, days: Value | null | undefined): string {
  return on === true ? daysBefore(days) : onOff(false);
}
function lastSaid(after: Value | null | undefined, paused: Value | null | undefined): string {
  const said = known("afterLastSaid", after);
  return paused === true ? t("autopaySettings.alsoPaused", { after: said }) : said;
}

// rowOf is what a row shows of its settings: where their values came from, whether one is changed and not saved, and
// what the server refused in them. A row of more than one setting is changed when any is, and set by whoever last
// changed one of them; said puts the row's settings in words, as saved and as by default.
function rowOf(names: string[], said: (value: (name: string) => Value | null | undefined) => string) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const first = settings.value[names[0] ?? ""];
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: first ? { ...first, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: names.some((n) => form.isDirty(n)),
    was: said((n) => settings.value[n]?.value),
    byDefault: said((n) => settings.value[n]?.default),
    error: names.includes(refused.setting) ? refused.message : "",
  };
}
const codeRow = computed(() => rowOf(["support_code"], (v) => onOff(v("support_code"))));
const agreementRow = computed(() => rowOf(["agreement"], (v) => agreementSaid(v("agreement"))));
const banksRow = computed(() => rowOf(["bank_accounts"], (v) => onOff(v("bank_accounts"))));
const chargeOnRow = computed(() => rowOf(["charge_on"], (v) => known("chargeOnSaid", v("charge_on"))));
const beforeRow = computed(() => rowOf(BEFORE, (v) => beforeSaid(v("email_before"), v("email_before_days"))));
const retryRow = computed(() => rowOf(["retry_days"], (v) => retriesSaid(v("retry_days"))));
const failedRow = computed(() => rowOf(["email_failed"], (v) => onOff(v("email_failed"))));
const lastRow = computed(() => rowOf(LAST, (v) => lastSaid(v("after_last"), v("pause_subscription"))));
const staffRow = computed(() => rowOf(["tell_staff"], (v) => onOff(v("tell_staff"))));
const remindRow = computed(() => rowOf(["expiry_reminder"], (v) => reminderSaid(v("expiry_reminder"))));
const resetAll = (names: string[]): void => names.forEach((n) => form.reset(n));

// An expiring card is marked and named as a payment by card is, and its expiry said as the card prints it, "01/27".
const payWords = usePaymentWords();
const wayOf = (e: ExpiringCard): Way => ({ method: "card", reference: "", card: e.brand, last4: e.last4 });
const printed = (e: ExpiringCard): string =>
  `${String(e.exp_month).padStart(2, "0")}/${String(e.exp_year % 100).padStart(2, "0")}`;

// What the bar counts is rows, as the person changed them: whether and how long before are one change, as are the
// invoice and the subscription after the last try.
const changes = computed(
  () => new Set(form.dirty.value.map((n) => (BEFORE.includes(n) ? "before" : LAST.includes(n) ? "last" : n))).size,
);
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.autopay')" :sub="t('autopaySettings.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <div
      v-if="form.ready.value && !form.online.value"
      class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-3"
      role="alert"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("autopaySettings.noProvider") }}</b> {{ t("autopaySettings.noProviderMore") }}
      </div>
      <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <RouterLink :to="{ name: 'admin-settings-payments' }" class="btn btn-sm btn-outline-secondary">
          {{ t("autopaySettings.connect") }}
        </RouterLink>
      </div>
    </div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('autopaySettings.who')" :sub="t('autopaySettings.whoSub')">
          <SettingRow v-if="canSeeCustomers" :title="t('autopaySettings.onNow')">
            <span v-if="!form.online.value" class="text-body-secondary">{{ t("autopaySettings.onNowNone") }}</span>
            <div v-else-if="onNow.error.value" class="text-danger">{{ onNow.error.value }}</div>
            <template v-else-if="onNowSaid">
              <div class="fw-semibold">{{ onNowSaid.count }}</div>
              <div class="small text-body-secondary">
                {{ onNowSaid.share }} ·
                <RouterLink :to="{ name: 'admin-subscriptions', query: { autopay: 'charged' } }">{{
                  t("autopaySettings.seeThem")
                }}</RouterLink>
              </div>
            </template>
            <template #source>
              <span>{{ t("autopaySettings.onNowSource") }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="codeRow"
            :title="t('autopaySettings.staff')"
            :help="t('autopaySettings.staffHelp')"
            @reset="form.reset('support_code')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.code"
                v-model="code"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.code">{{ t("autopaySettings.staffSwitch") }}</label>
            </div>
            <p v-if="form.lastCode.value" class="small text-body-secondary mt-2 mb-0" data-test="last-code">
              <I18nT keypath="autopaySettings.lastCode" scope="global">
                <template #who>{{ form.lastCode.value.by }}</template>
                <template #customer>
                  <RouterLink
                    v-if="canSeeCustomers"
                    :to="{ name: 'admin-customer', params: { slug: form.lastCode.value.customer.slug } }"
                    class="fw-semibold link-body-emphasis"
                    >{{ form.lastCode.value.customer.name }}</RouterLink
                  >
                  <template v-else>{{ form.lastCode.value.customer.name }}</template>
                </template>
                <template #day>{{ shortDay(form.lastCode.value.at) }}</template>
              </I18nT>
              <template v-if="canSeeCustomers">
                ·
                <RouterLink
                  :to="{ name: 'admin-customer-methods', params: { slug: form.lastCode.value.customer.slug } }"
                  >{{ t("autopaySettings.seeHow") }}</RouterLink
                >
              </template>
            </p>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="agreementRow"
            :title="t('autopaySettings.agreement')"
            :help="t('autopaySettings.agreementHelp')"
            resettable
            @reset="form.reset('agreement')"
          >
            <textarea
              v-model="agreement"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              rows="7"
              :aria-label="t('autopaySettings.agreementLabel')"
              :aria-describedby="c.describedby"
            ></textarea>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="banksRow"
            :title="t('autopaySettings.banks')"
            :help="t('autopaySettings.banksHelp')"
            @reset="form.reset('bank_accounts')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.banks"
                v-model="banks"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.banks">{{ t("autopaySettings.banksSwitch") }}</label>
            </div>
            <AutopayNow
              kind="bank_account"
              :n="form.bankAutopay.value"
              :stops="!banks && form.isDirty('bank_accounts')"
            />
          </SettingRow>
          <SettingRow :title="t('autopaySettings.paypal')" :help="palHelp" data-test="paypal-accounts">
            <span v-if="!form.paypal.value?.ready" class="text-body-secondary">{{
              t("autopaySettings.paypalWaits")
            }}</span>
            <template v-else>
              <span class="d-inline-flex align-items-center gap-2">
                <i
                  class="bi"
                  :class="palCharged ? 'bi-check-circle-fill text-success' : 'bi-dash-circle text-body-secondary'"
                  aria-hidden="true"
                ></i
                >{{ palCharged ? t("autopaySettings.charged") : t("autopaySettings.notCharged") }}
              </span>
              <div class="small text-body-secondary mt-2">
                <I18nT keypath="autopaySettings.paypalSaved" scope="global">
                  <template #payments>
                    <RouterLink :to="{ name: 'admin-settings-payments' }">{{
                      t("autopaySettings.payments")
                    }}</RouterLink>
                  </template>
                </I18nT>
                <template v-if="palCount !== null">
                  · {{ t("autopaySettings.paypalNow", { n: palCount }, palCount) }}</template
                >
              </div>
            </template>
            <template #source>
              <span>{{ t("autopaySettings.paypalSource") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('autopaySettings.when')">
          <SettingRow
            v-slot="c"
            v-bind="chargeOnRow"
            :title="t('autopaySettings.chargeOn')"
            @reset="form.reset('charge_on')"
          >
            <ChoiceRadios
              v-model="chargeOn"
              :options="chargeOns"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
            />
            <div v-if="chargeNow" class="small text-body-secondary mt-2" data-test="charge-now">{{ chargeNow }}</div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="beforeRow"
            :title="t('autopaySettings.before')"
            :help="t('autopaySettings.beforeHelp')"
            @reset="resetAll(BEFORE)"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.before"
                v-model="before"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.before">{{ t("autopaySettings.beforeSwitch") }}</label>
            </div>
            <div class="mt-2 bc-autopay-select">
              <select
                v-model="beforeDays"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('autopaySettings.howLong')"
                :aria-describedby="c.describedby"
                :disabled="!before"
              >
                <option v-for="d in choicesOf('email_before_days')" :key="d" :value="d">{{ daysBefore(d) }}</option>
              </select>
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('autopaySettings.fails')" :sub="t('autopaySettings.failsSub')">
          <SettingRow
            v-slot="c"
            v-bind="retryRow"
            :title="t('autopaySettings.retry')"
            :help="t('autopaySettings.retryHelp', { n: retries.length + 1 }, retries.length + 1)"
            @reset="form.reset('retry_days')"
          >
            <div ref="boxList" class="d-flex flex-wrap align-items-center gap-2">
              <div v-for="(box, i) in boxes" :key="i" class="bc-retry-day">
                <div class="input-group">
                  <input
                    :value="box"
                    class="form-control text-end"
                    :class="{ 'is-invalid': c.invalid }"
                    inputmode="numeric"
                    autocomplete="off"
                    :aria-label="t('autopaySettings.retryLabel', { n: i + 1 })"
                    :aria-describedby="c.describedby"
                    @input="typed(i, $event)"
                  />
                  <span class="input-group-text">{{ t("autopaySettings.days") }}</span>
                </div>
              </div>
            </div>
            <div v-if="boxes.length < MAX_TRIES_AGAIN" class="mt-2">
              <button
                type="button"
                class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                @click="addTry"
              >
                <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("autopaySettings.addTry") }}
              </button>
            </div>
          </SettingRow>
          <SettingRow :title="t('autopaySettings.playsOut')" :help="t('autopaySettings.playsOutHelp')">
            <div class="d-flex flex-wrap gap-2">
              <BaseChip v-for="(day, i) in tries" :key="i" :tone="tryTone(i)" :icon="tryIcon(i)">
                {{ t("autopaySettings.tryOn", { n: i + 1, day: calendarDay(day) }) }}
              </BaseChip>
            </div>
            <div class="small text-body-secondary mt-2">{{ playsOut }}</div>
            <template #source>
              <span>{{ t("autopaySettings.workedOut") }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="failedRow"
            :title="t('autopaySettings.failed')"
            :help="t('autopaySettings.failedHelp')"
            @reset="form.reset('email_failed')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.failed"
                v-model="failed"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.failed">{{ t("autopaySettings.failedSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow v-slot="c" v-bind="lastRow" :title="t('autopaySettings.afterLast')" @reset="resetAll(LAST)">
            <ChoiceRadios
              v-model="afterLast"
              :options="afterLasts"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
            />
            <div class="form-check mt-2">
              <input :id="ids.pause" v-model="pause" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.pause">{{ t("autopaySettings.pauseSubscription") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="staffRow"
            :title="t('autopaySettings.tellStaff')"
            :help="t('autopaySettings.tellStaffHelp')"
            @reset="form.reset('tell_staff')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.staff"
                v-model="staff"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.staff">{{ t("autopaySettings.tellStaffSwitch") }}</label>
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('autopaySettings.cards')">
          <SettingRow
            v-slot="c"
            v-bind="remindRow"
            :title="t('autopaySettings.remind')"
            :help="t('autopaySettings.remindHelp')"
            @reset="form.reset('expiry_reminder')"
          >
            <div class="bc-autopay-select">
              <select
                v-model="remind"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('autopaySettings.remindLabel')"
                :aria-describedby="c.describedby"
              >
                <option v-for="d in choicesOf('expiry_reminder')" :key="d" :value="d">{{ reminderSaid(d) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow :title="t('autopaySettings.expiring')">
            <ul v-if="form.expiring.value.length" class="list-unstyled mb-0 d-grid gap-2">
              <li v-for="e in form.expiring.value" :key="e.id" class="d-flex align-items-center gap-2">
                <BrandMark :way="wayOf(e)" />
                <span class="min-w-0">
                  <RouterLink
                    v-if="session.can('customers.read')"
                    :to="{ name: 'admin-customer', params: { slug: e.customer.slug } }"
                    class="fw-semibold link-body-emphasis"
                    >{{ e.customer.name }}</RouterLink
                  >
                  <span v-else class="fw-semibold">{{ e.customer.name }}</span>
                  <span class="d-block small text-body-secondary">{{
                    t("autopaySettings.expiringCard", { card: payWords.card(e.brand, e.last4), date: printed(e) })
                  }}</span>
                </span>
              </li>
            </ul>
            <span v-else class="text-body-secondary">{{ t("autopaySettings.noneExpiring") }}</span>
            <template #source>
              <span>{{ t("autopaySettings.expiringSource") }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('autopaySettings.newNumbers')" :help="t('autopaySettings.newNumbersHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("autopaySettings.alwaysOn") }}
            </span>
            <template #source>
              <span>{{ t("autopaySettings.byStripe") }}</span>
            </template>
          </SettingRow>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar :count="changes" :busy="form.busy.value" :read-only="!canChange" @discard="form.discard" />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
