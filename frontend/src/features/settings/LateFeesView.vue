<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import type { Setting, Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

// Settings › Late fees: when reminders ask for payment, before an invoice is due and after its due date. Admins and
// Billing change it (settings.billing); the other roles that may see settings see it.
//
// The reminder before the due date is one row of two settings, as the drawing has it: whether it goes, and how long
// before, which is turned off while none goes. The row is changed when either is. The days after are the drawing's
// three boxes, kept as one setting ("3,7,14"): a box left empty is dropped, and none at all sends nothing once an
// invoice is overdue. The boxes hold what is typed in them, so that emptying one does not move the others under the
// cursor; what is read, saved, discarded or reset fills them afresh, in order. They are text boxes with a numeric keypad,
// as every number typed in BillCycle is: a number box keeps room for its spinner where the drawing puts the figure, and
// the server says what it cannot read.
//
// The drawing's "No reminders for" row joins with what it names (autopay's tries and bank payments clearing), and the
// Late fees section with late fees; until then the page's words leave out how to pay and the fee.
const BEFORE = ["remind_before", "remind_before_days"];
const BOXES = 3;
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = [...BEFORE, "remind_after"];

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const form = useSettingsForm("late_fees");
const { values, settings, refused } = form;
const ids = { before: useId() };
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.billing"));
const before = computed({
  get: () => values.remind_before === true,
  set: (on: boolean) => (values.remind_before = on),
});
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

// The days in words, as the source lines say them: "3 days before", "3, 7, and 14 days after".
const list = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
function beforeSaid(on: Value | null | undefined, days: Value | null | undefined): string {
  const n = Number(days);
  return on === true ? t("lateFees.daysBefore", { n }, n) : t("lateFees.noneBefore");
}
function afterSaid(v: Value | null | undefined): string {
  const items = itemsOf(v);
  if (items.length === 0) {
    return t("lateFees.noneAfter");
  }
  // One reminder a day after is "1 day after"; any other list is days.
  return t("lateFees.daysAfter", { list: list(items) }, items.length === 1 ? Number(items[0]) : 2);
}

// The reminder before the due date stands for both its settings: changed when either is, set by whoever last changed
// one of them.
const beforeRow = computed(() => {
  const all = BEFORE.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const [on, days] = BEFORE.map((n) => settings.value[n]);
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: on ? { ...on, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: BEFORE.some((n) => form.isDirty(n)),
    was: beforeSaid(on?.value, days?.value),
    byDefault: beforeSaid(on?.default, days?.default),
    error: BEFORE.includes(refused.setting) ? refused.message : "",
  };
});
const resetBefore = (): void => BEFORE.forEach((n) => form.reset(n));
const afterRow = computed(() => {
  const s = settings.value.remind_after;
  return {
    setting: s ?? null,
    dirty: form.isDirty("remind_after"),
    was: afterSaid(s?.value),
    byDefault: afterSaid(s?.default),
    error: refused.setting === "remind_after" ? refused.message : "",
  };
});

// What the bar counts is rows, as the person changed them: whether and how long before are one change.
const changes = computed(() => new Set(form.dirty.value.map((n) => (BEFORE.includes(n) ? "before" : n))).size);
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    fill(values.remind_after);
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
          <SettingRow v-slot="c" v-bind="beforeRow" :title="t('lateFees.before')" @reset="resetBefore">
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
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar :count="changes" :busy="form.busy.value" :read-only="!canChange" @discard="form.discard" />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
