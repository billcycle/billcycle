<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch, type WritableComputedRef } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useDayList } from "@/composables/useDayList";
import { usePageToasts } from "@/composables/usePageToasts";
import type { Setting, Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Settings › Late fees: what happens to an invoice that is not paid on time. Reminders ask for payment, before an
// invoice is due and after its due date, and a late fee is added while it stays unpaid. Admins and Billing change it
// (settings.billing); the other roles that may see settings see it.
//
// The reminder before the due date is one row of two settings, as the drawing has it: whether it goes, and how long
// before, which is turned off while none goes. The row is changed when either is. The days after are the drawing's
// three boxes, kept as one setting ("3,7,14"): a box left empty is dropped, and none at all sends nothing once an
// invoice is overdue. The boxes hold what is typed in them, so that emptying one does not move the others under the
// cursor; what is read, saved, discarded or reset fills them afresh, in order. No reminders for is one row of the two
// kinds of invoice the daily reminders may leave alone.
//
// The late fee's rows show while it is on, as the form holds it, saved or not: off, the section says overdue invoices
// get reminders only. How much is one row of two settings (the percent, and the smallest fee, an amount in the
// business's currency kept in its smallest unit), and When one row of three (the days after the due date, the days
// between fees, and the most on one invoice). A row changed says what it was of the parts changed alone, as the
// drawing does: "· was 1.5%".
//
// Every figure is a text box with a numeric keypad, as every number typed in BillCycle is: a number box keeps room for
// its spinner where the drawing puts the figure. Each holds what is typed, and what is read, saved, discarded or reset
// fills it afresh; what does not read as a figure is sent as typed, for the server to say what is wrong with it beside
// its row.
//
// The drawing's On the invoice is left out: a fee is a line of the overdue invoice, and the other choice, an invoice of
// its own, is not built.
//
// Worked example works the rule out on an invoice, as the server picks it: the one the latest fee standing was added
// to, saying what came of it, while the form holds the rule it was worked out by; else, as the rule is typed, or for an
// invoice no fee was added to yet, what the rule above would add. It follows the form as it is typed, and is left out
// while a figure it needs does not read as one, or there is no invoice to work it out on. This year counts the fees
// added this year that stand on invoices not voided, and what they come to in each currency, before any tax on them.
const BEFORE = ["remind_before", "remind_before_days"];
const SKIP = ["skip_autopay", "skip_clearing"];
const HOW_MUCH = ["fee_percent", "fee_least"];
const WHEN = ["fee_after", "fee_every", "fee_most"];
const BOXES = 3;
// The settings with a row here, and those of them shown only while late fees are on; a refusal that names another, or
// one not shown, is said above the bar.
const FEES = [...HOW_MUCH, ...WHEN, "tell_customer"];
const ROWS = [...BEFORE, "remind_after", ...SKIP, "add_fees", ...FEES];

type Get = (name: string) => Value | null | undefined;

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("late_fees");
const { values, settings, refused } = form;
const ids = { before: useId(), skipAutopay: useId(), skipClearing: useId(), add: useId(), tell: useId() };
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.billing"));
const currency = computed(() => String(form.other("general", "currency")?.value ?? "USD"));
const symbol = computed(() => currencySymbol(currency.value, locale.value));

// switchOf is a switch's or a checkbox's setting as it holds it.
function switchOf(name: string): WritableComputedRef<boolean> {
  return computed({
    get: () => values[name] === true,
    set: (on: boolean) => (values[name] = on),
  });
}
const before = switchOf("remind_before");
const skipAutopay = switchOf("skip_autopay");
const skipClearing = switchOf("skip_clearing");
const adding = switchOf("add_fees");
const tell = switchOf("tell_customer");
const beforeDays = computed({
  get: () => Number(values.remind_before_days ?? 0),
  set: (n: number) => (values.remind_before_days = n),
});
const offered = computed(() => (settings.value.remind_before_days?.choices ?? []).map(Number));

// The days after the due date, as the setting keeps them and as the boxes show them.
const itemsOf = (v: Value | null | undefined): string[] =>
  String(v ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
const joined = (boxes: string[]): string =>
  boxes
    .map((b) => b.trim())
    .filter(Boolean)
    .join(",");
const boxes = ref<string[]>(Array<string>(BOXES).fill(""));
function fill(v: Value | null | undefined): void {
  const items = itemsOf(v);
  boxes.value = Array.from({ length: BOXES }, (_, i) => items[i] ?? "");
}
watch(
  () => values.remind_after,
  (v) => {
    if (itemsOf(v).join(",") !== joined(boxes.value)) {
      fill(v);
    }
  },
  { immediate: true },
);
function typed(i: number, e: Event): void {
  boxes.value[i] = (e.target as HTMLInputElement).value;
  values.remind_after = joined(boxes.value);
}

// A percent as it is typed and read: with the reader's decimal mark, two places at most. An amount is the business's
// currency, and a count of days or fees a whole number.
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
const wholeTyped = (v: Value | null | undefined): string => String(Number(v ?? 0));
const wholeRead = (s: string): number | null => (/^\d+$/.test(s.trim()) ? Number(s.trim()) : null);

// boxOf is a figure's box: it holds what is typed, and the setting what that reads as, or the text itself when it
// reads as nothing. What changes the setting otherwise fills the box afresh, and so does a save, which writes each
// figure as the page would: 25 typed is 25.00 saved.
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
const percent = boxOf("fee_percent", percentTyped, percentRead);
const least = boxOf("fee_least", amountTyped, amountRead);
const after = boxOf("fee_after", wholeTyped, wholeRead);
const every = boxOf("fee_every", wholeTyped, wholeRead);
const most = boxOf("fee_most", wholeTyped, wholeRead);

// The settings in words, as the source lines say them: "3 days before", "3, 7 and 14 days after", "both kinds of
// invoice", "1.5%, at least $25.00", "after 14 days, every 30, 3 times at most". Said of only some of a row's settings,
// the ones changed, they are those parts alone. The days are listed as drawn, with no comma before the last.
const list = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const dayList = useDayList();
function beforeSaid(v: Get): string {
  const n = Number(v("remind_before_days"));
  return v("remind_before") === true ? t("lateFees.daysBefore", { n }, n) : t("lateFees.noneBefore");
}
function afterSaid(v: Get): string {
  const items = itemsOf(v("remind_after"));
  if (items.length === 0) {
    return t("lateFees.noneAfter");
  }
  // One reminder a day after is "1 day after"; any other list is days.
  return t("lateFees.daysAfter", { list: dayList(items) }, items.length === 1 ? Number(items[0]) : 2);
}
function skipSaid(v: Get): string {
  const autopay = v("skip_autopay") === true;
  const clearing = v("skip_clearing") === true;
  if (autopay && clearing) {
    return t("lateFees.skipBoth");
  }
  if (autopay || clearing) {
    return autopay ? t("lateFees.skipAutopaySaid") : t("lateFees.skipClearingSaid");
  }
  return t("lateFees.skipNeither");
}
const onOff = (v: Value | null | undefined): string => (v === true ? t("lateFees.on") : t("lateFees.off"));
const percentSaid = (v: Value | null | undefined): string =>
  new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 2 }).format(Number(v ?? 0) / 100);
