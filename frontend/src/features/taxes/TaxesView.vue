<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import type { Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { type Collected, type EUCountry, getTaxes, type Rate, type Region, type TaxPage } from "@/features/taxes/api";
import ChoiceRadios from "@/features/taxes/components/ChoiceRadios.vue";
import RateChangeModal from "@/features/taxes/components/RateChangeModal.vue";
import RegionModal from "@/features/taxes/components/RegionModal.vue";
import TaxCountries from "@/features/taxes/components/TaxCountries.vue";
import TaxEU from "@/features/taxes/components/TaxEU.vue";
import TaxRateModal from "@/features/taxes/components/TaxRateModal.vue";
import TaxRates from "@/features/taxes/components/TaxRates.vue";
import TaxRegions from "@/features/taxes/components/TaxRegions.vue";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// Settings › Taxes: how tax is charged, by where each customer is or one rate everywhere; the states the business
// collects tax in, the European Union's VAT, and the other countries, or the named rates; how tax is worked out; and the
// customers who pay none. Admins and Billing change it (settings.billing); the other roles that may see settings see it.
//
// The settings are saved together, at the foot of the page. The places and the rates are saved as each window is, and
// the page shows what each answered. What the page shows follows Tax by as the form holds it, saved or not: choosing
// one rate everywhere shows the rates it would charge, and who would start paying tax.
//
// Beside the rates and the exempt customers it says what this year's tax came to, as Reports › Tax collected adds it
// up, so that the two agree. It is read again once the day tax counts is changed, which it is added up by.
//
// Two rows are not drawn: the words Tax invoice, which some countries want on an invoice that charges tax, and when tax
// counts, since many businesses owe it from the day they issue an invoice, and others once it is paid.
//
// Under how tax is worked out, the processing fee's row says, as drawn, where the fee is set, Settings › Payments, for
// each payment provider, and that it is not taxed. Nothing taxes a fee, as Payments has no setting to tax it, so where
// that comes from is said as how BillCycle always works, rather than as the drawing's Follows Payments.
const BY = ["location", "one_rate"];
const PRICES = ["before_tax", "including_tax"];
const ROUNDINGS = ["total", "line"];
const COUNTS = ["paid", "issued"];
const CONSUMERS = ["their_rate", "our_rate"];
// The settings with a row here; a refusal that names another is said above the bar.
const EU_ROWS = ["tax_eu_vat", "tax_eu_number", "tax_eu_consumers", "tax_eu_reverse_charge"];
const ROWS = [
  "tax_by",
  "tax_prices",
  "tax_rounding",
  "tax_show_rates",
  "tax_invoice_heading",
  "tax_late_fees",
  "tax_counts",
  "tax_ask_certificate",
  ...EU_ROWS,
];
// The settings whose change reaches documents not yet issued, which the bar says leaves those sent as they are.
const REACH = ["tax_by", "tax_prices", "tax_rounding", ...EU_ROWS];

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const words = useTaxWords();
const form = useSettingsForm("taxes");
const { values, settings, refused } = form;
const page = useLoad(() => getTaxes());
const ids = { showRates: useId(), taxInvoice: useId(), lateFees: useId(), ask: useId() };
onMounted(() => {
  void form.load();
  void page.load();
});

const canChange = computed(() => session.can("settings.billing"));
const data = computed(() => page.data.value);
const byLocation = computed(() => values.tax_by === "location");

// The form's values as the controls take them: a choice as text, a switch as on or off.
const choice = (name: string) =>
  computed({ get: () => String(values[name] ?? ""), set: (v: string) => (values[name] = v) });
const flag = (name: string) =>
  computed({ get: () => values[name] === true, set: (on: boolean) => (values[name] = on) });
const taxBy = choice("tax_by");
const prices = choice("tax_prices");
const showRates = flag("tax_show_rates");
const taxInvoice = flag("tax_invoice_heading");
const lateFees = flag("tax_late_fees");
const counts = choice("tax_counts");
const askCertificate = flag("tax_ask_certificate");
const euCharge = flag("tax_eu_vat");
const euNumber = choice("tax_eu_number");
const euConsumers = choice("tax_eu_consumers");
const euReverse = flag("tax_eu_reverse_charge");

const byOptions = computed(() => [
  { value: "location", label: t("taxes.byLocation"), help: t("taxes.byLocationHelp") },
  { value: "one_rate", label: t("taxes.oneRate"), help: t("taxes.oneRateHelp") },
]);
const priceOptions = computed(() => [
  { value: "before_tax", label: t("taxes.beforeTax") },
  { value: "including_tax", label: t("taxes.includingTax") },
]);
const countsOptions = computed(() => [
  { value: "paid", label: t("taxes.countsPaid"), help: t("taxes.countsPaidHelp") },
  { value: "issued", label: t("taxes.countsIssued"), help: t("taxes.countsIssuedHelp") },
]);
const roundingSaid = (r: string): string => (r === "line" ? t("taxes.onEachLine") : t("taxes.onTheTotal"));

// said is a value in words, as the source line says it: "Default: one rate everywhere", "· was before tax".
function said(name: string, value: Value | null | undefined): string {
  const v = String(value ?? "");
  switch (name) {
    case "tax_by":
      return BY.includes(v) ? t(`taxes.said.by.${v}`) : v;
    case "tax_prices":
      return PRICES.includes(v) ? t(`taxes.said.prices.${v}`) : v;
    case "tax_rounding":
      return ROUNDINGS.includes(v) ? t(`taxes.said.rounding.${v}`) : v;
    case "tax_counts":
      return COUNTS.includes(v) ? t(`taxes.said.counts.${v}`) : v;
    case "tax_eu_consumers":
      return CONSUMERS.includes(v) ? t(`taxes.said.consumers.${v}`) : v;
    case "tax_eu_number":
      return v || t("taxes.said.none");
    default:
      return value === true ? t("taxes.said.on") : t("taxes.said.off");
  }
}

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

// What choosing one rate everywhere would do, said before it is saved: the rate everyone's taxable lines would take,
// and how many customers pay no tax now. Those are the customers in no listed place, and those in a listed one with no
// tax of its own but in no town with a rate. An exempt customer pays none either way.
const oneRateNote = computed(() => {
  const d = data.value;
  if (!d || !form.isDirty("tax_by") || values.tax_by !== "one_rate") {
    return "";
  }
  const rate = d.rates.find((r) => r.default);
  if (!rate) {
    return t("taxes.oneRateNone");
  }
  // Who pays no tax now: whoever is in a listed place that charges none, but not in one of its towns with a rate of its
  // own, and everyone everywhere else.
  const free = d.regions.filter((r) => words.untaxed(r) && r.customers > r.in_towns);
  const n = d.elsewhere.customers + free.reduce((sum, r) => sum + r.customers - r.in_towns, 0);
  const percent = words.percent(rate.rate);
  if (n === 0) {
    return t("taxes.oneRateSame", { rate: percent });
  }
  // They are named by where they are, as the drawing names them, unless some have an address that says nowhere.
  if (d.elsewhere.no_place > 0) {
    return t("taxes.oneRateStart", { rate: percent, n }, n);
  }
  const places = [
    ...free.map((r) => words.listed(r.country, r.region)),
    ...d.elsewhere.places.map((p) => words.place(p.country, p.region)),
  ];
  return t("taxes.oneRateStartIn", { rate: percent, n, places: words.few(places) }, n);
});

const why = computed(() => (REACH.some((n) => form.isDirty(n)) ? t("taxes.why") : ""));
// A refusal of a setting with no row on the page now, as the European Union's have none with one rate everywhere, is
// said over the bar too.
const rows = computed(() => (byLocation.value ? ROWS : ROWS.filter((name) => !EU_ROWS.includes(name))));
const unplaced = computed(() => (refused.message && !rows.value.includes(refused.setting) ? refused.message : ""));
const exemptCount = computed(() => data.value?.exempt.length ?? 0);

// The tax collected this year, or charged where it counts when an invoice is issued: in the business's currency, though
// it is nothing, and a line for each other currency anything was in, never added to it. Whoever may read the reports is
// led to the one that adds it up.
const collected = computed(() => {
  const [first, ...others] = data.value?.collected ?? [];
  const by = data.value?.counts ?? "paid";
  const say = (c: Collected): string => money(c.amount, c.currency, locale.value);
  return {
    title: t(`taxes.collected.${by}`),
    first: first ? say(first) : "",
    on: ` ${t(`taxes.collectedOn.${by}`)}`,
    others: others.filter((c) => c.amount !== 0).map((c) => t("taxes.collectedPlus", { amount: say(c) })),
  };
});
const canSeeReports = computed(() => session.can("records.read"));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || form.dirty.value.length === 0) {
    return;
  }
  const recount = form.isDirty("tax_counts");
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
    if (recount) {
      void page.load();
    }
  }
}

