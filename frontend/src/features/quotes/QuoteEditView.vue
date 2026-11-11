<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { getCustomFields } from "@/features/custom-fields/api";
import { getCustomer, type Customer } from "@/features/customers/api";
import { getSubscriptions, type Charges, type Listed as Subscription } from "@/features/subscriptions/api";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import AddLineMenu from "@/features/invoices/components/AddLineMenu.vue";
import LinesEditor from "@/features/invoices/components/LinesEditor.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { asked, blankRow, discountRow, productRow, readRow, rowOf, type Row } from "@/features/invoices/lines";
import { draftFields } from "@/features/invoices/sheet";
import type { Product } from "@/features/products/api";
import {
  createQuote,
  deleteQuote,
  getChoices,
  getOutgoing,
  getQuote,
  quotePDF,
  saveQuote,
  sendQuote,
  workOut,
  type MonthlyAs,
  type OneTimeAs,
  type Quote,
  type QuoteEmail,
  type QuoteForm,
  type QuoteLine,
  type Worked,
} from "@/features/quotes/api";
import QuoteSendModal from "@/features/quotes/components/QuoteSendModal.vue";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import type { SheetQuote } from "@/features/quotes/sheet";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import type { FieldValues } from "@/utils/customFields";
import { addDays, longDay } from "@/utils/dates";
import { savedName } from "@/utils/methodNames";
import { money } from "@/utils/money";
import { callName } from "@/utils/names";

// Writing a quote, at /quotes/new, or changing a draft, at /quotes/{number}/edit, as the drawing's editor: who it is
// for and its days, in Customer and dates; its lines, each billed once or every month and taxable or not, with the
// totals the server works out as they are typed, with the customer's own rates; and the note printed under the lines.
// A quote takes its number when it is first saved, in that save's year, so a new one's head says the number it will
// take, and the field shows it, read-only, as it does a draft's own.
//
// Customer and dates: choosing a customer fills Send to with where their quotes go, and their address sets the tax;
// a new quote is dated today and valid for as many days as Settings › Invoices & quotes says, Valid until following the
// quote date until it is typed; Prepared by is whoever writes it, or anybody who writes quotes, and is for staff alone.
// A new quote can start from a customer (?customer=) or from another quote (?from=), as Copy into a new quote makes it:
// that quote's customer, recipients, title, lines and note, dated today, prepared by whoever copies it.
//
// The totals are of what is billed once: its subtotal, a line for each tax on it, and its total; then what is billed
// every month, before tax, which each invoice its subscription makes is taxed on. Until a customer is chosen there is
// no tax to come between the subtotal and the total, so the subtotal waits for one, as the drawing's new quote has it. Preview is the quote as the customer
// will read it, beside what sending it will say: where it goes, its language and currency, what it comes to, the
// deposit it asks for, and the last day it can be approved, with Send under them for the roles that send quotes, filling
// the card, as the drawing has it and the invoice editor's Preview does.
//
// When they approve says what approving sets going, once a customer is chosen. What it bills once: the deposit invoice,
// which is drafted with the quote, an invoice for all of it, or nothing yet; the deposit radio is there while Deposit's
// switch is on, which it is one choice with, and choosing another turns the switch off, as typing a percent turns it on.
// A new quote asks for the deposit Settings › Invoicing says, or none. What it bills every month, when it bills any: added
// to one of the customer's subscriptions that can take it (billed every month in the quote's currency, neither ended
// nor cancelled), the first of them for a new customer chosen, or a subscription of its own. The server says when the
// one chosen can no longer take it.
//
// Send opens the send window, for the roles that send quotes, and sends the quote as the editor has it, keeping it as it
// goes; a new quote is saved first, to take its number. A quote waiting on its customer opens here too, from its page's
// Edit and resend: it is changed only as it is sent again, so the editor offers Send alone, and it stays with its
// customer. Any other quote sent has its page instead, which its address here opens.
//
// Save draft keeps it as it is. More, on a draft, opens its PDF, starts a new quote from it, and deletes it, which
// leaves its number unused. A refusal is said under the field it names until what is in the field changes, as in the
// invoice editor.
//
// The business's own fields on quotes, as Settings › Custom fields sets them, end Customer and dates, every one, in
// their order, as the invoice editor's end its Bill to: one required of the quote, always or while the chosen
// customer's yes-or-no field says yes, is marked so, and sending refuses it empty, naming it. A copy starts without
// them. Preview prints them as the quote sent would, with the customer's own that a customer is shown under Prepared
// for.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const { become } = usePageRouter();
const toasts = useToastsStore();
const session = useAdminSessionStore();
const words = useInvoiceWords();
const quoteWords = useQuoteWords();
const customerWords = useCustomerWords();
// A draft read or saved is among what the search box lists as opened lately.
const recent = useOpened();
const ids = {
  customer: useId(),
  sendTo: useId(),
  title: useId(),
  issued: useId(),
  valid: useId(),
  number: useId(),
  numberHelp: useId(),
  preparer: useId(),
  note: useId(),
  asking: useId(),
  percent: useId(),
  once: useId(),
  monthly: useId(),
  signedCopy: useId(),
};

const number = computed(() => (route.name === "admin-quote-edit" ? String(route.params.number) : ""));
const editing = computed(() => number.value !== "");
const canSend = computed(() => session.can("quotes.send"));
// In Preview the form is hidden rather than taken away, so that Save draft still reads its rows. It is hidden with
// d-none, as the box its cards are laid out in is shown with d-grid, which is !important.
const previewing = computed(() => route.query.view === "preview");

const choices = useLoad(() => getChoices());
// The custom fields, read once, as the choices are: those on quotes are asked for, and the customer's are printed by
// the preview.
const customFields = useLoad(() => getCustomFields());
const ownFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "quote"));
// What the quote holds in them, by variable.
const values = ref<FieldValues>({});
const fieldHelp = computed(() => Object.fromEntries(ownFields.value.map((f) => [f.var, t("customFields.help")])));
// The quote as it was last kept, which the head says; null for a new quote, and while it is read.
const kept = ref<Quote | null>(null);
const loadError = ref("");
const ready = computed(
  () => choices.data.value !== null && customFields.data.value !== null && (!editing.value || kept.value !== null),
);

