<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import type { Setting, Value } from "@/features/settings/api";
import CurrencyChoice from "@/features/settings/components/CurrencyChoice.vue";
import LanguageChoice from "@/features/settings/components/LanguageChoice.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import TimeZoneModal from "@/features/settings/components/TimeZoneModal.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { languageName, LANGUAGES } from "@/i18n/languages";
import { useAdminSessionStore } from "@/stores/adminSession";
import { writeDate } from "@/utils/dateFormats";
import { businessToday } from "@/utils/dates";
import { NAMED_ZONES, namedZone, otherZones } from "@/utils/zones";
import { inRow } from "@/utils/lists";

// Settings › General: the business's own details, how customers reach it, its time zone and how it writes dates, and
// the currency and language customers are billed and written to in. Every row is one setting but the currency, whose
// three settings (whether customers choose, the currency, those offered) are one choice. A new time zone is saved once
// the person has read what moves with it. Admins and Billing change it; the other roles see it.
//
// Under the currency and the language, how many customers are billed and written to in each, once there are customers.
// Languages offered are those customers are written to in, by their own choice or staff's, which the language for new
// customers is always one of. Admin is in each staff member's own language, which this has no say in.
const { t, te, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("general");
const { values, settings, refused } = form;
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.billing"));
// The day the date formats' examples are written for: today, where the business is.
const today = computed(() => businessToday());

// text is a setting's value in the form as text, for a control that takes text.
const text = (name: string): string => {
  const v = values[name];
  return typeof v === "string" ? v : "";
};
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];
// A textarea's value is text alone.
const address = computed({ get: () => text("address"), set: (lines: string) => (values.address = lines) });

// When the subscription run goes, which the window that says what moves with the time zone names.
const runsAt = computed(() => String(form.other("server", "subscriptions_at")?.value ?? "06:00"));
const zoneName = (zone: string): string => {
  const name = namedZone(zone);
  return name ? t(`zones.${name}`) : zone;
};
const zones = computed(() => otherZones([text("time_zone"), String(settings.value.time_zone?.value ?? "")]));

// said is a value in words, as the source line says it: "Default: none", "· was Eastern".
function said(name: string, value: Value | null | undefined): string {
  if (typeof value !== "string") {
    return "";
  }
  switch (name) {
    case "time_zone":
      return zoneName(value);
    case "date_format":
      return t(`general.datesAs.${value}`, { example: writeDate(value, today.value) });
    case "week_start":
      return t(`weekdays.${value}`);
    case "language":
      return languageName(value);
    case "languages_offered":
      return languagesSaid(value);
    default:
      return value.split("\n").join(", ") || t("general.none");
  }
}

// languagesSaid is the languages offered in words: all of them, "all 11", or each by its own name.
function languagesSaid(codes: string): string {
  const offered = codes.split(",").filter(Boolean);
  const every = Object.keys(LANGUAGES);
  return every.every((code) => offered.includes(code))
    ? t("general.allLanguages", { n: every.length })
    : inRow(offered.map(languageName));
}

// inUse says what the customers on the lists are billed or written to in, counted from them, in the order the choices
// have them and then any other: "In use: US dollar · 40 customers, Canadian dollar · 2 customers". It says nothing while
// there are no customers.
function inUse(counts: Record<string, number> | undefined, order: string[], name: (code: string) => string): string {
  const n = (code: string): number => counts?.[code] ?? 0;
  const others = Object.keys(counts ?? {})
    .filter((code) => !order.includes(code))
    .sort();
  const codes = [...order, ...others].filter((code) => n(code) > 0);
  if (codes.length === 0) {
    return "";
  }
  const each = codes.map((code) => t("general.inUseOne", { name: name(code), n: n(code) }, n(code)));
  return t("general.inUse", { list: inRow(each) });
}
const currencyInUse = computed(() =>
  inUse(form.inUse.value?.currencies, choicesOf("currency"), (code) =>
    te(`currencies.${code}`) ? t(`currencies.${code}`, 1) : code,
  ),
);
const languageInUse = computed(() => inUse(form.inUse.value?.languages, choicesOf("language"), languageName));

// row is what a row shows of its setting: where its value came from, whether it is changed and not saved, and what the
// server refused in it.
function row(name: string) {
  const s = settings.value[name];
  return {
    setting: s ?? null,
    dirty: form.isDirty(name),
    was: said(name, s?.value),
    byDefault: said(name, s?.default),
    error: refused.setting === name ? refused.message : "",
  };
}

