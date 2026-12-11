<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { getCustomers } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { payingNote } from "@/features/invoices/paying";
import { receiptNumber } from "@/features/payments/receipt";
import { getCounters, type Count, type Setting, type Value } from "@/features/settings/api";
import RaiseNumberModal from "@/features/settings/components/RaiseNumberModal.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { shortDay } from "@/utils/dates";
import { fileName } from "@/utils/fileNames";
import { formatNumber } from "@/utils/numbering";
import { percentUnits, readUnits } from "@/utils/numbers";
import { namedZone } from "@/utils/zones";

// Settings › Invoices & quotes: how documents are numbered, the terms a new customer starts on, the note at the foot of
// every invoice, and the PDF. Admins and Billing change it (settings.billing); the other roles that may see settings
// see it.
//
// The invoice number's form and its digits are one row, as the drawing has them, with the next number under them
// written as the form stands, saved or not; the quote number's, the credit note number's and the payment number's are
// the rows under it, each with its own next number. The counts the numbers come from are read beside the settings (getCounters): the next
// number, how many were numbered this year, and the raise, which is made in a window of its own and saved as it is
// made. The settings are saved together, at the foot of the page.
//
// How long a quote is good for is a row of the terms, as drawn, which sets a new quote's Valid until, and a new quote's
// deposit follows it. The terms on quotes, what a customer agrees to as they approve one, are among what documents say:
// empty, they are BillCycle's own words, which the box shows until they are changed, and typing those words again keeps
// BillCycle's. How to pay is what an invoice sent now in the business's currency says of paying, word for word, as
// Payments and General have it; it is changed there, not here. The file name's help is an example, as drawn: the next
// invoice's name, to the first customer the customer list shows, as the form being typed gives it (fileName). Until
// there is a next number to write, or a customer for a form that names one, it says what the names stand for.
const NUMBER = ["invoice_format", "invoice_digits"];
const PAYMENT = ["payment_format", "payment_digits"];
const CREDIT_NOTE = ["credit_note_format", "credit_note_digits"];
const QUOTE = ["quote_format", "quote_digits"];
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = [
  ...NUMBER,
  ...QUOTE,
  ...CREDIT_NOTE,
  ...PAYMENT,
  "restart_each_year",
  "payment_terms",
  "quote_days",
  "quote_deposit",
  "invoice_note",
  "quote_terms",
  "paper_size",
  "attach_pdf",
  "pdf_name",
  "stamps",
];
// The settings whose change moves the numbers still to come, which the bar says leaves those sent as they are.
const NUMBERING = [...NUMBER, ...QUOTE, ...CREDIT_NOTE, ...PAYMENT, "restart_each_year"];

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const customerWords = useCustomerWords();
const form = useSettingsForm("invoicing");
const { values, settings, refused } = form;
const counts = useLoad(() => getCounters());
const ids = { restart: useId(), attach: useId(), stamps: useId() };
// The customer the file name's example is to. Every role that sees settings sees customers; one that could not be read
// only leaves the example out.
const someone = ref("");
async function loadSomeone(): Promise<void> {
  try {
    someone.value = (await getCustomers({ limit: 1 })).items[0]?.name ?? "";
  } catch {
    // The help says what the names stand for instead.
  }
}
onMounted(() => {
  void form.load();
  void counts.load();
  void loadSomeone();
});

const canChange = computed(() => session.can("settings.billing"));
const invoices = computed<Count | null>(() => counts.data.value?.items.find((c) => c.kind === "invoice") ?? null);
const payments = computed<Count | null>(() => counts.data.value?.items.find((c) => c.kind === "payment") ?? null);
const creditNotes = computed<Count | null>(
  () => counts.data.value?.items.find((c) => c.kind === "credit_note") ?? null,
);
const quotes = computed<Count | null>(() => counts.data.value?.items.find((c) => c.kind === "quote") ?? null);

// The form's values as the controls take them: text as text, a whole number as a number, a switch as on or off.
const text = (name: string) =>
  computed({ get: () => String(values[name] ?? ""), set: (v: string) => (values[name] = v) });
