<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId, type WritableComputedRef } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import type { Setting, Value, Wallets } from "@/features/settings/api";
import AutopayNow from "@/features/settings/components/AutopayNow.vue";
import PayPalConnection from "@/features/settings/components/PayPalConnection.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import StripeConnection from "@/features/settings/components/StripeConnection.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Settings › Payments: how customers pay. Admins and Billing change it (settings.payments); the other roles that may
// see settings see it.
//
// Stripe's section holds its connection (StripeConnection, which Admins alone change, and saves apart from the rest),
// what customers may pay with through it, cards and US bank accounts, and the card fee with the words the customer
// reads beside it. Apple Pay and Google Pay come with cards, and the line under their switch says whether Stripe offers
// both where customers pay, or what stands in the way. PayPal's holds its connection (PayPalConnection, the same), whether PayPal is offered, whether
// customers may save a PayPal account, and PayPal's own fee with its words. Paying online holds part payments, for
// every provider, and two rows of how BillCycle always works; and Payments recorded by hand the ways Record a payment
// offers. A fee is one row of three settings, as the drawing has it (whether there is one, its percent and its fixed
// part), and part payments one row of two (whether, and the least): each row is changed when any of its settings is,
// and the bar counts it once.
//
// Saving PayPal accounts needs PayPal to allow it for the business, which PayPal says when the keys are saved: while
// it does not, the switch is off and cannot be turned on, and the line under it says why in amber. The setting itself
// is kept as it was, for when PayPal does. Once PayPal takes payments, how many customers' autopay charges a saved
// account is under it too, and what turning it off, or PayPal, does to them before that is saved (AutopayNow).
//
// The customer's words are BillCycle's own until somebody writes others, and BillCycle's follow the fee: the box shows
// them, so that what the customer reads is always in front of whoever changes the fee. Written back exactly as BillCycle
// would put them, they are BillCycle's own again, and follow the fee from then on.
//
// The figures are text boxes with a numeric keypad, as every number typed in BillCycle is; each holds what is typed,
// and what is read, saved, discarded or reset fills it afresh. What does not read as a figure is sent as typed, for the
// server to say what is wrong with it beside its row. The fixed part and the least part payment are amounts in the
// business's currency, kept in its smallest unit.
//
// The drawing's Tax the fee is left out until a fee has rules to be taxed by, and its Venmo, which BillCycle doesn't
// offer.
const FEE = ["card_fee", "card_fee_percent", "card_fee_fixed"];
const PAYPAL_FEE = ["paypal_fee", "paypal_fee_percent", "paypal_fee_fixed"];
const PART = ["part_payments", "part_payment_least"];
const METHODS = ["check", "transfer", "cash", "other"];
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = [
  "offer_cards",
  "offer_bank_accounts",
  ...FEE,
  "card_fee_wording",
  "offer_paypal",
  "paypal_saving",
  ...PAYPAL_FEE,
  "paypal_fee_wording",
  ...PART,
  "hand_methods",
];

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("payments");
const { values, settings, refused } = form;
const ids = {
  cards: useId(),
  wallets: useId(),
  banks: useId(),
  fee: useId(),
  paypal: useId(),
  saving: useId(),
  paypalFee: useId(),
  part: useId(),
  methods: useId(),
};
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.payments"));
const currency = computed(() => String(form.other("general", "currency")?.value ?? "USD"));
const symbol = computed(() => currencySymbol(currency.value, locale.value));

// switchOf is a switch's setting as its checkbox holds it.
function switchOf(name: string): WritableComputedRef<boolean> {
  return computed({
    get: () => values[name] === true,
    set: (on: boolean) => (values[name] = on),
  });
}
const cards = switchOf("offer_cards");
const banks = switchOf("offer_bank_accounts");
const fee = switchOf("card_fee");
const offerPayPal = switchOf("offer_paypal");
const paypalFee = switchOf("paypal_fee");
const part = switchOf("part_payments");