const amountSaid = (v: Value | null | undefined): string => money(Number(v ?? 0), currency.value, locale.value);
function howMuchSaid(v: Get, only: string[]): string {
  const pct = only.includes("fee_percent") ? percentSaid(v("fee_percent")) : "";
  const leastSaid = amountSaid(v("fee_least"));
  if (!only.includes("fee_least")) {
    return pct;
  }
  return pct
    ? t("lateFees.howMuchSaid", { percent: pct, least: leastSaid })
    : t("lateFees.leastSaid", { least: leastSaid });
}
function whenSaid(v: Get, only: string[]): string {
  const parts: string[] = [];
  if (only.includes("fee_after")) {
    const n = Number(v("fee_after") ?? 0);
    parts.push(t("lateFees.afterSaid", { n }, n));
  }
  if (only.includes("fee_every")) {
    parts.push(t("lateFees.everySaid", { n: Number(v("fee_every") ?? 0) }));
  }
  if (only.includes("fee_most")) {
    const n = Number(v("fee_most") ?? 0);
    parts.push(t("lateFees.mostSaid", { n }, n));
  }
  return parts.join(", ");
}

// rowOf is what a row shows of its settings: where their values came from, whether one is changed and not saved, and
// what the server refused in them. A row of more than one setting is changed when any is, and set by whoever last
// changed one of them; said puts the row's settings in words, as saved (of those changed alone, when only some are)
// and as by default.
function rowOf(names: string[], said: (v: Get, only: string[]) => string) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const first = settings.value[names[0] ?? ""];
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  const dirty = names.filter((n) => form.isDirty(n));
  return {
    setting: first ? { ...first, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: dirty.length > 0,
    was: said((n) => settings.value[n]?.value, dirty.length > 0 ? dirty : names),
    byDefault: said((n) => settings.value[n]?.default, names),
    error: names.includes(refused.setting) ? refused.message : "",
  };
}
const beforeRow = computed(() => rowOf(BEFORE, beforeSaid));
const afterRow = computed(() => rowOf(["remind_after"], afterSaid));
const skipRow = computed(() => rowOf(SKIP, skipSaid));
const addRow = computed(() => rowOf(["add_fees"], (v) => onOff(v("add_fees"))));
const howMuchRow = computed(() => rowOf(HOW_MUCH, howMuchSaid));
const whenRow = computed(() => rowOf(WHEN, whenSaid));
const tellRow = computed(() => rowOf(["tell_customer"], (v) => onOff(v("tell_customer"))));
const resetAll = (names: string[]): void => names.forEach((n) => form.reset(n));