const form = reactive({
  customer: "",
  sendTo: [] as string[],
  title: "",
  issuedOn: "",
  // A last day typed, or "" while it follows the quote date.
  validUntil: "",
  note: "",
  preparedBy: 0,
  // What approving does: the percent is as typed, kept while another choice is made.
  oneTimeAs: "invoice" as OneTimeAs,
  depositPercent: "",
  monthlyAs: "own" as MonthlyAs,
  subscription: 0,
  // Whether the customer is emailed the signed copy once they approve it online: on for a new quote.
  signedCopy: true,
});
const rows = ref<Row[]>([]);
// The chosen customer, as their page has them: who the sheet is prepared for, their address for the tax's words, and
// their language and currency.
const chosen = ref<Customer | null>(null);
const customerError = ref("");
const currency = computed(
  () => chosen.value?.currency || kept.value?.currency || choices.data.value?.currency || "USD",
);
const validFollows = computed(() =>
  form.issuedOn && choices.data.value ? addDays(form.issuedOn, choices.data.value.days) : "",
);
const validShown = computed(() => form.validUntil || validFollows.value);
function typeValid(day: string): void {
  form.validUntil = day === validFollows.value ? "" : day;
}

// Whoever writes a new quote prepares it, while they may write quotes.
const me = (): number => {
  const id = session.me?.id ?? 0;
  return choices.data.value?.preparers.some((p) => p.id === id) ? id : 0;
};

// A new quote is dated today, with one empty line to type on.
function startNew(): void {
  const c = choices.data.value!;
  Object.assign(form, {
    customer: "",
    sendTo: [],
    title: "",
    issuedOn: c.today,
    validUntil: "",
    note: "",
    preparedBy: me(),
    oneTimeAs: c.deposit > 0 ? "deposit" : "invoice",
    depositPercent: c.deposit > 0 ? String(c.deposit) : "",
    monthlyAs: "own",
    subscription: 0,
    signedCopy: true,
  });
  values.value = {};
  rows.value = [blankRow(locale.value)];
  chosen.value = null;
  offered.value = [];
  worked.value = null;
  workedKeys.value = [];
  const from = typeof route.query.from === "string" ? route.query.from : "";
  const asked = typeof route.query.customer === "string" ? route.query.customer : "";
  if (from) {
    void copyFrom(from);
  } else if (asked && c.customers.some((x) => x.slug === asked)) {
    void choose(asked);
  }
}

// copyFrom fills a new quote in from another: its customer, recipients, title, lines and note, what approving it does
// with what it bills once, and whether it emails the signed copy. What it does with what it bills every month is chosen
// afresh, as for a customer chosen.
async function copyFrom(from: string): Promise<void> {
  try {
    const q = await getQuote(from);
    if (editing.value) {
      return;
    }
    Object.assign(form, {
      customer: q.customer.slug,
      sendTo: [...q.send_to],
      title: q.title,
      note: q.note,
      oneTimeAs: q.one_time_as,
      depositPercent: q.deposit_percent > 0 ? String(q.deposit_percent) : form.depositPercent,
      signedCopy: q.signed_copy,
    });
    rows.value = q.lines.length > 0 ? q.lines.map((l) => rowOf(l, q.currency, locale.value)) : [blankRow(locale.value)];
    void readCustomer(q.customer.slug).then(() => offer(q.customer.slug, true));
  } catch (e) {
    loadError.value = errorMessage(e);
  }
}

// fill puts a quote in the form as it was kept, with the totals it was kept with until the server has worked them out
// again, which also says why there is no tax when there is none.
function fill(q: Quote): void {
  kept.value = q;
  const days = choices.data.value?.days ?? 0;
  Object.assign(form, {
    customer: q.customer.slug,
    sendTo: [...q.send_to],
    title: q.title,
    issuedOn: q.issued_on,
    validUntil: q.valid_until === addDays(q.issued_on, days) ? "" : q.valid_until,
    note: q.note,
    preparedBy: q.prepared_by.id,
    oneTimeAs: q.one_time_as,
    depositPercent: q.deposit_percent > 0 ? String(q.deposit_percent) : "",
    monthlyAs: q.monthly_as,
    subscription: q.subscription?.id ?? 0,
    signedCopy: q.signed_copy,
  });
  values.value = { ...q.fields };
  rows.value = q.lines.length > 0 ? q.lines.map((l) => rowOf(l, q.currency, locale.value)) : [blankRow(locale.value)];
  worked.value = {
    lines: q.lines.map((l) => l.amount),
    subtotal: q.subtotal,
    taxes: q.taxes,
    tax_total: q.tax_total,
    total: q.total,
    monthly: q.monthly_total,
    none: worked.value?.none ?? "",
    by: worked.value?.by ?? "",
    including_tax: worked.value?.including_tax ?? false,
  };
  workedKeys.value = q.lines.length > 0 ? rows.value.map((r) => r.key) : [];
  if (chosen.value?.slug !== q.customer.slug) {
    chosen.value = null;
    offered.value = [];
    void readCustomer(q.customer.slug);
    void offer(q.customer.slug, false);
  }
}

async function readCustomer(slug: string): Promise<Customer | null> {
  customerError.value = "";
  try {
    const c = await getCustomer(slug);
    if (form.customer === slug) {
      chosen.value = c;
    }
    return c;
  } catch (e) {
    if (form.customer === slug) {
      customerError.value = errorMessage(e);
    }
    return null;
  }
}

// choose is a customer chosen: the quote goes where their invoices go, with their contact while the contact takes
// quotes by email, as the portal's Quotes switch says.
async function choose(slug: string): Promise<void> {
  form.customer = slug;
  chosen.value = null;
  offered.value = [];
  if (!slug) {
    customerError.value = "";
    form.sendTo = [];
    Object.assign(form, { monthlyAs: "own", subscription: 0 });
    return;
  }
  const c = await readCustomer(slug);
  if (c && form.customer === slug) {
    form.sendTo = [...c.quotes_to];
    await offer(slug, true);
  }
}

// ---- what approving does
// The customer's subscriptions, as their page lists them, read when they are chosen; pick chooses the first that can take
// the monthly lines, or one of their own when none can. One that cannot be read leaves a subscription of its own to
// choose, and the server says what is wrong with one chosen before.
const offered = ref<Subscription[]>([]);
async function offer(slug: string, pick: boolean): Promise<void> {
  try {
    const page = await getSubscriptions({ customer: slug, limit: 100 });
    if (form.customer !== slug) {
      return;
    }
    offered.value = page.items;
  } catch {
    if (form.customer === slug) {
      offered.value = [];
    }
  }
  if (pick && form.customer === slug) {
    const first = takers.value[0];
    Object.assign(form, first ? { monthlyAs: "add", subscription: first.id } : { monthlyAs: "own", subscription: 0 });
  }
}