const whole = (name: string) =>
  computed({ get: () => Number(values[name] ?? 0), set: (n: number) => (values[name] = n) });
const flag = (name: string) =>
  computed({ get: () => values[name] === true, set: (on: boolean) => (values[name] = on) });
const format = text("invoice_format");
const digits = whole("invoice_digits");
const paymentFormat = text("payment_format");
const paymentDigits = whole("payment_digits");
const creditNoteFormat = text("credit_note_format");
const creditNoteDigits = whole("credit_note_digits");
const quoteFormat = text("quote_format");
const quoteDigits = whole("quote_digits");
// The days a quote is good for, as typed: a whole number is kept as one, and anything else as it was typed, for the
// server to refuse under the row.
const quoteDays = computed({
  get: () => String(values.quote_days ?? ""),
  set: (s: string) => (values.quote_days = readUnits(s, 0, locale.value) ?? s),
});
// The deposit a new quote asks for, as typed, as the days are.
const quoteDeposit = computed({
  get: () => String(values.quote_deposit ?? ""),
  set: (s: string) => (values.quote_deposit = percentUnits(s, 0) ?? s),
});
const terms = whole("payment_terms");
const note = text("invoice_note");
const ownTerms = computed(() => t("invoicing.termsWords"));
const quoteTerms = computed({
  get: () => String(values.quote_terms ?? "") || ownTerms.value,
  set: (s: string) => (values.quote_terms = s.trim() === ownTerms.value ? "" : s),
});
// How to pay, as an invoice sent now in the business's currency says it (payingNote): checks go to the business's
// address, made out to its legal name, else its own.
const howToPay = computed(() => {
  const general = (name: string) => String(form.other("general", name)?.value ?? "");
  return payingNote(
    form.paying.value,
    { address: general("address"), to: general("legal_name") || general("business_name") },
    general("currency") || "USD",
    locale.value,
  );
});
const paper = text("paper_size");
const restart = flag("restart_each_year");
const attach = flag("attach_pdf");
const stamps = flag("stamps");
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];
const numbersOf = (name: string): number[] => choicesOf(name).map(Number);

// written is the number a count gives next, in a form and digits: those typed, under the form's row, and those saved,
// on the next number's row and in the raise's window, as the next invoice would take it now. "" until the count is
// read.
function written(form: string, digits: number, c: Count | null = invoices.value): string {
  return c ? formatNumber(form, digits, c.year, c.next) : "";
}
const typedNext = computed(() => written(format.value, digits.value));
const typedNextPayment = computed(() => written(paymentFormat.value, paymentDigits.value, payments.value));
const typedNextCreditNote = computed(() => written(creditNoteFormat.value, creditNoteDigits.value, creditNotes.value));
const typedNextQuote = computed(() => written(quoteFormat.value, quoteDigits.value, quotes.value));
const savedForm = computed(() => String(settings.value.invoice_format?.value ?? ""));
const savedDigits = computed(() => Number(settings.value.invoice_digits?.value ?? 4));
const savedNext = computed(() => written(savedForm.value, savedDigits.value));

// The placeholders are given as themselves, which a message cannot hold.
const braces = { year: "{year}", number: "{number}", customer: "{customer}" };
const numbersAbout = computed(() =>
  restart.value ? t("invoicing.numbersAboutYearly", braces) : t("invoicing.numbersAboutOnward", braces),
);

// The business's time zone, by its name when it has one, says when a year starts.
const restartHelp = computed(() => {
  const zone = String(form.other("general", "time_zone")?.value ?? "UTC");
  const name = namedZone(zone);
  return name ? t("invoicing.restartHelp", { zone: t(`zones.${name}`) }) : t("invoicing.restartHelpZone", { zone });
});

// The file name's example: the next invoice's file name as the forms stand, typed or saved, to someone.
const pdfName = text("pdf_name");
const fileNameHelp = computed(() => {
  if (!typedNext.value || (pdfName.value.includes("{customer}") && !someone.value)) {
    return t("invoicing.fileNameHelp", braces);
  }
  return t("invoicing.fileNameAs", { name: fileName(pdfName.value.trim(), typedNext.value, someone.value) });
});