// How Apple Pay and Google Pay stand, as StripeConnection says it; null while nothing is known.
const wallets = ref<Wallets | null>(null);

// PayPal's connection, as PayPalConnection says it: whether its keys are saved, and whether PayPal lets the business
// save accounts. Until PayPal has said, saving is not refused.
const paypal = reactive({ connected: false, vault: false });
const savingRefused = computed(() => paypal.connected && !paypal.vault);
const saving = computed({
  get: () => values.paypal_saving === true && !savingRefused.value,
  set: (on: boolean) => (values.paypal_saving = on),
});
// Not saved yet, either switch turned off stops autopay charging the PayPal accounts customers have saved.
const paypalStops = computed(() =>
  ["paypal_saving", "offer_paypal"].some((name) => values[name] !== true && form.isDirty(name)),
);
// The count of PayPal's payments this year is said once it is connected, as the drawing has it.
const paypalSub = computed(() => {
  const n = form.paypal.value?.payments;
  return paypal.connected && n !== null && n !== undefined
    ? t("paymentSettings.paypalSubCount", n)
    : t("paymentSettings.paypalSub");
});

// A percent as it is typed and read: with the reader's decimal mark, two places at most. An amount is the business's
// currency. What reads as neither is sent as typed.
const decimalMark = computed(
  () => new Intl.NumberFormat(locale.value).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".",
);
const percentTyped = (v: Value | null | undefined): string =>
  new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2, useGrouping: false }).format(Number(v ?? 0));
function percentRead(s: string): Value {
  const plain = s.trim().replace(decimalMark.value, ".");
  return /^\d+(\.\d+)?$/.test(plain) ? Number(plain) : s;
}
const amountTyped = (v: Value | null | undefined): string => moneyTyped(Number(v ?? 0), currency.value, locale.value);
const amountRead = (s: string): Value => parseMoney(s, currency.value, locale.value) ?? s;
const percent = form.boxOf("card_fee_percent", percentTyped, percentRead);
const fixed = form.boxOf("card_fee_fixed", amountTyped, amountRead);
const paypalPercent = form.boxOf("paypal_fee_percent", percentTyped, percentRead);
const paypalFixed = form.boxOf("paypal_fee_fixed", amountTyped, amountRead);
const least = form.boxOf("part_payment_least", amountTyped, amountRead);

// The fee in words, as the source lines and BillCycle's wording say it: "3%", "2.9% + $0.30", "$0.50".
const percentSaid = (v: Value | null | undefined): string =>
  new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 2 }).format(Number(v ?? 0) / 100);
function feeWords(p: Value | null | undefined, f: Value | null | undefined): string {
  const amount = money(Number(f ?? 0), currency.value, locale.value);
  if (Number(f ?? 0) > 0) {
    return Number(p ?? 0) > 0 ? t("paymentSettings.feeBoth", { percent: percentSaid(p), fixed: amount }) : amount;
  }
  return percentSaid(p);
}
const onOff = (v: Value | null | undefined): string =>
  v === true ? t("paymentSettings.on") : t("paymentSettings.off");
const methodsSaid = (v: Value | null | undefined): string =>
  String(v ?? "")
    .split(",")
    .filter((m) => METHODS.includes(m))
    .map((m) => t(`paymentSettings.methodSaid.${m}`))
    .join(", ");