// A subscription the monthly lines can be added to, by what each radio says of it: what it bills a month now, and how
// its invoices are paid.
interface Taker {
  id: number;
  name: string;
  monthly: number;
  charges: Charges | null;
}
// Those that can take them: billed every month, in the quote's currency, neither ended nor cancelled; and the one a
// quote kept was added to, when it is no longer among them, so that what was chosen is still shown.
const takers = computed<Taker[]>(() => {
  const out: Taker[] = offered.value.filter(
    (s) =>
      s.status !== "ended" &&
      !s.cancelled &&
      s.every_unit === "months" &&
      s.every_count === 1 &&
      s.currency === currency.value,
  );
  const own = kept.value?.subscription;
  if (own?.name && kept.value?.customer.slug === form.customer && !out.some((s) => s.id === own.id)) {
    out.push(own);
  }
  return out;
});

// The percent typed, as a whole number, or 0 while none can be read; and what the deposit comes to, a share of the
// one-time total rounded half up, as the server works it out.
const percent = computed(() => (/^\d{1,2}$/.test(form.depositPercent.trim()) ? Number(form.depositPercent.trim()) : 0));
const askingDeposit = computed(() => form.oneTimeAs === "deposit");
const depositAmount = computed(() => {
  const total = worked.value?.total ?? 0;
  return askingDeposit.value && percent.value > 0 && total > 0 ? Math.floor((total * percent.value + 50) / 100) : 0;
});
// The switch: on, the deposit is what approving invoices; off, all of it is, or nothing yet when that was chosen.
let otherOnce: OneTimeAs = "invoice";
function askDeposit(on: boolean): void {
  if (on && form.oneTimeAs !== "deposit") {
    otherOnce = form.oneTimeAs;
  }
  form.oneTimeAs = on ? "deposit" : otherOnce;
}
function typePercent(typed: string): void {
  form.depositPercent = typed;
  if (typed.trim() !== "") {
    askDeposit(true);
  }
}
// What the one-time part's radio for the deposit says under it: who approves it, as the contact is called, and what is
// left to invoice once the work is done.
const depositHelp = computed(() => {
  const rest = amount((worked.value?.total ?? 0) - depositAmount.value);
  const who = callName(chosen.value?.contact ?? "");
  return who ? t("quotes.onceDepositHelp", { who, rest }) : t("quotes.onceDepositHelpThey", { rest });
});
// The switch for the signed copy, named after the contact who approves ("Email Ava a signed copy…"), or with no
// contact, "Email them…".
const signedCopyLabel = computed(() => {
  const who = callName(chosen.value?.contact ?? "");
  return who ? t("quotes.signedCopy", { who }) : t("quotes.signedCopyThem");
});
function joinTo(id: number): void {
  Object.assign(form, { monthlyAs: "add", subscription: id });
}
function ownOne(): void {
  Object.assign(form, { monthlyAs: "own", subscription: 0 });
}
// How each subscription's invoices are paid, which joining it leaves as it is.
function takerHelp(s: Taker): string {
  const m = s.charges?.status === "on" ? s.charges.method : null;
  if (!m) {
    return t("quotes.monthlyAddEmailed");
  }
  return t("quotes.monthlyAddAutopay", { method: savedName(m) });
}
// The groups show for the parts the quote bills: the monthly one once it bills something monthly, and the one-time
// one unless it bills nothing else.
const onceShown = computed(() => (worked.value?.total ?? 0) > 0 || (worked.value?.monthly ?? 0) === 0);
const monthlyShown = computed(() => (worked.value?.monthly ?? 0) > 0);

// The customers a quote can be for, with its own among them when they are archived, so that the field says who it is.
const customers = computed(() => {
  const offered = choices.data.value?.customers ?? [];
  const own = kept.value?.customer;
  return own && !offered.some((c) => c.slug === own.slug) ? [own, ...offered] : offered;
});
// Who can prepare it, with whoever prepared a draft among them when they no longer write quotes.
const preparers = computed(() => {
  const offered = choices.data.value?.preparers ?? [];
  const own = kept.value?.prepared_by;
  return own && own.id !== 0 && !offered.some((p) => p.id === own.id) ? [own, ...offered] : offered;
});

// ---- the totals, worked out as the lines are typed
const worked = ref<Worked | null>(null);
// The rows the totals were worked out for, by their keys, in the order they were sent.
const workedKeys = ref<number[]>([]);
// Billing the one-time part with the subscription is offered while there is one: once the lines bill nothing every
// month, it is invoiced at once, as the server keeps it then.
watch(monthlyShown, (shown) => {
  if (!shown && worked.value && form.oneTimeAs === "subscription") {
    form.oneTimeAs = "invoice";
  }
});
// What each line comes to, as last worked out, for a month when it is billed every month. A line with nothing typed on
// it comes to nothing; one that cannot be worked out yet is a dash until it can.
const amounts = computed(() =>
  rows.value.map((r) => {
    const at = workedKeys.value.indexOf(r.key);
    if (at >= 0 && worked.value) {
      return worked.value.lines[at] ?? null;
    }
    return r.kind === "item" && readRow(r, currency.value, locale.value).blank ? 0 : null;
  }),
);

// lineOf is a row as a quote takes it: its line, billed every month or once. A discount comes off what is billed once.
const lineOf = (r: Row): QuoteLine => ({
  ...readRow(r, currency.value, locale.value).line,
  monthly: r.kind === "item" && r.monthly,
});

// What the totals need, and nothing else: the customer, for their rates; the quote date, for the rates on it; and the
// rows complete enough to be worked out. Nothing is asked while the quote date is empty.
const toWorkOut = computed(() => {
  if (!ready.value || !form.issuedOn) {
    return null;
  }
  const a = asked(rows.value, currency.value, locale.value);
  const sent: QuoteForm = {
    customer: form.customer,
    send_to: [],
    title: "",
    issued_on: form.issuedOn,
    valid_until: "",
    note: "",
    prepared_by: 0,
    lines: a.rows.map((i) => lineOf(rows.value[i]!)),
    one_time_as: "invoice",
    deposit_percent: 0,
    monthly_as: "own",
    subscription: 0,
    signed_copy: false,
  };
  return { form: sent, keys: a.rows.map((i) => rows.value[i]!.key) };
});
let soon: ReturnType<typeof setTimeout> | undefined;
let asking: AbortController | null = null;
async function askNow(): Promise<void> {
  const ask = toWorkOut.value;
  if (!ask) {
    return;
  }
  asking?.abort();
  const mine = new AbortController();
  asking = mine;
  try {
    const w = await workOut(ask.form, mine.signal);
    if (asking === mine) {
      worked.value = w;
      workedKeys.value = ask.keys;
      workRefusal.value = null;
    }
  } catch (e) {
    if (asking === mine && !mine.signal.aborted) {
      workRefusal.value = refusalOf(e, ask.keys);
    }
  }
}
watch(
  () => JSON.stringify(toWorkOut.value),
  (_now, before) => {
    clearTimeout(soon);
    // The first ask, once the page has what it needs, goes at once; the rest a moment after typing stops.
    soon = setTimeout(() => void askNow(), before === "null" || before === undefined ? 0 : 300);
  },
);
onBeforeUnmount(() => {
  clearTimeout(soon);
  asking?.abort();
});