// said is a value in words, as the source line says it: "Default: Net 30", "· was Letter".
function said(name: string, value: Value | null | undefined): string {
  switch (name) {
    case "payment_terms":
      return customerWords.terms(Number(value));
    case "paper_size":
      return t(`invoicing.papers.${String(value)}`);
    case "invoice_note":
      return (
        String(value ?? "")
          .split("\n")
          .filter(Boolean)
          .join(" ") || t("invoicing.none")
      );
    case "quote_terms":
      return (
        String(value ?? "")
          .split("\n")
          .filter(Boolean)
          .join(" ") || t("invoicing.ownTerms")
      );
    case "quote_days":
      return t("invoicing.quoteDaysSaid", { n: Number(value) }, Number(value));
    case "quote_deposit":
      return Number(value) > 0 ? t("invoicing.percentSaid", { n: Number(value) }) : t("invoicing.none");
    case "restart_each_year":
    case "attach_pdf":
    case "stamps":
      return value === true ? t("invoicing.on") : t("invoicing.off");
    default:
      return String(value ?? "");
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

// A number's row stands for its form and its digits: changed when either is, set by whoever last changed one of them.
const formSaid = (form?: Value | null, digits?: Value | null): string =>
  t("invoicing.formSaid", {
    form: String(form ?? ""),
    digits: t("invoicing.digits", { n: Number(digits) }, Number(digits)),
  });
function numberRowOf(names: string[]) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const [formSetting, digitsSetting] = names.map((n) => settings.value[n]);
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: formSetting ? { ...formSetting, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: names.some((n) => form.isDirty(n)),
    was: formSaid(formSetting?.value, digitsSetting?.value),
    byDefault: formSaid(formSetting?.default, digitsSetting?.default),
    error: names.includes(refused.setting) ? refused.message : "",
  };
}
const numberRow = computed(() => numberRowOf(NUMBER));
const paymentRow = computed(() => numberRowOf(PAYMENT));
const creditNoteRow = computed(() => numberRowOf(CREDIT_NOTE));
const quoteRow = computed(() => numberRowOf(QUOTE));
// Reset puts back both defaults, as the row stands for both.
const resetNumber = (): void => NUMBER.forEach((n) => form.reset(n));
const resetPayment = (): void => PAYMENT.forEach((n) => form.reset(n));
const resetCreditNote = (): void => CREDIT_NOTE.forEach((n) => form.reset(n));
const resetQuote = (): void => QUOTE.forEach((n) => form.reset(n));

// How many customers are on each terms, said with the terms a new customer starts on: "25 are on Net 15 and 15 on Net
// 30", in the order the terms are offered. It says nothing while there are no customers.
const termsHelp = computed(() => {
  const counts = form.inUse.value?.terms ?? {};
  const offered = numbersOf("payment_terms");
  const others = Object.keys(counts)
    .map(Number)
    .filter((d) => !offered.includes(d))
    .sort((a, b) => a - b);
  const each = [...offered, ...others].filter((d) => (counts[String(d)] ?? 0) > 0);
  if (each.length === 0) {
    return t("invoicing.paymentTermsHelp");
  }
  const said = each.map((d, i) => {
    const n = counts[String(d)] ?? 0;
    const words = { n, terms: customerWords.terms(d) };
    return i === 0 ? t("invoicing.termsFirst", words, n) : t("invoicing.termsMore", words);
  });
  const list = new Intl.ListFormat(locale.value, { type: "conjunction" }).format(said);
  return t("invoicing.paymentTermsHelpIn", { list });
});

// The count's figures, under the next number and under No gaps.
const raisedLine = computed(() => {
  const c = invoices.value;
  return c?.raised_at ? t("invoicing.raisedBy", { who: c.raised_by, when: shortDay(c.raised_at) }) : "";
});
const numberedLine = computed(() => {
  const c = invoices.value;
  if (!c) {
    return "";
  }
  const parts = [t("invoicing.numbered", { n: c.issued }, c.issued)];
  if (c.skipped > 0) {
    parts.push(t("invoicing.skipped", { n: c.skipped }));
  }
  return parts.join(" · ");
});

// What the bar counts is rows, as the person changed them: a form and its digits are one change.
const changes = computed(
  () =>
    new Set(
      form.dirty.value.map((n) =>
        NUMBER.includes(n)
          ? "number"
          : PAYMENT.includes(n)
            ? "payment"
            : CREDIT_NOTE.includes(n)
              ? "credit_note"
              : QUOTE.includes(n)
                ? "quote"
                : n,
      ),
    ).size,
);
const why = computed(() => (NUMBERING.some((n) => form.isDirty(n)) ? t("invoicing.why") : ""));
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
    // Whether each year starts again says where a count that has given nothing this year stands, so the count is read
    // again as the settings now are.
    void counts.load();
  }
}