// BillCycle's own words for a fee, the card's or PayPal's (key), which follow it, and offer the bank account where there
// is one to offer.
function wordingFor(
  key: string,
  p: Value | null | undefined,
  f: Value | null | undefined,
  bank: Value | null | undefined,
): string {
  const said = t(key, { fee: feeWords(p, f) });
  return bank === true ? `${said} ${t("paymentSettings.wordingBank")}` : said;
}
// wordingOf is the box of a fee's words: BillCycle's own until others are written.
function wordingOf(name: string, own: () => string): WritableComputedRef<string> {
  return computed({
    get: () => String(values[name] ?? "") || own(),
    set: (s: string) => (values[name] = s.trim() === own() ? "" : s),
  });
}
const wording = wordingOf("card_fee_wording", () =>
  wordingFor("paymentSettings.wordingFee", values.card_fee_percent, values.card_fee_fixed, values.offer_bank_accounts),
);
const paypalWording = wordingOf("paypal_fee_wording", () =>
  wordingFor(
    "paymentSettings.paypalWordingFee",
    values.paypal_fee_percent,
    values.paypal_fee_fixed,
    values.offer_bank_accounts,
  ),
);
const wordingSaid = (v: Value | null | undefined): string => String(v ?? "") || t("paymentSettings.ownWording");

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
const cardsRow = computed(() => rowOf(["offer_cards"], (v) => onOff(v("offer_cards"))));
const banksRow = computed(() => rowOf(["offer_bank_accounts"], (v) => onOff(v("offer_bank_accounts"))));
const feeRow = computed(() =>
  rowOf(FEE, (v) => (v("card_fee") === true ? feeWords(v("card_fee_percent"), v("card_fee_fixed")) : onOff(false))),
);
const wordingRow = computed(() => rowOf(["card_fee_wording"], (v) => wordingSaid(v("card_fee_wording"))));
const offerPayPalRow = computed(() => rowOf(["offer_paypal"], (v) => onOff(v("offer_paypal"))));
const savingRow = computed(() => rowOf(["paypal_saving"], (v) => onOff(v("paypal_saving"))));
const paypalFeeRow = computed(() =>
  rowOf(PAYPAL_FEE, (v) =>
    v("paypal_fee") === true ? feeWords(v("paypal_fee_percent"), v("paypal_fee_fixed")) : onOff(false),
  ),
);
const paypalWordingRow = computed(() => rowOf(["paypal_fee_wording"], (v) => wordingSaid(v("paypal_fee_wording"))));
const partRow = computed(() =>
  rowOf(PART, (v) =>
    v("part_payments") === true
      ? t("paymentSettings.partOn", {
          least: money(Number(v("part_payment_least") ?? 0), currency.value, locale.value),
        })
      : onOff(false),
  ),
);
const methodsRow = computed(() => rowOf(["hand_methods"], (v) => methodsSaid(v("hand_methods"))));
const resetAll = (names: string[]): void => names.forEach((n) => form.reset(n));

// The methods recorded by hand, as their checkboxes hold them, kept in the order Record a payment offers them.
const methods = computed(() => String(values.hand_methods ?? "").split(","));
function offer(method: string, on: boolean): void {
  const now = new Set(methods.value);
  if (on) {
    now.add(method);
  } else {
    now.delete(method);
  }
  values.hand_methods = METHODS.filter((m) => now.has(m)).join(",");
}

// What the bar counts is rows, as the person changed them: a fee's three settings are one change, as are part
// payments' two.
const rowNamed = (n: string): string =>
  FEE.includes(n) ? "fee" : PAYPAL_FEE.includes(n) ? "paypal_fee" : PART.includes(n) ? "part" : n;