// The tax under the one-time subtotal: a line for each rate, or one saying why there is none.
const taxRows = computed(() => {
  const w = worked.value;
  if (!w || w.none === "no_customer" || (w.taxes.length === 0 && !form.customer)) {
    return [{ label: t("invoices.salesTax"), value: "", quiet: t("invoices.fromAddress") }];
  }
  if (w.taxes.length === 0) {
    const where = { country: chosen.value?.country ?? "", region: chosen.value?.region ?? "" };
    const why = words.noTax(w.none, where);
    return why ? [{ label: t("invoices.salesTax"), value: "", quiet: why }] : [];
  }
  return w.taxes.map((x) => ({
    label: words.taxName(x),
    value: x.base === 0 ? "" : money(x.amount, currency.value, locale.value),
    quiet: x.base === 0 ? t("invoices.noTaxable") : "",
  }));
});
const amount = (minor: number): string => money(minor, currency.value, locale.value);

// ---- adding lines
const editor = useTemplateRef<InstanceType<typeof LinesEditor>>("editor");
// A product fills in the empty line at the foot, as a new quote's first is, or else a line of its own.
function addProduct(p: Product): void {
  const row = productRow(p, locale.value);
  const last = rows.value[rows.value.length - 1];
  if (last && readRow(last, currency.value, locale.value).blank) {
    rows.value = [...rows.value.slice(0, -1), row];
  } else {
    rows.value = [...rows.value, row];
  }
}
function addDiscount(): void {
  const row = discountRow(t("invoices.discount"));
  rows.value = [...rows.value, row];
  void editor.value?.focus(row.key, "off");
}
function addBlank(): void {
  const row = blankRow(locale.value);
  rows.value = [...rows.value, row];
  void editor.value?.focus(row.key, "description");
}

// ---- what the server refused
// A refusal names the field it is about, and is said under it until what is in the field changes. A line's field is
// held by the line's key rather than its place, so that the refusal stays with the line when lines move.
interface Refusal {
  field: string;
  key: number;
  part: string;
  message: string;
  seen: string;
}
const saveRefusal = ref<Refusal | null>(null);
const workRefusal = ref<Refusal | null>(null);

// held is what a field holds, as a refusal of it saw it.
function held(field: string): string {
  switch (field) {
    case "customer":
      return form.customer;
    case "send_to":
      return JSON.stringify(form.sendTo);
    case "title":
      return form.title;
    case "issued_on":
      return form.issuedOn;
    case "valid_until":
      return validShown.value;
    case "note":
      return form.note;
    case "prepared_by":
      return String(form.preparedBy);
    case "one_time_as":
    case "deposit_percent":
      return JSON.stringify([form.oneTimeAs, form.depositPercent]);
    case "monthly_as":
    case "subscription":
      return JSON.stringify([form.monthlyAs, form.subscription]);
    case "lines":
      return JSON.stringify(rows.value);
    default:
      return field.startsWith("fields.") ? JSON.stringify(values.value[field.slice(7)] ?? "") : "";
  }
}
function refusalOf(e: unknown, keys: number[]): Refusal {
  const field = refusedField(e);
  const line = /^lines\.(\d+)\.(\w+)$/.exec(field);
  if (line) {
    const key = keys[Number(line[1])] ?? 0;
    const row = rows.value.find((r) => r.key === key);
    return { field: "line", key, part: line[2]!, message: errorMessage(e), seen: JSON.stringify(row ?? null) };
  }
  return { field, key: 0, part: "", message: errorMessage(e), seen: held(field) };
}
function standing(r: Refusal | null): Refusal | null {
  if (!r) {
    return null;
  }
  if (r.field === "line") {
    const row = rows.value.find((x) => x.key === r.key);
    return row && JSON.stringify(row) === r.seen ? r : null;
  }
  return held(r.field) === r.seen ? r : null;
}
const refusals = computed(() =>
  [standing(saveRefusal.value), standing(workRefusal.value)].filter((r): r is Refusal => r !== null),
);
const fieldError = (field: string): string => refusals.value.find((r) => r.field === field)?.message ?? "";
const lineError = (key: number, part: string): string =>
  refusals.value.find((r) => r.field === "line" && r.key === key && r.part === part)?.message ?? "";
const FIELDS = new Set([
  "customer",
  "send_to",
  "title",
  "issued_on",
  "valid_until",
  "note",
  "prepared_by",
  "one_time_as",
  "deposit_percent",
  "monthly_as",
  "subscription",
  "lines",
  "line",
]);
// A refusal of a custom field is said under it, as the others are.
const placed = (field: string): boolean =>
  FIELDS.has(field) || ownFields.value.some((f) => field === `fields.${f.var}`);
const fieldsError = computed(() => refusals.value.find((r) => r.field.startsWith("fields.")));
const formError = computed(() => {
  const r = standing(saveRefusal.value);
  return r && !placed(r.field) ? r.message : "";
});
const workError = computed(() => {
  const r = standing(workRefusal.value);
  return r && !placed(r.field) ? r.message : "";
});

// ---- saving
const busy = ref(false);
// save keeps the quote as it is. A number that cannot be read is said under it already, and the save waits until it
// is changed. The quote as kept is put back in the form when nothing was typed while it was being kept, before a new
// one's address becomes the draft's, so that the form stays as it is while the address changes.
// formOut is the editor as a quote takes it, every field.
const formOut = (): QuoteForm => ({
  customer: form.customer,
  send_to: form.sendTo,
  title: form.title,
  issued_on: form.issuedOn,
  valid_until: validShown.value,
  note: form.note,
  prepared_by: form.preparedBy,
  lines: rows.value.map(lineOf),
  one_time_as: form.oneTimeAs,
  deposit_percent: askingDeposit.value ? percent.value || Number(form.depositPercent) || 0 : 0,
  monthly_as: form.monthlyAs,
  subscription: form.monthlyAs === "add" ? form.subscription : 0,
  signed_copy: form.signedCopy,
  // Every field, an empty one as nothing, which empties it.
  fields: Object.fromEntries(
    ownFields.value.map((f) => [f.var, values.value[f.var] ?? (f.kind === "several_of" ? [] : "")]),
  ),
});
// unread is whether a number on a line cannot be read, which is said under it already.
const unread = (): boolean => rows.value.some((r) => readRow(r, currency.value, locale.value).unread.length > 0);