const languagesOffered = computed({
  get: () => text("languages_offered"),
  set: (codes: string) => (values.languages_offered = codes),
});

// The currency's row stands for its three settings: changed when any is, set by whoever last changed one of them.
const CURRENCY = ["customers_choose_currency", "currency", "currencies_offered"];
const choose = computed({
  get: () => values.customers_choose_currency === true,
  set: (on: boolean) => (values.customers_choose_currency = on),
});
const currency = computed({ get: () => text("currency"), set: (code: string) => (values.currency = code) });
const offered = computed({
  get: () => text("currencies_offered"),
  set: (codes: string) => (values.currencies_offered = codes),
});
const currencyName = (code: string) => t(`currencies.${code}`, 2);
function rule(choose?: Value | null, currency?: Value | null, offered?: Value | null): string {
  const start = String(currency ?? "");
  if (choose !== true) {
    return t("general.ruleOne", { name: currencyName(start) });
  }
  const codes = String(offered ?? "")
    .split(",")
    .map((c) => c.trim())
    .filter((c) => c && c !== start);
  const names = new Intl.ListFormat(locale.value, { type: "conjunction" }).format([start, ...codes].map(currencyName));
  return t("general.ruleChoose", { names });
}
const currencyRow = computed(() => {
  const all = CURRENCY.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const [choose, currency, offered] = CURRENCY.map((n) => settings.value[n]);
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: currency ? { ...currency, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: CURRENCY.some((n) => form.isDirty(n)),
    was: rule(choose?.value, currency?.value, offered?.value),
    byDefault: rule(choose?.default, currency?.default, offered?.default),
    error: CURRENCY.includes(refused.setting) ? refused.message : "",
  };
});
// The currency customers who choose would be billed in, for the note that nothing is converted.
const example = computed(() => {
  const start = text("currency");
  const other = text("currencies_offered")
    .split(",")
    .map((c) => c.trim())
    .find((c) => c && c !== start);
  return currencyName(other || start);
});

// What the bar counts is rows, as the person changed them: the currency's three settings are one change.
const changes = computed(() => new Set(form.dirty.value.map((n) => (CURRENCY.includes(n) ? "currency" : n))).size);
const why = computed(() => {
  if (form.isDirty("address")) {
    return t("general.addressWhy");
  }
  if (form.isDirty("customers_choose_currency") && values.customers_choose_currency === true) {
    return t("general.chooseWhy");
  }
  return "";
});
// A refusal the server named no row for is said above the bar.
const ROWS = [
  "business_name",
  "legal_name",
  "address",
  "tax_number",
  "billing_email",
  "phone",
  "website",
  "time_zone",
  "date_format",
  "week_start",
  "language",
  "languages_offered",
  ...CURRENCY,
];
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