// ---- what the fees come to
const figures = form.lateFeeFigures;
// The worked example, in words, with the invoice it is worked out on; null when there is nothing to say.
const example = computed(() => {
  const e = figures.value?.example;
  const pct = values.fee_percent;
  const least = values.fee_least;
  const after = values.fee_after;
  if (!e || typeof pct !== "number" || typeof least !== "number" || typeof after !== "number") {
    return null;
  }
  const amount = (minor: number): string => money(minor, e.currency, locale.value);
  const asAdded =
    e.fee !== null &&
    !["fee_percent", "fee_least", "fee_after"].some((n) => form.isDirty(n)) &&
    e.fee.percent === pct &&
    e.fee.smallest === least;
  // A fee is the percent of the base, rounded half up to the currency's smallest unit as the server works it out, in
  // thousandths of a percent, and never less than the smallest fee.
  const byRate = Math.floor((e.base * Math.round(pct * 1000) + 50_000) / 100_000);
  const fee = Math.max(byRate, least);
  const kind = pct === 0 ? "Fixed" : byRate < least ? "Least" : "";
  const said = {
    base: amount(e.base),
    day: calendarDay(e.due_on),
    percent: percentSaid(pct),
    byRate: amount(byRate),
    least: amount(least),
    fee: amount(fee),
    added: e.fee ? calendarDay(e.fee.added_on) : "",
    after: t("lateFeeRule.days", { n: after }, after),
  };
  return {
    number: e.number,
    customer: e.customer,
    words: t(`lateFees.example${asAdded ? "Added" : "Would"}${kind}`, said),
  };
});
// This year's fees in words: "1 late fee, $25.00", what they come to said in each currency they were added in.
const yearSaid = computed(() => {
  const f = figures.value;
  const n = f?.count ?? 0;
  return t(
    "lateFees.yearSaid",
    { n, amounts: list((f?.totals ?? []).map((x) => money(x.total, x.currency, locale.value))) },
    n,
  );
});