async function save(): Promise<boolean> {
  if (busy.value || !ready.value || unread()) {
    return false;
  }
  busy.value = true;
  saveRefusal.value = null;
  const keys = rows.value.map((r) => r.key);
  const out = formOut();
  const asSent = JSON.stringify([form, rows.value, values.value]);
  try {
    const q = editing.value ? await saveQuote(number.value, out) : await createQuote(out);
    toasts.success(t("quotes.saved"));
    if (JSON.stringify([form, rows.value, values.value]) === asSent) {
      fill(q);
    } else {
      kept.value = q;
    }
    if (!editing.value) {
      recent.note(`quote:${q.number}`);
      justMade = q.number;
      await become({
        name: "admin-quote-edit",
        params: { number: q.number },
        query: previewing.value ? { view: "preview" } : {},
      });
    }
    return true;
  } catch (e) {
    saveRefusal.value = refusalOf(e, keys);
    return false;
  } finally {
    busy.value = false;
  }
}

// ---- sending
// The window opens on the email the template writes for the quote as the editor has it: what it is for, and where it
// goes. Once sent, the quote's page takes the editor's place.
const sending = ref(false);
async function startSending(): Promise<void> {
  if (busy.value || !ready.value || unread() || (!editing.value && !(await save()))) {
    return;
  }
  sending.value = true;
}
async function outgoing(): Promise<QuoteEmail> {
  const e = await getOutgoing(number.value, form.title);
  return form.sendTo.length > 0 ? { ...e, to: [...form.sendTo] } : e;
}
function sent(q: Quote): void {
  toasts.success(t("quotes.sending.sent", { number: q.number, to: q.send_to.join(", ") }));
  void router.push({ name: "admin-quote", params: { number: q.number } });
}

// ---- deleting
// A draft deleted goes back to the list once its window has closed: a window taken away while it closes is left half
// closed, the page under it held still.
const confirming = ref(false);
let deleted = false;
const deleting = useAction(async () => {
  await deleteQuote(number.value);
  deleted = true;
  toasts.success(t("quotes.deleted", { number: number.value }));
  confirming.value = false;
});
function confirmClosed(): void {
  if (deleted) {
    void router.push({ name: "admin-quotes" });
  }
}

// ---- what the page says of itself
const heading = computed(() => (editing.value ? number.value : t("quotes.new")));
usePageTitle(heading);
usePageCrumb(() => number.value);

const views = computed(() => {
  const keep = { ...route.query };
  delete keep.view;
  return [
    { id: false, label: t("quotes.edit"), query: keep },
    { id: true, label: t("quotes.preview"), query: { ...keep, view: "preview" } },
  ];
});

// The sheet, as Preview shows it: the quote as it stands, given the number it takes when it is saved, its lines as the
// server last worked them out.
const sheet = computed<SheetQuote | null>(() => {
  const w = worked.value;
  const ch = choices.data.value;
  if (!w || !ch) {
    return null;
  }
  const lines = workedKeys.value.flatMap((key, i) => {
    const r = rows.value.find((x) => x.key === key);
    return r ? [{ ...lineOf(r), amount: w.lines[i] ?? 0 }] : [];
  });
  return {
    number: editing.value ? number.value : ch.next_number,
    status: kept.value?.status ?? "draft",
    issued_on: form.issuedOn,
    valid_until: validShown.value,
    title: form.title,
    note: form.note,
    currency: currency.value,
    lines,
    taxes: w.taxes,
    subtotal: w.subtotal,
    total: w.total,
    monthly_total: w.monthly,
    deposit_percent: depositAmount.value > 0 ? percent.value : 0,
    deposit: depositAmount.value,
    one_time_as: form.oneTimeAs,
  };
});
// Why Preview has no quote to show though a customer is chosen: they could not be read, or what it comes to could not be
// worked out. The form says so beside what it is about, which Preview hides.
const previewError = computed(
  () => customerError.value || (worked.value ? "" : (standing(workRefusal.value)?.message ?? "")),
);
// The fields the preview prints, as the quote sent now would keep them.
const sheetFields = computed(() =>
  draftFields(customFields.data.value ?? [], "quote", values.value, chosen.value?.fields ?? {}),
);

// What sending will say, as the drawing's checks say it: where it goes, its language and currency, what it comes to,
// and the last day it can be approved.
const checks = computed(() => {
  const c = chosen.value;
  const w = worked.value;
  if (!c || !w) {
    return [];
  }
  const named = te(`currencies.${currency.value}`) ? t(`currencies.${currency.value}`, 2) : currency.value;
  return [
    ...(form.sendTo.length > 0 ? [t("quotes.readyTo", { to: form.sendTo.join(", ") })] : []),
    t("invoices.readyLanguage", { language: customerWords.language(c.language), currency: named, name: c.name }),
    w.monthly > 0
      ? t("quotes.readyAmounts", { once: amount(w.total), monthly: amount(w.monthly) })
      : t("quotes.readyOnce", { once: amount(w.total) }),
    ...(depositAmount.value > 0
      ? [t("quotes.readyDeposit", { percent: percent.value, amount: amount(depositAmount.value) })]
      : []),
    ...(validShown.value ? [t("quotes.readyValid", { date: longDay(validShown.value) })] : []),
  ];
});

// ---- reading what the page needs
// This runs as the page is set up, so it comes after everything it touches.
// The quote just made is in the form already: its address changing to the draft's reads nothing.
let justMade = "";
watch(
  number,
  async (now) => {
    if (now !== "" && now === justMade) {
      justMade = "";
      return;
    }
    kept.value = null;
    worked.value = null;
    loadError.value = "";
    saveRefusal.value = null;
    workRefusal.value = null;
    await Promise.all([
      choices.data.value ? undefined : choices.load(),
      customFields.data.value ? undefined : customFields.load(),
    ]);
    if (number.value !== now) {
      return;
    }
    if (now === "") {
      if (choices.data.value) {
        startNew();
      }
      return;
    }
    try {
      const q = await getQuote(now);
      if (number.value !== now) {
        return;
      }
      if (q.status !== "draft" && q.status !== "pending") {
        await router.replace({ name: "admin-quote", params: { number: q.number } });
        return;
      }
      recent.note(`quote:${q.number}`);
      fill(q);
    } catch (e) {
      // What became of one whose address has been left is not said of the one here now.
      if (number.value !== now) {
        return;
      }
      if (!isRefusal(e, "not_found")) {
        loadError.value = errorMessage(e);
        return;
      }
      // A quote nobody has is the not-found page, at the address asked for.
      await router.replace({
        name: "admin-not-found",
        params: { pathMatch: route.path.slice(1).split("/") },
        query: route.query,
        hash: route.hash,
      });
    }
  },
  { immediate: true },
);
</script>