const askingZone = ref(false);
function submit(): void {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (form.isDirty("time_zone")) {
    askingZone.value = true;
    return;
  }
  void save();
}
async function save(): Promise<void> {
  askingZone.value = false;
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.general')" :sub="t('general.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('general.business')" :sub="t('general.businessAbout')">
          <SettingRow
            v-slot="c"
            v-bind="row('business_name')"
            :title="t('general.businessName')"
            :help="t('general.businessNameHelp')"
          >
            <input
              v-model="values.business_name"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
              required
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('legal_name')"
            :title="t('general.legalName')"
            :help="t('general.legalNameHelp')"
          >
            <input
              v-model="values.legal_name"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
          <SettingRow v-slot="c" v-bind="row('address')" :title="t('general.address')" :help="t('general.addressHelp')">
            <textarea
              v-model="address"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              rows="2"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            ></textarea>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_number')"
            :title="t('general.taxNumber')"
            :help="t('general.taxNumberHelp')"
          >
            <input
              v-model="values.tax_number"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :placeholder="t('general.nonePlaceholder')"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('general.reach')" :sub="t('general.reachAbout')">
          <SettingRow
            v-slot="c"
            v-bind="row('billing_email')"
            :title="t('general.billingEmail')"
            :help="t('general.billingEmailHelp')"
          >
            <input
              v-model="values.billing_email"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
              required
            />
          </SettingRow>
          <SettingRow v-slot="c" v-bind="row('phone')" :title="t('general.phone')">
            <input
              v-model="values.phone"
              type="tel"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
          <SettingRow v-slot="c" v-bind="row('website')" :title="t('general.website')">
            <div class="input-group" :class="{ 'has-validation': c.invalid }">
              <span class="input-group-text" aria-hidden="true">https://</span>
              <input
                v-model="values.website"
                class="form-control"
                :class="{ 'is-invalid': c.invalid }"
                :aria-labelledby="c.labelledby"
                :aria-describedby="c.describedby"
                autocomplete="off"
                autocapitalize="none"
                spellcheck="false"
              />
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('general.time')">
          <SettingRow
            v-slot="c"
            v-bind="row('time_zone')"
            :title="t('general.timeZone')"
            :help="t('general.timeZoneHelp')"
          >
            <select
              v-model="values.time_zone"
              class="form-select"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
            >
              <option v-for="z in NAMED_ZONES" :key="z.zone" :value="z.zone">
                {{ t("general.zoneNamed", { name: t(`zones.${z.name}`), zone: z.zone }) }}
              </option>
              <optgroup :label="t('general.otherZones')">
                <option v-for="z in zones" :key="z" :value="z">{{ z }}</option>
              </optgroup>
            </select>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('date_format')"
            :title="t('general.dates')"
            :help="t('general.datesHelp')"
            @reset="form.reset('date_format')"
          >
            <select
              v-model="values.date_format"
              class="form-select"
              :class="{ 'is-invalid': c.invalid }"
              :aria-label="t('general.dateFormat')"
              :aria-describedby="c.describedby"
            >
              <option v-for="f in choicesOf('date_format')" :key="f" :value="f">{{ writeDate(f, today) }}</option>
            </select>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('week_start')"
            :title="t('general.weekStart')"
            :help="t('general.weekStartHelp')"
            @reset="form.reset('week_start')"
          >
            <select
              v-model="values.week_start"
              class="form-select"
              :class="{ 'is-invalid': c.invalid }"
              :aria-label="t('general.weekStartLabel')"
              :aria-describedby="c.describedby"
            >
              <option v-for="d in choicesOf('week_start')" :key="d" :value="d">{{ t(`weekdays.${d}`) }}</option>
            </select>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('general.money')" :sub="t('general.moneyAbout')">
          <SettingRow v-slot="c" v-bind="currencyRow" :title="t('general.currency')" :help="t('general.currencyHelp')">
            <CurrencyChoice
              v-model:choose="choose"
              v-model:currency="currency"
              v-model:offered="offered"
              :currencies="choicesOf('currency')"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
              :invalid="c.invalid"
            />
            <div v-if="currencyInUse" class="small text-body-secondary mt-2">{{ currencyInUse }}</div>
          </SettingRow>
          <div v-if="values.customers_choose_currency === true" class="bc-set-pad pb-3">
            <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                <b>{{ t("general.noConversion") }}</b> {{ t("general.noConversionMore", { name: example }) }}
              </div>
            </div>
          </div>
          <SettingRow
            v-slot="c"
            v-bind="row('language')"
            :title="t('general.language')"
            :help="t('general.languageHelp')"
            @reset="form.reset('language')"
          >
            <div class="bc-language">
              <select
                v-model="values.language"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('general.languageLabel')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('language')" :key="l" :value="l" :lang="l">{{ languageName(l) }}</option>
              </select>
            </div>
            <div v-if="languageInUse" class="small text-body-secondary mt-2">{{ languageInUse }}</div>
          </SettingRow>
          <SettingRow
            v-bind="row('languages_offered')"
            :title="t('general.languagesOffered')"
            @reset="form.reset('languages_offered')"
          >
            <template #default="c">
              <LanguageChoice
                v-model="languagesOffered"
                :starting="text('language')"
                :labelledby="c.labelledby"
                :describedby="c.describedby"
                :invalid="c.invalid"
              />
            </template>
            <template #help>
              <I18nT keypath="general.languagesOfferedHelp" scope="global">
                <template #profile>
                  <RouterLink :to="{ name: 'admin-profile' }">{{ t("profile.title") }}</RouterLink>
                </template>
              </I18nT>
            </template>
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
    <TimeZoneModal
      v-if="form.ready.value"
      v-model:open="askingZone"
      :from="String(settings.time_zone?.value ?? 'UTC')"
      :to="text('time_zone')"
      :runs="runsAt"
      @change="save"
    />
  </SettingsPage>
</template>