const raising = ref(false);
function raised(c: Count): void {
  if (counts.data.value) {
    counts.data.value = { items: counts.data.value.items.map((x) => (x.kind === c.kind ? c : x)) };
  }
  toasts.success(t("invoicing.raised", { number: formatNumber(savedForm.value, savedDigits.value, c.year, c.next) }));
}
</script>

<template>
  <SettingsPage :title="t('settings.invoicing')" :sub="t('invoicing.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <div v-else-if="counts.error.value && !invoices" class="alert alert-danger" role="alert">
      {{ counts.error.value }}
    </div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('invoicing.numbers')" :sub="numbersAbout">
          <SettingRow v-slot="c" v-bind="numberRow" :title="t('invoicing.invoiceNumbers')" @reset="resetNumber">
            <div class="row g-2">
              <div class="col-sm-7">
                <input
                  v-model="format"
                  class="form-control font-monospace"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.formLabel')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                  autocapitalize="none"
                  spellcheck="false"
                />
              </div>
              <div class="col-sm-5">
                <select
                  v-model="digits"
                  class="form-select"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.digitsLabel')"
                  :aria-describedby="c.describedby"
                >
                  <option v-for="d in numbersOf('invoice_digits')" :key="d" :value="d">
                    {{ t("invoicing.digits", { n: d }, d) }}
                  </option>
                </select>
              </div>
            </div>
            <div v-if="typedNext" class="small mt-2">
              <I18nT keypath="invoicing.next" scope="global">
                <template #number>
                  <b class="font-monospace">{{ typedNext }}</b>
                </template>
              </I18nT>
            </div>
          </SettingRow>
          <div v-if="numberRow.dirty" class="bc-set-pad pb-3">
            <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                {{ typedNext ? t("invoicing.formNote", { number: typedNext }) : t("invoicing.formNoteNoNumber") }}
              </div>
            </div>
          </div>
          <SettingRow v-slot="c" v-bind="quoteRow" :title="t('invoicing.quoteNumbers')" @reset="resetQuote">
            <div class="row g-2">
              <div class="col-sm-7">
                <input
                  v-model="quoteFormat"
                  class="form-control font-monospace"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.quoteFormLabel')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                  autocapitalize="none"
                  spellcheck="false"
                />
              </div>
              <div class="col-sm-5">
                <select
                  v-model="quoteDigits"
                  class="form-select"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.digitsLabel')"
                  :aria-describedby="c.describedby"
                >
                  <option v-for="d in numbersOf('quote_digits')" :key="d" :value="d">
                    {{ t("invoicing.digits", { n: d }, d) }}
                  </option>
                </select>
              </div>
            </div>
            <div v-if="typedNextQuote" class="small mt-2">
              <I18nT keypath="invoicing.next" scope="global">
                <template #number>
                  <b class="font-monospace">{{ typedNextQuote }}</b>
                </template>
              </I18nT>
            </div>
          </SettingRow>
          <div v-if="quoteRow.dirty" class="bc-set-pad pb-3">
            <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                {{
                  typedNextQuote
                    ? t("invoicing.quoteFormNote", { number: typedNextQuote })
                    : t("invoicing.quoteFormNoteNoNumber")
                }}
              </div>
            </div>
          </div>
          <SettingRow
            v-slot="c"
            v-bind="creditNoteRow"
            :title="t('invoicing.creditNoteNumbers')"
            @reset="resetCreditNote"
          >
            <div class="row g-2">
              <div class="col-sm-7">
                <input
                  v-model="creditNoteFormat"
                  class="form-control font-monospace"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.creditNoteFormLabel')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                  autocapitalize="none"
                  spellcheck="false"
                />
              </div>
              <div class="col-sm-5">
                <select
                  v-model="creditNoteDigits"
                  class="form-select"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.digitsLabel')"
                  :aria-describedby="c.describedby"
                >
                  <option v-for="d in numbersOf('credit_note_digits')" :key="d" :value="d">
                    {{ t("invoicing.digits", { n: d }, d) }}
                  </option>
                </select>
              </div>
            </div>
            <div v-if="typedNextCreditNote" class="small mt-2">
              <I18nT keypath="invoicing.next" scope="global">
                <template #number>
                  <b class="font-monospace">{{ typedNextCreditNote }}</b>
                </template>
              </I18nT>
            </div>
          </SettingRow>
          <div v-if="creditNoteRow.dirty" class="bc-set-pad pb-3">
            <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                {{
                  typedNextCreditNote
                    ? t("invoicing.creditNoteFormNote", { number: typedNextCreditNote })
                    : t("invoicing.creditNoteFormNoteNoNumber")
                }}
              </div>
            </div>
          </div>
          <SettingRow
            v-slot="c"
            v-bind="paymentRow"
            :title="t('invoicing.paymentNumbers')"
            :help="
              typedNextPayment
                ? t('invoicing.paymentNumbersHelp', { number: receiptNumber(typedNextPayment) })
                : t('invoicing.paymentNumbersHelpNoNumber')
            "
            @reset="resetPayment"
          >
            <div class="row g-2">
              <div class="col-sm-7">
                <input
                  v-model="paymentFormat"
                  class="form-control font-monospace"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.paymentFormLabel')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                  autocapitalize="none"
                  spellcheck="false"
                />
              </div>
              <div class="col-sm-5">
                <select
                  v-model="paymentDigits"
                  class="form-select"
                  :class="{ 'is-invalid': c.invalid }"
                  :aria-label="t('invoicing.digitsLabel')"
                  :aria-describedby="c.describedby"
                >
                  <option v-for="d in numbersOf('payment_digits')" :key="d" :value="d">
                    {{ t("invoicing.digits", { n: d }, d) }}
                  </option>
                </select>
              </div>
            </div>
            <div v-if="typedNextPayment" class="small mt-2">
              <I18nT keypath="invoicing.next" scope="global">
                <template #number>
                  <b class="font-monospace">{{ typedNextPayment }}</b>
                </template>
              </I18nT>
            </div>
          </SettingRow>
          <div v-if="paymentRow.dirty" class="bc-set-pad pb-3">
            <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                {{
                  typedNextPayment
                    ? t("invoicing.paymentFormNote", { number: typedNextPayment })
                    : t("invoicing.paymentFormNoteNoNumber")
                }}
              </div>
            </div>
          </div>
          <SettingRow
            v-slot="c"
            v-bind="row('restart_each_year')"
            :title="t('invoicing.restart')"
            :help="restartHelp"
            @reset="form.reset('restart_each_year')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.restart"
                v-model="restart"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.restart">{{ t("invoicing.restart") }}</label>
            </div>
          </SettingRow>
          <SettingRow :title="t('invoicing.nextInvoice')" :help="t('invoicing.nextInvoiceHelp')">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span v-if="savedNext" class="font-monospace fw-semibold">{{ savedNext }}</span>
              <button
                type="button"
                class="btn btn-outline-secondary btn-sm"
                :disabled="!invoices"
                @click="raising = true"
              >
                {{ t("invoicing.raise") }}
              </button>
            </div>
            <template #source>
              <span>{{ raisedLine || t("settings.source.default", { value: t("invoicing.nextInOrder") }) }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('invoicing.noGaps')" :help="t('invoicing.noGapsHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("invoicing.alwaysOn") }}
            </span>
            <template v-if="numberedLine" #source>
              <span>{{ numberedLine }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('invoicing.terms')">
          <SettingRow
            v-slot="c"
            v-bind="row('payment_terms')"
            :title="t('invoicing.paymentTerms')"
            :help="termsHelp"
            @reset="form.reset('payment_terms')"
          >
            <select
              v-model="terms"
              class="form-select"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
            >
              <option v-for="d in numbersOf('payment_terms')" :key="d" :value="d">{{ customerWords.terms(d) }}</option>
            </select>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('quote_days')"
            :title="t('invoicing.quoteDays')"
            :help="t('invoicing.quoteDaysHelp')"
            @reset="form.reset('quote_days')"
          >
            <div style="max-width: 10rem">
              <div class="input-group" :class="{ 'has-validation': c.invalid }">
                <input
                  v-model="quoteDays"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid }"
                  inputmode="numeric"
                  autocomplete="off"
                  :aria-label="t('invoicing.quoteDaysLabel')"
                  :aria-describedby="c.describedby"
                />
                <span class="input-group-text">{{ t("invoicing.days") }}</span>
              </div>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('quote_deposit')"
            :title="t('invoicing.quoteDeposit')"
            :help="t('invoicing.quoteDepositHelp')"
            @reset="form.reset('quote_deposit')"
          >
            <div style="max-width: 10rem">
              <div class="input-group" :class="{ 'has-validation': c.invalid }">
                <input
                  v-model="quoteDeposit"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid }"
                  inputmode="numeric"
                  autocomplete="off"
                  :aria-label="t('invoicing.quoteDepositLabel')"
                  :aria-describedby="c.describedby"
                />
                <span class="input-group-text">%</span>
              </div>
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('invoicing.documentsSay')">
          <SettingRow
            v-slot="c"
            v-bind="row('invoice_note')"
            :title="t('invoicing.note')"
            :help="t('invoicing.noteHelp')"
            resettable
            @reset="form.reset('invoice_note')"
          >
            <textarea
              v-model="note"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              rows="3"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
            ></textarea>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('quote_terms')"
            :title="t('invoicing.quoteTerms')"
            :help="t('invoicing.quoteTermsHelp')"
            resettable
            @reset="form.reset('quote_terms')"
          >
            <textarea
              v-model="quoteTerms"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              rows="4"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
            ></textarea>
          </SettingRow>
          <SettingRow :title="t('invoicing.howToPay')" :help="t('invoicing.howToPayHelp')">
            <p class="small mb-0 p-2 border rounded bg-body-tertiary" data-test="how-to-pay">
              {{ howToPay || t("invoicing.howToPayNone") }}
            </p>
            <template #source>
              <span>{{ t("invoicing.followsPayments") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('invoicing.pdf')">
          <SettingRow
            v-slot="c"
            v-bind="row('paper_size')"
            :title="t('invoicing.paper')"
            @reset="form.reset('paper_size')"
          >
            <div class="btn-group btn-group-sm" role="group" :aria-labelledby="c.labelledby">
              <button
                v-for="p in choicesOf('paper_size')"
                :key="p"
                type="button"
                class="btn btn-outline-secondary"
                :class="{ active: paper === p }"
                :aria-pressed="paper === p"
                @click="paper = p"
              >
                {{ t(`invoicing.papers.${p}`) }}
              </button>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('attach_pdf')"
            :title="t('invoicing.attach')"
            :help="t('invoicing.attachHelp')"
            @reset="form.reset('attach_pdf')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.attach"
                v-model="attach"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.attach">{{ t("invoicing.attachSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('pdf_name')"
            :title="t('invoicing.fileName')"
            :help="fileNameHelp"
            @reset="form.reset('pdf_name')"
          >
            <input
              v-model="values.pdf_name"
              class="form-control font-monospace"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('stamps')"
            :title="t('invoicing.stamps')"
            :help="t('invoicing.stampsHelp')"
            @reset="form.reset('stamps')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.stamps"
                v-model="stamps"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.stamps">{{ t("invoicing.stampsSwitch") }}</label>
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
    <RaiseNumberModal
      v-if="invoices"
      v-model:open="raising"
      :count="invoices"
      :form="savedForm"
      :digits="savedDigits"
      @raised="raised"
    />
  </SettingsPage>
</template>