// ---- The windows: a place added or edited, a place's rate changed, a rate added or edited. Each answers with the
// page as the change left it. Added from the United States' section, a place starts as a state.
const regionOpen = ref(false);
const region = ref<Region | null>(null);
const inStates = ref(true);
const changeOpen = ref(false);
const changing = ref<Region | null>(null);
const changingEU = ref<EUCountry | null>(null);
const rateOpen = ref(false);
const rate = ref<Rate | null>(null);

function openRegion(r: Region | null, states = true): void {
  region.value = r;
  inStates.value = states;
  regionOpen.value = true;
}
function openChange(r: Region | null, eu: EUCountry | null = null): void {
  changing.value = r;
  changingEU.value = eu;
  changeOpen.value = true;
}
function openRate(r: Rate | null): void {
  rate.value = r;
  rateOpen.value = true;
}
function saved(answer: TaxPage, message: string, detail: string): void {
  page.data.value = answer;
  toasts.success(message, detail || undefined);
}
</script>

<template>
  <SettingsPage :title="t('settings.taxes')" :sub="t('taxes.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <div v-else-if="page.error.value && !data" class="alert alert-danger" role="alert">{{ page.error.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('taxes.howCharged')">
          <SettingRow v-slot="c" v-bind="row('tax_by')" :title="t('taxes.taxBy')" @reset="form.reset('tax_by')">
            <ChoiceRadios
              v-model="taxBy"
              :options="byOptions"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
            />
          </SettingRow>
          <div v-if="oneRateNote" class="bc-set-pad pb-3">
            <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">{{ oneRateNote }}</div>
            </div>
          </div>
          <SettingRow v-else-if="byLocation" :title="t('taxes.where')" :help="t('taxes.whereHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("taxes.fromAddress") }}
            </span>
            <template #source>
              <span>{{ t("taxes.always") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <template v-if="data">
          <template v-if="byLocation">
            <TaxRegions
              :page="data"
              :can-change="canChange"
              @add="openRegion(null)"
              @change="(r) => openChange(r)"
              @edit="(r) => openRegion(r)"
            />
            <TaxEU
              v-model:charge="euCharge"
              v-model:number="euNumber"
              v-model:consumers="euConsumers"
              v-model:reverse="euReverse"
              :page="data"
              :can-change="canChange"
              :row="row"
              @reset="(name) => form.reset(name)"
              @change="(c) => openChange(null, c)"
            />
            <TaxCountries
              :page="data"
              :can-change="canChange"
              :eu-charged="euCharge"
              @add="openRegion(null, false)"
              @change="(r) => openChange(r)"
              @edit="(r) => openRegion(r)"
            />
          </template>
          <TaxRates
            v-else
            :rates="data.rates"
            :exempt-invoices="data.exempt_invoices"
            :can-change="canChange"
            @add="openRate(null)"
            @edit="openRate"
          />
        </template>

        <SettingsSection :title="t('taxes.howWorkedOut')">
          <SettingRow
            v-slot="c"
            v-bind="row('tax_prices')"
            :title="t('taxes.prices')"
            @reset="form.reset('tax_prices')"
          >
            <ChoiceRadios
              v-model="prices"
              :options="priceOptions"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_rounding')"
            :title="t('taxes.rounding')"
            :help="t('taxes.roundingHelp')"
            @reset="form.reset('tax_rounding')"
          >
            <select
              v-model="values.tax_rounding"
              class="form-select"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
            >
              <option v-for="r in ROUNDINGS" :key="r" :value="r">{{ roundingSaid(r) }}</option>
            </select>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_show_rates')"
            :title="t('taxes.onDocuments')"
            :help="t('taxes.onDocumentsHelp')"
            @reset="form.reset('tax_show_rates')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.showRates"
                v-model="showRates"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.showRates">{{ t("taxes.showRates") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_invoice_heading')"
            :title="t('taxes.taxInvoice')"
            :help="t('taxes.taxInvoiceHelp')"
            @reset="form.reset('tax_invoice_heading')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.taxInvoice"
                v-model="taxInvoice"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.taxInvoice">{{ t("taxes.taxInvoiceSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_late_fees')"
            :title="t('taxes.lateFees')"
            :help="t('taxes.lateFeesHelp')"
            @reset="form.reset('tax_late_fees')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.lateFees"
                v-model="lateFees"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.lateFees">{{ t("taxes.lateFeesSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_counts')"
            :title="t('taxes.whenCounts')"
            :help="t('taxes.whenCountsHelp')"
            @reset="form.reset('tax_counts')"
          >
            <ChoiceRadios
              v-model="counts"
              :options="countsOptions"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
            />
          </SettingRow>
          <SettingRow :title="t('taxes.fee')">
            <template #help>
              <I18nT keypath="taxes.feeHelp" scope="global">
                <template #payments>
                  <RouterLink :to="{ name: 'admin-settings-payments' }">{{ t("taxes.feePayments") }}</RouterLink>
                </template>
              </I18nT>
            </template>
            <span class="text-body-secondary">{{ t("taxes.feeNotTaxed") }}</span>
            <template #source>
              <span>{{ t("taxes.always") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('taxes.exemptions')">
          <SettingRow :title="t('taxes.exemptCustomers')" :help="t('taxes.exemptCustomersHelp')">
            <ul v-if="data && data.exempt.length > 0" class="list-unstyled mb-0 d-grid gap-1">
              <li v-for="e in data.exempt" :key="e.slug">
                <RouterLink
                  :to="{ name: 'admin-customer', params: { slug: e.slug } }"
                  class="fw-semibold link-body-emphasis"
                >
                  {{ e.name }}
                </RouterLink>
                <span class="d-block small text-body-secondary">
                  {{ words.certificate(e.certificate, e.expires, data.today) }}
                </span>
              </li>
            </ul>
            <span v-else class="text-body-secondary">{{ t("taxes.noneExempt") }}</span>
            <template #source>
              <span>{{ t("taxes.exemptCount", { n: exemptCount }, exemptCount) }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('tax_ask_certificate')"
            :title="t('taxes.askCertificate')"
            :help="t('taxes.askCertificateHelp')"
            @reset="form.reset('tax_ask_certificate')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.ask"
                v-model="askCertificate"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.ask">{{ t("taxes.askCertificateSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow v-if="collected.first" :title="collected.title">
            <span class="fw-semibold">{{ collected.first }}</span>{{ collected.on
            }}<template v-if="canSeeReports"
              >{{ " · "
              }}<RouterLink :to="{ name: 'admin-reports', params: { report: 'tax' } }">{{
                t("taxes.collectedReports")
              }}</RouterLink></template
            >
            <span v-for="line in collected.others" :key="line" class="d-block small text-body-secondary">{{
              line
            }}</span>
            <template #source>
              <span>{{ t("taxes.collectedFrom") }}</span>
            </template>
          </SettingRow>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="form.dirty.value.length"
            :why="why"
            :busy="form.busy.value"
            :read-only="!canChange"
            @discard="form.discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
    <template v-if="data">
      <RegionModal v-model:open="regionOpen" :region="region" :page="data" :states="inStates" @saved="saved" />
      <RateChangeModal
        v-model:open="changeOpen"
        :region="changing"
        :eu="changingEU"
        :today="data.today"
        @saved="saved"
      />
      <TaxRateModal v-model:open="rateOpen" :rate="rate" :rates="data.rates" @saved="saved" />
    </template>
  </SettingsPage>
</template>