const changes = computed(() => new Set(form.dirty.value.map(rowNamed)).size);
const why = computed(() => ([...FEE, ...PAYPAL_FEE].some((n) => form.isDirty(n)) ? t("paymentSettings.whyFee") : ""));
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
  <SettingsPage :title="t('settings.payments')" :sub="t('paymentSettings.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('paymentSettings.stripe')" :sub="t('paymentSettings.stripeSub')">
          <StripeConnection @wallets="(w) => (wallets = w)">
            <SettingRow
              v-slot="c"
              v-bind="cardsRow"
              :title="t('paymentSettings.cards')"
              :help="t('paymentSettings.cardsHelp')"
              @reset="form.reset('offer_cards')"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.cards"
                  v-model="cards"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="cards && wallets ? `${c.describedby} ${ids.wallets}` : c.describedby"
                />
                <label class="form-check-label" :for="ids.cards">{{ t("paymentSettings.offerCards") }}</label>
              </div>
              <div v-if="cards && wallets" :id="ids.wallets" class="small text-body-secondary mt-1">
                <span class="bc-dot me-1" :class="wallets.problem ? 'warn' : 'ok'" aria-hidden="true"></span>
                {{ wallets.problem || t("paymentSettings.walletsOn", { domain: wallets.domain }) }}
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="banksRow"
              :title="t('paymentSettings.banks')"
              :help="t('paymentSettings.banksHelp')"
              @reset="form.reset('offer_bank_accounts')"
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
                <label class="form-check-label" :for="ids.banks">{{ t("paymentSettings.offerBanks") }}</label>
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="feeRow"
              :title="t('paymentSettings.fee')"
              :help="t('paymentSettings.feeHelp')"
              @reset="resetAll(FEE)"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.fee"
                  v-model="fee"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.fee">{{ t("paymentSettings.feeSwitch") }}</label>
              </div>
              <div class="row g-2 mt-1 bc-fee">
                <div class="col-6">
                  <div class="input-group">
                    <input
                      v-model="percent"
                      class="form-control text-end"
                      :class="{ 'is-invalid': c.invalid }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('paymentSettings.feePercent')"
                      :aria-describedby="c.describedby"
                      :disabled="!fee"
                    />
                    <span class="input-group-text">%</span>
                  </div>
                </div>
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">+ {{ symbol }}</span>
                    <input
                      v-model="fixed"
                      class="form-control text-end"
                      :class="{ 'is-invalid': c.invalid }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('paymentSettings.feeFixed')"
                      :aria-describedby="c.describedby"
                      :disabled="!fee"
                    />
                  </div>
                </div>
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="wordingRow"
              :title="t('paymentSettings.wording')"
              :help="t('paymentSettings.wordingHelp')"
              resettable
              @reset="form.reset('card_fee_wording')"
            >
              <textarea
                v-model="wording"
                class="form-control"
                :class="{ 'is-invalid': c.invalid }"
                rows="2"
                :aria-label="t('paymentSettings.wordingLabel')"
                :aria-describedby="c.describedby"
                :disabled="!fee"
              ></textarea>
            </SettingRow>
            <div class="bc-set-pad pb-3">
              <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
                <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">{{ t("paymentSettings.limits") }}</div>
              </div>
            </div>
          </StripeConnection>
        </SettingsSection>

        <SettingsSection :title="t('paymentSettings.paypal')" :sub="paypalSub">
          <PayPalConnection @state="(s) => Object.assign(paypal, s)">
            <SettingRow
              v-slot="c"
              v-bind="offerPayPalRow"
              :title="t('paymentSettings.paypal')"
              :help="t('paymentSettings.offerPayPalHelp')"
              @reset="form.reset('offer_paypal')"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.paypal"
                  v-model="offerPayPal"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.paypal">{{ t("paymentSettings.offerPayPal") }}</label>
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="savingRow"
              :title="t('paymentSettings.saving')"
              :help="t('paymentSettings.savingHelp')"
              @reset="form.reset('paypal_saving')"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.saving"
                  v-model="saving"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="`${c.describedby} ${ids.saving}-needs`"
                  :disabled="savingRefused"
                />
                <label class="form-check-label" :for="ids.saving">{{ t("paymentSettings.savingSwitch") }}</label>
              </div>
              <div
                :id="`${ids.saving}-needs`"
                class="small mt-2"
                :class="savingRefused ? 'text-warning-emphasis' : 'text-body-secondary'"
              >
                <i v-if="savingRefused" class="bi bi-exclamation-triangle-fill me-1" aria-hidden="true"></i
                >{{ savingRefused ? t("paymentSettings.savingRefused") : t("paymentSettings.savingNeeds") }}
              </div>
              <AutopayNow
                v-if="form.paypal.value?.ready"
                kind="paypal"
                :n="form.paypal.value.autopay"
                :stops="paypalStops"
              />
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="paypalFeeRow"
              :title="t('paymentSettings.fee')"
              :help="t('paymentSettings.paypalFeeHelp')"
              @reset="resetAll(PAYPAL_FEE)"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.paypalFee"
                  v-model="paypalFee"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.paypalFee">{{ t("paymentSettings.paypalFeeSwitch") }}</label>
              </div>
              <div class="row g-2 mt-1 bc-fee">
                <div class="col-6">
                  <div class="input-group">
                    <input
                      v-model="paypalPercent"
                      class="form-control text-end"
                      :class="{ 'is-invalid': c.invalid }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('paymentSettings.paypalFeePercent')"
                      :aria-describedby="c.describedby"
                      :disabled="!paypalFee"
                    />
                    <span class="input-group-text">%</span>
                  </div>
                </div>
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">+ {{ symbol }}</span>
                    <input
                      v-model="paypalFixed"
                      class="form-control text-end"
                      :class="{ 'is-invalid': c.invalid }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('paymentSettings.paypalFeeFixed')"
                      :aria-describedby="c.describedby"
                      :disabled="!paypalFee"
                    />
                  </div>
                </div>
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="paypalWordingRow"
              :title="t('paymentSettings.wording')"
              :help="t('paymentSettings.wordingHelp')"
              resettable
              @reset="form.reset('paypal_fee_wording')"
            >
              <textarea
                v-model="paypalWording"
                class="form-control"
                :class="{ 'is-invalid': c.invalid }"
                rows="2"
                :aria-label="t('paymentSettings.paypalWordingLabel')"
                :aria-describedby="c.describedby"
                :disabled="!paypalFee"
              ></textarea>
            </SettingRow>
          </PayPalConnection>
        </SettingsSection>

        <SettingsSection :title="t('paymentSettings.online')" :sub="t('paymentSettings.onlineSub')">
          <SettingRow
            v-slot="c"
            v-bind="partRow"
            :title="t('paymentSettings.part')"
            :help="t('paymentSettings.partHelp')"
            @reset="resetAll(PART)"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.part"
                v-model="part"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.part">{{ t("paymentSettings.partSwitch") }}</label>
            </div>
            <div class="mt-2 bc-part-least">
              <div class="input-group">
                <span class="input-group-text">{{ t("paymentSettings.atLeast", { symbol }) }}</span>
                <input
                  v-model="least"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid }"
                  inputmode="decimal"
                  autocomplete="off"
                  :aria-label="t('paymentSettings.least')"
                  :aria-describedby="c.describedby"
                  :disabled="!part"
                />
              </div>
            </div>
          </SettingRow>
          <SettingRow :title="t('paymentSettings.autopayFees')" :help="t('paymentSettings.autopayFeesHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("paymentSettings.included") }}
            </span>
            <template #source>
              <span>{{ t("paymentSettings.always") }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('paymentSettings.savingMethods')" :help="t('paymentSettings.savingMethodsHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i
              >{{ t("paymentSettings.whenSaved") }}
            </span>
            <template #source>
              <span>{{ t("paymentSettings.always") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('paymentSettings.byHand')" :sub="t('paymentSettings.byHandSub')">
          <SettingRow
            v-slot="c"
            v-bind="methodsRow"
            :title="t('paymentSettings.methods')"
            :help="t('paymentSettings.methodsHelp')"
            @reset="form.reset('hand_methods')"
          >
            <div class="d-grid gap-1" role="group" :aria-labelledby="c.labelledby" :aria-describedby="c.describedby">
              <div v-for="m in METHODS" :key="m" class="form-check">
                <input
                  :id="`${ids.methods}-${m}`"
                  class="form-check-input"
                  :class="{ 'is-invalid': c.invalid }"
                  type="checkbox"
                  :checked="methods.includes(m)"
                  @change="offer(m, ($event.target as HTMLInputElement).checked)"
                />
                <label class="form-check-label" :for="`${ids.methods}-${m}`">{{
                  t(`paymentSettings.method.${m}`)
                }}</label>
              </div>
            </div>
          </SettingRow>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="changes"
            :why="why"
            :busy="form.busy.value"
            :read-only="!canChange"
            @discard="form.discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