// What the bar counts is rows, as the person changed them: the settings of a row of more than one are one change.
const groups = [BEFORE, SKIP, HOW_MUCH, WHEN];
const changes = computed(() => new Set(form.dirty.value.map((n) => groups.find((g) => g.includes(n))?.[0] ?? n)).size);
const unplaced = computed(() =>
  refused.message && (!ROWS.includes(refused.setting) || (!adding.value && FEES.includes(refused.setting)))
    ? refused.message
    : "",
);

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    fill(values.remind_after);
    refills.forEach((r) => r());
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.late_fees')" :sub="t('lateFees.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('lateFees.reminders')" :sub="t('lateFees.remindersSub')">
          <SettingRow v-slot="c" v-bind="beforeRow" :title="t('lateFees.before')" @reset="resetAll(BEFORE)">
            <div class="form-check form-switch">
              <input
                :id="ids.before"
                v-model="before"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.before">{{ t("lateFees.beforeSwitch") }}</label>
            </div>
            <div class="mt-2 bc-remind-before">
              <select
                v-model="beforeDays"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('lateFees.howLong')"
                :aria-describedby="c.describedby"
                :disabled="!before"
              >
                <option v-for="d in offered" :key="d" :value="d">{{ t("lateFees.daysBefore", { n: d }, d) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="afterRow"
            :title="t('lateFees.after')"
            :help="t('lateFees.afterHelp')"
            @reset="form.reset('remind_after')"
          >
            <div class="d-flex flex-wrap align-items-center gap-2">
              <div v-for="(box, i) in boxes" :key="i" class="bc-remind-day">
                <div class="input-group">
                  <input
                    :value="box"
                    class="form-control text-end"
                    :class="{ 'is-invalid': c.invalid }"
                    inputmode="numeric"
                    autocomplete="off"
                    :aria-label="t('lateFees.afterLabel', { n: i + 1 })"
                    :aria-describedby="c.describedby"
                    @input="typed(i, $event)"
                  />
                  <span class="input-group-text">{{ t("lateFees.days") }}</span>
                </div>
              </div>
            </div>
          </SettingRow>
          <SettingRow v-slot="c" v-bind="skipRow" :title="t('lateFees.skip')" @reset="resetAll(SKIP)">
            <div class="d-grid gap-1">
              <div class="form-check">
                <input
                  :id="ids.skipAutopay"
                  v-model="skipAutopay"
                  class="form-check-input"
                  type="checkbox"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.skipAutopay">{{ t("lateFees.skipAutopay") }}</label>
              </div>
              <div class="form-check">
                <input
                  :id="ids.skipClearing"
                  v-model="skipClearing"
                  class="form-check-input"
                  type="checkbox"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.skipClearing">{{ t("lateFees.skipClearing") }}</label>
              </div>
            </div>
          </SettingRow>
          <SettingRow :title="t('lateFees.optOut')" :help="t('lateFees.optOutHelp')">
            <span class="small">
              <RouterLink v-if="session.can('customers.read')" :to="{ name: 'admin-customers' }">{{
                t("lateFees.onCustomer")
              }}</RouterLink>
              <template v-else>{{ t("lateFees.onCustomer") }}</template>
              ·
              <RouterLink v-if="session.can('customers.read')" :to="{ name: 'admin-invoices' }">{{
                t("lateFees.onInvoice")
              }}</RouterLink>
              <template v-else>{{ t("lateFees.onInvoice") }}</template>
            </span>
            <template #source>
              <span>{{ t("lateFees.perEach") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('lateFees.fees')" :sub="t('lateFees.feesSub')">
          <SettingRow
            v-slot="c"
            v-bind="addRow"
            :title="t('lateFees.add')"
            :help="adding ? '' : t('lateFees.addOff')"
            @reset="form.reset('add_fees')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.add"
                v-model="adding"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.add">{{ t("lateFees.addSwitch") }}</label>
            </div>
          </SettingRow>
          <template v-if="adding">
            <SettingRow
              v-slot="c"
              v-bind="howMuchRow"
              :title="t('lateFees.howMuch')"
              :help="t('lateFees.howMuchHelp')"
              @reset="resetAll(HOW_MUCH)"
            >
              <div class="row g-2">
                <div class="col-6">
                  <div class="input-group">
                    <input
                      v-model="percent"
                      class="form-control text-end"
                      :class="{ 'is-invalid': refused.setting === 'fee_percent' }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('lateFees.percentLabel')"
                      :aria-describedby="c.describedby"
                    />
                    <span class="input-group-text">%</span>
                  </div>
                </div>
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">{{ t("lateFees.atLeast", { symbol }) }}</span>
                    <input
                      v-model="least"
                      class="form-control text-end"
                      :class="{ 'is-invalid': refused.setting === 'fee_least' }"
                      inputmode="decimal"
                      autocomplete="off"
                      :aria-label="t('lateFees.leastLabel')"
                      :aria-describedby="c.describedby"
                    />
                  </div>
                </div>
              </div>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="whenRow"
              :title="t('lateFees.when')"
              :help="t('lateFees.whenHelp')"
              @reset="resetAll(WHEN)"
            >
              <div class="row g-2">
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">{{ t("lateFees.afterWord") }}</span>
                    <input
                      v-model="after"
                      class="form-control text-end"
                      :class="{ 'is-invalid': refused.setting === 'fee_after' }"
                      inputmode="numeric"
                      autocomplete="off"
                      :aria-label="t('lateFees.afterFeeLabel')"
                      :aria-describedby="c.describedby"
                    />
                    <span class="input-group-text">{{ t("lateFees.days") }}</span>
                  </div>
                </div>
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">{{ t("lateFees.everyWord") }}</span>
                    <input
                      v-model="every"
                      class="form-control text-end"
                      :class="{ 'is-invalid': refused.setting === 'fee_every' }"
                      inputmode="numeric"
                      autocomplete="off"
                      :aria-label="t('lateFees.everyLabel')"
                      :aria-describedby="c.describedby"
                    />
                    <span class="input-group-text">{{ t("lateFees.days") }}</span>
                  </div>
                </div>
                <div class="col-6">
                  <div class="input-group">
                    <span class="input-group-text">{{ t("lateFees.mostWord") }}</span>
                    <input
                      v-model="most"
                      class="form-control text-end"
                      :class="{ 'is-invalid': refused.setting === 'fee_most' }"
                      inputmode="numeric"
                      autocomplete="off"
                      :aria-label="t('lateFees.mostLabel')"
                      :aria-describedby="c.describedby"
                    />
                    <span class="input-group-text">{{ t("lateFees.times") }}</span>
                  </div>
                </div>
              </div>
            </SettingRow>
            <SettingRow v-if="example" :title="t('lateFees.example')">
              <template #help>
                <I18nT keypath="lateFees.exampleOf" scope="global">
                  <template #number>
                    <RouterLink
                      v-if="session.can('customers.read')"
                      class="fw-semibold"
                      :to="{ name: 'admin-invoice', params: { number: example.number } }"
                      >{{ example.number }}</RouterLink
                    >
                    <span v-else class="fw-semibold">{{ example.number }}</span>
                  </template>
                  <template #customer>{{ example.customer.name }}</template>
                </I18nT>
              </template>
              <p class="small mb-0">{{ example.words }}</p>
              <template #source>
                <span>{{ t("lateFees.exampleSource") }}</span>
              </template>
            </SettingRow>
            <SettingRow
              v-slot="c"
              v-bind="tellRow"
              :title="t('lateFees.tell')"
              :help="t('lateFees.tellHelp')"
              @reset="form.reset('tell_customer')"
            >
              <div class="form-check form-switch">
                <input
                  :id="ids.tell"
                  v-model="tell"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.tell">{{ t("lateFees.tellSwitch") }}</label>
              </div>
            </SettingRow>
            <SettingRow v-if="figures" :title="t('lateFees.year')">
              <span class="fw-semibold">{{ yearSaid }}</span>
              ·
              <RouterLink
                v-if="session.can('customers.read')"
                :to="{ name: 'admin-invoices', query: { status: 'overdue' } }"
                >{{ t("lateFees.overdue") }}</RouterLink
              >
              <template v-else>{{ t("lateFees.overdue") }}</template>
              <template #source>
                <span>{{ t("lateFees.yearSource") }}</span>
              </template>
            </SettingRow>
            <div class="bc-set-pad py-3 border-top">
              <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
                <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0">
                  <I18nT keypath="lateFees.warning" scope="global">
                    <template #link>
                      <RouterLink :to="{ name: 'admin-settings-invoicing' }">{{
                        t("lateFees.warningLink")
                      }}</RouterLink>
                    </template>
                  </I18nT>
                </div>
              </div>
            </div>
          </template>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar :count="changes" :busy="form.busy.value" :read-only="!canChange" @discard="form.discard" />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
