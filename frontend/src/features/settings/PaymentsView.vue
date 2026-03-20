<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch, type WritableComputedRef } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import type { Setting, Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import StripeConnection from "@/features/settings/components/StripeConnection.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Settings › Payments: how customers pay. Admins and Billing change it (settings.payments); the other roles that may
// see settings see it.
//
// Stripe's section holds its connection (StripeConnection, which Admins alone change, and saves apart from the rest),
// what customers may pay with through it, cards and US bank accounts, and the card fee with the words the customer
// reads beside it; Paying online holds part payments, for every provider; and Payments recorded by
// hand the ways Record a payment offers. The fee is one row of three settings, as the drawing has it (whether there is
// one, its percent and its fixed part), and part payments one row of two (whether, and the least): each row is changed
// when any of its settings is, and the bar counts it once.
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
// The drawing's rows of what waits are left out until what they name is built: PayPal, Fees on autopay, Saving a card,
// and Tax the fee.
const FEE = ["card_fee", "card_fee_percent", "card_fee_fixed"];
const PART = ["part_payments", "part_payment_least"];
const METHODS = ["check", "transfer", "cash", "other"];
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = ["offer_cards", "offer_bank_accounts", ...FEE, "card_fee_wording", ...PART, "hand_methods"];

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const form = useSettingsForm("payments");
const { values, settings, refused } = form;
const ids = { cards: useId(), banks: useId(), fee: useId(), part: useId(), methods: useId() };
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
const part = switchOf("part_payments");

// A percent as it is typed and read: with the reader's decimal mark, two places at most.
const decimalMark = computed(
  () => new Intl.NumberFormat(locale.value).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".",
);
const percentTyped = (v: Value | null | undefined): string =>
  new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2, useGrouping: false }).format(Number(v ?? 0));
function percentRead(s: string): number | null {
  const plain = s.trim().replace(decimalMark.value, ".");
  return /^\d+(\.\d+)?$/.test(plain) ? Number(plain) : null;
}
const amountTyped = (v: Value | null | undefined): string => moneyTyped(Number(v ?? 0), currency.value, locale.value);
const amountRead = (s: string): number | null => parseMoney(s, currency.value, locale.value);

// boxOf is a figure's box: it holds what is typed, and the setting what that reads as, or the text itself when it
// reads as nothing. What changes the setting otherwise fills the box afresh, and so does a save, which writes each
// figure as the page would: 50 typed is 50.00 saved.
const refills: (() => void)[] = [];
function boxOf(
  name: string,
  write: (v: Value | null | undefined) => string,
  read: (s: string) => number | null,
): WritableComputedRef<string> {
  const box = ref("");
  refills.push(() => (box.value = write(values[name])));
  watch(
    () => values[name],
    (v) => {
      if (read(box.value) !== v) {
        box.value = write(v);
      }
    },
    { immediate: true },
  );
  return computed({
    get: () => box.value,
    set: (s: string) => {
      box.value = s;
      values[name] = read(s) ?? s;
    },
  });
}
const percent = boxOf("card_fee_percent", percentTyped, percentRead);
const fixed = boxOf("card_fee_fixed", amountTyped, amountRead);
const least = boxOf("part_payment_least", amountTyped, amountRead);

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

// BillCycle's own words for the fee, which follow it, and offer the bank account where there is one to offer.
function wordingFor(p: Value | null | undefined, f: Value | null | undefined, bank: Value | null | undefined): string {
  const said = t("paymentSettings.wordingFee", { fee: feeWords(p, f) });
  return bank === true ? `${said} ${t("paymentSettings.wordingBank")}` : said;
}
const ownWording = computed(() =>
  wordingFor(values.card_fee_percent, values.card_fee_fixed, values.offer_bank_accounts),
);
const wording = computed({
  get: () => String(values.card_fee_wording ?? "") || ownWording.value,
  set: (s: string) => (values.card_fee_wording = s.trim() === ownWording.value ? "" : s),
});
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

// What the bar counts is rows, as the person changed them: the fee's three settings are one change, as are part
// payments' two.
const changes = computed(
  () => new Set(form.dirty.value.map((n) => (FEE.includes(n) ? "fee" : PART.includes(n) ? "part" : n))).size,
);
const why = computed(() => (FEE.some((n) => form.isDirty(n)) ? t("paymentSettings.whyFee") : ""));
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    refills.forEach((refill) => refill());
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
          <StripeConnection>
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
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.cards">{{ t("paymentSettings.offerCards") }}</label>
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
            <div class="bc-set-pad py-3 border-top">
              <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
                <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">{{ t("paymentSettings.limits") }}</div>
              </div>
            </div>
          </StripeConnection>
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