<template>
  <PageHead :title="heading">
    <template #title>
      <span>{{ heading }}</span>
      <StatusBadge v-if="kept" :status="quoteWords.stamp(kept.status)">{{
        quoteWords.status(kept.status)
      }}</StatusBadge>
    </template>
    <template #sub>
      <template v-if="kept">
        <I18nT v-if="kept.title" keypath="quotes.draftSub" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: kept.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ kept.customer.name }}</RouterLink
            >
          </template>
          <template #title>{{ kept.title }}</template>
        </I18nT>
        <RouterLink
          v-else
          :to="{ name: 'admin-customer', params: { slug: kept.customer.slug } }"
          class="fw-semibold link-body-emphasis"
          >{{ kept.customer.name }}</RouterLink
        >
      </template>
      <template v-else-if="!editing && choices.data.value">{{
        t("quotes.newSub", { number: choices.data.value.next_number })
      }}</template>
    </template>
    <template #actions>
      <button
        v-if="kept?.status !== 'pending'"
        type="button"
        class="btn btn-outline-secondary"
        :disabled="!ready || busy"
        @click="save()"
      >
        {{ t("quotes.saveDraft") }}
      </button>
      <button
        v-if="canSend"
        type="button"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="!ready || busy"
        @click="startSending()"
      >
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("quotes.send") }}
      </button>
      <div v-if="editing" class="dropdown">
        <button
          type="button"
          class="btn btn-outline-secondary"
          data-bs-toggle="dropdown"
          aria-expanded="false"
          :title="t('quotes.more')"
          :aria-label="t('quotes.more')"
          :disabled="!ready"
        >
          <i class="bi bi-three-dots" aria-hidden="true"></i>
        </button>
        <ul class="dropdown-menu dropdown-menu-end">
          <li>
            <a
              :href="quotePDF(number)"
              class="dropdown-item d-flex align-items-center gap-2"
              target="_blank"
              rel="noopener"
            >
              <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("quotes.pdf") }}
            </a>
          </li>
          <li>
            <RouterLink
              :to="{ name: 'admin-quote-new', query: { from: number } }"
              class="dropdown-item d-flex align-items-center gap-2"
            >
              <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
            </RouterLink>
          </li>
          <template v-if="kept?.status === 'draft'">
            <li><hr class="dropdown-divider" /></li>
            <li>
              <button
                type="button"
                class="dropdown-item d-flex align-items-center gap-2 text-danger"
                @click="confirming = true"
              >
                <i class="bi bi-trash" aria-hidden="true"></i>{{ t("quotes.deleteDraft") }}
              </button>
            </li>
          </template>
        </ul>
      </div>
    </template>
  </PageHead>
  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('quotes.views')">
      <RouterLink
        v-for="view in views"
        :key="view.label"
        :to="{ query: view.query }"
        replace
        class="nav-link"
        :class="{ active: view.id === previewing }"
        :aria-current="view.id === previewing ? 'page' : undefined"
      >
        {{ view.label }}
      </RouterLink>
    </nav>
  </div>
  <div v-if="loadError || choices.error.value || customFields.error.value" class="alert alert-danger" role="alert">
    {{ loadError || choices.error.value || customFields.error.value }}
  </div>
  <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>

  <template v-if="ready && choices.data.value">
    <form :class="{ 'd-none': previewing }" novalidate @submit.prevent="save()">
      <div class="d-grid gap-4">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.customerAndDates") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="row g-3">
              <div class="col-md-6 col-xl-4">
                <label class="form-label" :for="ids.customer">
                  {{ t("quotes.customerLabel") }} <span class="text-danger" aria-hidden="true">*</span>
                </label>
                <select
                  :id="ids.customer"
                  :value="form.customer"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('customer') || customerError }"
                  :disabled="kept?.status === 'pending'"
                  required
                  @change="choose(($event.target as HTMLSelectElement).value)"
                >
                  <option value="">{{ t("quotes.chooseCustomer") }}</option>
                  <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
                </select>
                <div v-if="fieldError('customer') || customerError" class="invalid-feedback">
                  {{ fieldError("customer") || customerError }}
                </div>
              </div>
              <div class="col-md-6 col-xl-4">
                <label class="form-label" :for="ids.sendTo">{{ t("quotes.sendTo") }}</label>
                <RecipientsField
                  :id="ids.sendTo"
                  v-model="form.sendTo"
                  :label="t('quotes.sendTo')"
                  :placeholder="form.customer ? t('quotes.sendToAdd') : t('quotes.sendToWaits')"
                  :invalid="fieldError('send_to') !== ''"
                />
                <div v-if="fieldError('send_to')" class="invalid-feedback d-block">{{ fieldError("send_to") }}</div>
              </div>
              <div class="col-md-12 col-xl-4">
                <label class="form-label" :for="ids.title">{{ t("quotes.titleLabel") }}</label>
                <input
                  :id="ids.title"
                  v-model="form.title"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('title') }"
                  :placeholder="t('quotes.titlePlaceholder')"
                  autocomplete="off"
                />
                <div v-if="fieldError('title')" class="invalid-feedback">{{ fieldError("title") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.issued">{{ t("quotes.quoteDate") }}</label>
                <input
                  :id="ids.issued"
                  v-model="form.issuedOn"
                  type="date"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('issued_on') }"
                  required
                />
                <div v-if="fieldError('issued_on')" class="invalid-feedback">{{ fieldError("issued_on") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.valid">{{ t("quotes.validUntil") }}</label>
                <input
                  :id="ids.valid"
                  :value="validShown"
                  type="date"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('valid_until') }"
                  @input="typeValid(($event.target as HTMLInputElement).value)"
                />
                <div v-if="fieldError('valid_until')" class="invalid-feedback">{{ fieldError("valid_until") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.number">{{ t("quotes.number") }}</label>
                <input
                  :id="ids.number"
                  :value="editing ? number : choices.data.value.next_number"
                  class="form-control bg-body-tertiary"
                  readonly
                  :aria-describedby="editing ? undefined : ids.numberHelp"
                />
                <div v-if="!editing" :id="ids.numberHelp" class="form-text">{{ t("quotes.numberHelp") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.preparer">{{ t("quotes.preparedBy") }}</label>
                <select
                  :id="ids.preparer"
                  v-model="form.preparedBy"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('prepared_by') }"
                >
                  <option v-if="form.preparedBy === 0" :value="0"></option>
                  <option v-for="p in preparers" :key="p.id" :value="p.id">{{ p.name }}</option>
                </select>
                <div v-if="fieldError('prepared_by')" class="invalid-feedback">{{ fieldError("prepared_by") }}</div>
              </div>
              <CustomFieldInputs
                v-model="values"
                :fields="ownFields"
                :theirs="chosen?.fields ?? {}"
                :error="fieldsError"
                :help="fieldHelp"
                col="col-md-6 col-xl-4"
              />
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.lines") }}</h2>
              <p class="bc-sub">{{ t("quotes.linesSub") }}</p>
            </div>
          </div>
          <LinesEditor
            ref="editor"
            v-model:rows="rows"
            :amounts="amounts"
            :currency="currency"
            :error-of="lineError"
            billed
          />
          <div class="d-flex flex-wrap align-items-start gap-3 border-top bc-admin-strip">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <AddLineMenu :currency="currency" @product="addProduct" @discount="addDiscount" @blank="addBlank" />
              <button type="button" class="btn btn-sm btn-link" @click="addDiscount">
                {{ t("invoices.addDiscount") }}
              </button>
            </div>
            <div class="ms-auto bc-admin-totals">
              <div v-if="form.customer" class="bc-row-line">
                <span class="text-body-secondary">{{ t("quotes.onceSubtotal") }}</span>
                <span class="text-end"
                  ><span class="bc-money">{{ amount(worked?.subtotal ?? 0) }}</span></span
                >
              </div>
              <div v-for="(x, i) in taxRows" :key="i" class="bc-row-line">
                <span class="text-body-secondary">{{ x.label }}</span>
                <span class="text-end">
                  <span v-if="x.value" class="bc-money">{{ x.value }}</span>
                  <span v-else class="text-body-secondary">{{ x.quiet }}</span>
                </span>
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary"
                  ><b class="text-body">{{ t("quotes.onceTotal") }}</b></span
                >
                <span class="text-end"
                  ><b class="bc-money">{{ amount(worked?.total ?? 0) }}</b></span
                >
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("quotes.thenMonthly") }}</span>
                <span class="text-end"
                  ><span class="bc-money">{{ amount(worked?.monthly ?? 0) }}</span></span
                >
              </div>
              <div v-if="depositAmount > 0" class="bc-row-line">
                <span class="text-body-secondary">{{ t("quotes.depositRow", { percent }) }}</span>
                <span class="text-end"
                  ><span class="bc-money">{{ amount(depositAmount) }}</span></span
                >
              </div>
              <p v-if="fieldError('lines')" class="small text-danger mb-0 mt-2" role="alert">
                {{ fieldError("lines") }}
              </p>
              <p v-else-if="workError" class="small text-danger mb-0 mt-2" role="alert">{{ workError }}</p>
            </div>
          </div>
        </div>

        <div class="row g-4">
          <div class="col-lg-7 d-grid gap-4 align-content-start">
            <div class="card" data-test="approving">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("quotes.approveTitle") }}</h2>
                  <p v-if="form.customer" class="bc-sub">{{ t("quotes.approveSub") }}</p>
                </div>
              </div>
              <div class="card-body">
                <p v-if="!form.customer" class="small text-body-secondary mb-0">{{ t("quotes.approveFirst") }}</p>
                <template v-else>
                  <template v-if="onceShown">
                    <div :id="ids.once" class="bc-label mb-2">
                      {{ t("quotes.onceGroup", { amount: amount(worked?.total ?? 0) }) }}
                    </div>
                    <div role="radiogroup" :aria-labelledby="ids.once">
                      <div v-if="askingDeposit" class="form-check">
                        <input
                          :id="`${ids.once}-deposit`"
                          v-model="form.oneTimeAs"
                          class="form-check-input"
                          type="radio"
                          :name="ids.once"
                          value="deposit"
                        />
                        <label class="form-check-label" :for="`${ids.once}-deposit`">{{
                          depositAmount > 0
                            ? t("quotes.onceDeposit", { amount: amount(depositAmount) })
                            : t("quotes.onceDepositBare")
                        }}</label>
                        <div class="form-text mt-0">{{ depositHelp }}</div>
                      </div>
                      <div class="form-check">
                        <input
                          :id="`${ids.once}-invoice`"
                          v-model="form.oneTimeAs"
                          class="form-check-input"
                          type="radio"
                          :name="ids.once"
                          value="invoice"
                        />
                        <label class="form-check-label" :for="`${ids.once}-invoice`">{{
                          t("quotes.onceAll", { amount: amount(worked?.total ?? 0) })
                        }}</label>
                      </div>
                      <div class="form-check">
                        <input
                          :id="`${ids.once}-later`"
                          v-model="form.oneTimeAs"
                          class="form-check-input"
                          type="radio"
                          :name="ids.once"
                          value="later"
                        />
                        <label class="form-check-label" :for="`${ids.once}-later`">{{ t("quotes.onceLater") }}</label>
                      </div>
                      <div v-if="monthlyShown" class="form-check">
                        <input
                          :id="`${ids.once}-subscription`"
                          v-model="form.oneTimeAs"
                          class="form-check-input"
                          type="radio"
                          :name="ids.once"
                          value="subscription"
                        />
                        <label class="form-check-label" :for="`${ids.once}-subscription`">{{
                          form.monthlyAs === "add" ? t("quotes.onceNext") : t("quotes.onceFirst")
                        }}</label>
                      </div>
                    </div>
                    <p v-if="fieldError('one_time_as')" class="small text-danger mb-0 mt-1" role="alert">
                      {{ fieldError("one_time_as") }}
                    </p>
                  </template>
                  <template v-if="monthlyShown">
                    <div :id="ids.monthly" class="bc-label mb-2" :class="{ 'mt-3': onceShown }">
                      {{ t("quotes.monthlyGroup", { amount: amount(worked?.monthly ?? 0) }) }}
                    </div>
                    <div role="radiogroup" :aria-labelledby="ids.monthly">
                      <div v-for="s in takers" :key="s.id" class="form-check">
                        <input
                          :id="`${ids.monthly}-${s.id}`"
                          class="form-check-input"
                          type="radio"
                          :name="ids.monthly"
                          :checked="form.monthlyAs === 'add' && form.subscription === s.id"
                          @change="joinTo(s.id)"
                        />
                        <label class="form-check-label" :for="`${ids.monthly}-${s.id}`">{{
                          t("quotes.monthlyAdd", { name: s.name, amount: amount(s.monthly + (worked?.monthly ?? 0)) })
                        }}</label>
                        <div class="form-text mt-0">{{ takerHelp(s) }}</div>
                      </div>
                      <div class="form-check">
                        <input
                          :id="`${ids.monthly}-own`"
                          class="form-check-input"
                          type="radio"
                          :name="ids.monthly"
                          :checked="form.monthlyAs === 'own'"
                          @change="ownOne"
                        />
                        <label class="form-check-label" :for="`${ids.monthly}-own`">{{ t("quotes.monthlyOwn") }}</label>
                      </div>
                    </div>
                    <p
                      v-if="fieldError('monthly_as') || fieldError('subscription')"
                      class="small text-danger mb-0 mt-1"
                      role="alert"
                    >
                      {{ fieldError("monthly_as") || fieldError("subscription") }}
                    </p>
                  </template>
                  <hr v-if="onceShown || monthlyShown" class="my-3" />
                  <div class="form-check form-switch" data-test="signed-copy">
                    <input
                      :id="ids.signedCopy"
                      v-model="form.signedCopy"
                      class="form-check-input"
                      type="checkbox"
                      role="switch"
                    />
                    <label class="form-check-label" :for="ids.signedCopy">{{ signedCopyLabel }}</label>
                  </div>
                </template>
              </div>
            </div>
            <div class="card">
              <div class="card-body">
                <label class="form-label" :for="ids.note">
                  {{ t("quotes.note") }}
                  <span class="text-body-secondary fw-normal">{{ t("quotes.optional") }}</span>
                </label>
                <textarea
                  :id="ids.note"
                  v-model="form.note"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('note') }"
                  rows="3"
                  :placeholder="t('quotes.notePlaceholder')"
                ></textarea>
                <div v-if="fieldError('note')" class="invalid-feedback">{{ fieldError("note") }}</div>
              </div>
            </div>
          </div>
          <div class="col-lg-5 d-grid gap-4 align-content-start">
            <div class="card" data-test="deposit">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("quotes.depositTitle") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <div class="form-check form-switch">
                  <input
                    :id="ids.asking"
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                    :checked="askingDeposit"
                    @change="askDeposit(($event.target as HTMLInputElement).checked)"
                  />
                  <label class="form-check-label" :for="ids.asking">{{ t("quotes.depositAsk") }}</label>
                </div>
                <div class="row g-2 align-items-center mt-2">
                  <div class="col-5">
                    <div class="input-group">
                      <input
                        :id="ids.percent"
                        class="form-control text-end"
                        :class="{ 'is-invalid': fieldError('deposit_percent') }"
                        type="text"
                        inputmode="numeric"
                        :value="form.depositPercent"
                        :placeholder="t('quotes.depositPlaceholder')"
                        :aria-label="t('quotes.depositPercent')"
                        @input="typePercent(($event.target as HTMLInputElement).value)"
                      />
                      <span class="input-group-text">%</span>
                    </div>
                  </div>
                  <div class="col-7 small text-body-secondary">
                    <I18nT v-if="depositAmount > 0" keypath="quotes.depositOf" scope="global">
                      <template #amount
                        ><b class="bc-money text-body">{{ amount(depositAmount) }}</b></template
                      >
                      <template #total>{{ amount(worked?.total ?? 0) }}</template>
                    </I18nT>
                    <template v-else>{{ t("quotes.depositOfTotal") }}</template>
                  </div>
                </div>
                <div v-if="fieldError('deposit_percent')" class="invalid-feedback d-block">
                  {{ fieldError("deposit_percent") }}
                </div>
                <p class="small text-body-secondary mt-2 mb-0">{{ t("quotes.depositAbout") }}</p>
              </div>
            </div>
            <div class="card" data-test="answering">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("quotes.answeringTitle") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <p class="small mb-2">
                  {{
                    validShown
                      ? t("quotes.answeringHow", { date: longDay(validShown) })
                      : t("quotes.answeringHowAlways")
                  }}
                </p>
                <I18nT keypath="quotes.answeringTerms" tag="p" class="small text-body-secondary mb-0" scope="global">
                  <template #link>
                    <RouterLink :to="{ name: 'admin-settings-invoicing' }">{{
                      t("quotes.answeringTermsLink")
                    }}</RouterLink>
                  </template>
                </I18nT>
              </div>
            </div>
          </div>
        </div>
      </div>
    </form>

    <div v-if="previewing" class="row g-4">
      <div class="col-xl-8">
        <div class="bc-preview-pane p-2 p-md-3">
          <QuoteSheet
            v-if="sheet && chosen"
            :quote="sheet"
            :business="choices.data.value.business"
            :customer="chosen"
            :show-rates="choices.data.value.show_rates"
            :fields="sheetFields.own"
            :customer-fields="sheetFields.customer"
          />
          <p v-else-if="!form.customer" class="text-body-secondary text-center my-5">
            {{ t("quotes.previewWaits") }}
          </p>
          <div v-else-if="previewError" class="alert alert-danger mb-0" role="alert">{{ previewError }}</div>
        </div>
      </div>
      <div v-if="chosen && checks.length > 0" class="col-xl-4 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.ready") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="list-unstyled d-grid gap-2 small" :class="canSend ? 'mb-3' : 'mb-0'">
              <li v-for="c in checks" :key="c" class="d-flex gap-2">
                <i class="bi bi-check2 flex-none mt-1 text-success" aria-hidden="true"></i><span>{{ c }}</span>
              </li>
            </ul>
            <div v-if="canSend" class="d-grid">
              <button
                type="button"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
                :disabled="!ready || busy"
                @click="startSending()"
              >
                <i class="bi bi-send" aria-hidden="true"></i>{{ t("quotes.send") }}
              </button>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.whatTheySee") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <p class="small text-body-secondary mb-0">
              {{
                t(depositAmount > 0 ? "quotes.whatTheySeeDeposit" : "quotes.whatTheySeeBody", {
                  contact: chosen.contact || chosen.name,
                })
              }}
            </p>
          </div>
        </div>
      </div>
    </div>
  </template>

  <QuoteSendModal
    v-if="canSend && editing"
    v-model:open="sending"
    :number="number"
    :who="callName(chosen?.contact ?? '')"
    :load="outgoing"
    :send="(email) => sendQuote(number, { ...email, quote: formOut() })"
    @sent="sent"
  />
  <BaseModal
    v-model:open="confirming"
    :title="t('quotes.deleteTitle', { number })"
    @submit="deleting.run()"
    @closed="confirmClosed"
  >
    <p class="mb-0">{{ t("quotes.deleteBody") }}</p>
    <div v-if="deleting.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ deleting.error.value }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("quotes.keep") }}</button>
      <button type="submit" class="btn btn-danger" :disabled="deleting.busy.value">
        {{ t("quotes.deleteDraft") }}
      </button>
    </template>
  </BaseModal>
</template>
