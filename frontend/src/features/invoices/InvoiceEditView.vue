<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, toRefs, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useHandOn } from "@/composables/useHandOn";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { getCustomFields } from "@/features/custom-fields/api";
import { getCustomer, type Customer } from "@/features/customers/api";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import {
  addDraftTime,
  createDraft,
  deleteDraft,
  getChoices,
  getDraft,
  getDraftEmail,
  saveDraft,
  scheduleDraft,
  sendDraft,
  unscheduleDraft,
  workOut,
  type Draft,
  type Email,
  type Outgoing,
  type InvoiceForm,
  type Later,
  type Line,
  type Sent,
  type Worked,
} from "@/features/invoices/api";
import AddLineMenu from "@/features/invoices/components/AddLineMenu.vue";
import HowTheyPay from "@/features/invoices/components/HowTheyPay.vue";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import LinesEditor from "@/features/invoices/components/LinesEditor.vue";
import SendModal from "@/features/invoices/components/SendModal.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { useLateFeeWords } from "@/features/invoices/composables/useLateFeeWords";
import { getAutopay, type StaffAutopay } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { wayOf } from "@/features/portal-pay/saved";
import { asked, blankRow, discountRow, productRow, readRow, rowOf, type Row } from "@/features/invoices/lines";
import { draftFields, type SheetInvoice } from "@/features/invoices/sheet";
import type { Product } from "@/features/products/api";
import { getCustomerProjects, type TimeChosen } from "@/features/projects/api";
import InvoiceTimeModal from "@/features/projects/components/InvoiceTimeModal.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import type { FieldValues } from "@/utils/customFields";
import { addDays, calendarDay, longDay, wallTime } from "@/utils/dates";
import { money } from "@/utils/money";
import { keepTyped } from "@/utils/typed";
import { either, every, wayNames } from "@/utils/ways";
import { upperFirst } from "@/utils/words";
import { sentences } from "@/utils/lists";

// Writing an invoice, at /invoices/new, or finishing a draft, at /invoices/drafts/{id}: who it is to and what it is
// for, its lines, and its notes, with the totals worked out by the server as the lines are typed, so that what the
// page shows is what will be kept, to the cent. Preview shows it as the customer will read it, given the number it
// takes when it is sent. Save draft keeps it as it is; a draft kept can be deleted, from More. A draft has no number,
// so deleting one skips none.
//
// Choosing the customer fills in where the invoice goes, their terms and their currency, which the lines are priced
// in. The due day follows the issue day and the terms until a day is typed in it, and the terms printed at the foot
// are written from the terms until they are changed for this invoice; choosing other terms makes the due day follow
// them again. /invoices/new?customer={slug}, as a customer's page leads here, starts with that customer chosen.
//
// What the totals need (the customer, the issue day and the lines complete enough to be worked out) is sent a moment
// after it changes; a problem with the rest, such as an address that is not one, waits for Save rather than stopping
// the totals. What the server refuses is said under the field it names until that field is changed.
//
// Send, for a role that may send invoices, keeps the draft first, as Save draft does, so that what is sent is what the
// page shows, and then opens the send window; once sent, the invoice has its number and its own page, which the editor
// moves on to. Beside a kept draft's preview are the email sending sends, as the customer's template writes it for the
// draft as last kept, with the amount and the due day under its message as the email has them, and what sending will
// do. What they say of paying follows Settings › Payments, the invoice's currency, whether the customer's fees are waived
// and what the invoice turns off: the email's button pays the invoice by the ways it can be paid online, which the words
// under the button name, and the checks say those payments are on ("Card and bank account payments on"); while it cannot
// be paid online, the button only opens it, and the checks say nothing of paying, or, with every way online turned off
// for it, that it is paid by check or bank transfer.
//
// How they can pay, beside the notes while anything is paid online in the invoice's currency, turns ways to pay off for
// this invoice alone, and part payments while Settings › Payments lets customers pay one: a new invoice is paid as
// Settings has it. One way has to stay on. The preview says the ways left, as the invoice sent will.
//
// Time from a project, in Add a line's menu for the roles that invoice time, keeps the draft first, as Send does, then
// opens the window a project's page invoices its time in, offering the customer's projects by the hour with time on no
// invoice, priced in the draft's currency: the project the draft bills already, if it bills one, since a draft bills
// one project's work. The time chosen goes under the lines. A draft billing a project's time says so in From project
// time, under the notes, with the hours, the rate and who logged them, and each line billing it has a chip of its hours
// from the project; a draft of a fixed price's milestone names the project too.
//
// The business's own fields on invoices, as Settings › Custom fields sets them, end Bill to as the drawing's PO number
// does, every one, in their order: one required of the invoice, always or while the chosen customer's yes-or-no field
// says yes, is marked so, and sending refuses it empty, naming it. Preview prints them as the invoice sent would, with
// the customer's own that a customer is shown under Bill to.
//
// Autopay, beside the notes, names the card or bank account the chosen customer's autopay charges, and what it pays,
// with a tick that has autopay charge this invoice too once it is sent, on the day it charges theirs, only as the
// customer agreed; or says why it cannot: they do not pay by autopay, it is paused waiting for another method, or the
// invoice does not take what it charges. A draft a subscription made that charges itself says autopay charges it, with
// no tick. The checks beside Preview say whether autopay charges it, as the drawing's "Not charged by autopay".
//
// Reminders, beside the notes, leaves this invoice out of the reminders Settings › Late fees sends, or keeps it in them;
// the invoice keeps the choice once sent. A customer left out of reminders, on their page, leaves out every invoice of
// theirs, so the switch is shown off and cannot be changed while they are, and says so; what the invoice was set to is
// kept, for if they are put back. While Settings › Late fees adds late fees, the card has Add late fees if it goes
// overdue too, which leaves this invoice out of them, or keeps it under the rule, as reminders are; a customer left out
// of late fees leaves out every invoice of theirs in the same way. An invoice sent under the rule states it in its
// terms, which the terms box shows while they are written from the terms, in the words the invoice prints, so that what
// the box shows is what it prints.
//
// The send window also sends a draft later. A draft scheduled to be sent is badged so, says over its form when it
// goes, to whom, and who scheduled it, and is kept as it is until it goes: its form is shown but cannot be changed,
// Save draft and More are put away, and Cancel the send makes it a draft that can be changed again. Send opens the
// window, to send it now or schedule it again, without keeping the draft first, since nothing in it can have changed.
// A send that could not be made says why over the form, which can be changed again, until it is dismissed or the
// draft is sent.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const toasts = usePageToasts(() => chosen.value?.name);
const whyNot = useWhyNot();
const session = useAdminSessionStore();
const words = useInvoiceWords();
const feeWords = useLateFeeWords();
const customerWords = useCustomerWords();
// A draft read or first kept is among what the search box lists as opened lately.
const recent = useOpened();
const ids = {
  customer: useId(),
  sendTo: useId(),
  title: useId(),
  issued: useId(),
  terms: useId(),
  due: useId(),
  number: useId(),
  numberHelp: useId(),
  note: useId(),
  termsText: useId(),
  termsTextHelp: useId(),
  reminders: useId(),
  remindersHelp: useId(),
  lateFees: useId(),
  autopay: useId(),
  autopayHelp: useId(),
};

// id is the draft's, and 0 for a new invoice until it is first saved, which gives it the draft's, and the page the
// draft's address.
const id = ref(route.name === "admin-invoice-draft" ? Number(route.params.id) : 0);
const editing = computed(() => id.value > 0);
// In Preview the form is hidden rather than taken away, so that Save draft still reads its rows. It is hidden with
// d-none, as the fieldset its fields are laid out in (which keeps a scheduled draft's from being changed) is shown with
// d-grid, which is !important.
const previewing = computed(() => route.query.view === "preview");

const choices = useLoad(() => getChoices());
// The custom fields, read once, as the choices are: those on invoices are asked for, and the customer's are printed by
// the preview.
const customFields = useLoad(() => getCustomFields());
const ownFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "invoice"));
// What the draft holds in them, by variable.
const values = ref<FieldValues>({});
const fieldHelp = computed(() => Object.fromEntries(ownFields.value.map((f) => [f.var, t("customFields.help")])));
// The draft as it was last kept, which the head says; null for a new invoice, and while it is read.
const draft = ref<Draft | null>(null);
const loadError = ref("");
const ready = computed(
  () => choices.data.value !== null && customFields.data.value !== null && (!editing.value || draft.value !== null),
);

const form = reactive({
  customer: "",
  sendTo: [] as string[],
  title: "",
  issuedOn: "",
  termsDays: 0,
  // A due day typed, or "" while it follows the issue day and the terms.
  dueOn: "",
  note: "",
  // The terms as changed for this invoice, or "" while they are written from the terms.
  termsText: "",
  // Whether this invoice is reminded, which a new one is.
  reminders: true,
  // Whether this invoice takes late fees while Settings › Late fees adds them, which a new one does.
  lateFees: true,
  // Whether autopay charges it once sent, which it does not a new one.
  autopay: false,
  // The ways to pay it does not take, and whether it may be paid online in parts: a new one is paid as Settings ›
  // Payments has it.
  waysOff: [] as string[],
  parts: true,
});
const rows = ref<Row[]>([]);
// typed is all that is typed in, the form with its lines and the business's own fields, and take puts what the server
// kept of it in it, but for what has been typed since that was asked for (keepTyped).
const typed = reactive({ ...toRefs(form), rows, values });
let take = keepTyped(typed, "values");
// The chosen customer, as their page has them: who the sheet is to, their address for the tax's words, and their
// currency.
const chosen = ref<Customer | null>(null);
const customerError = ref("");
// A customer left out of reminders leaves out every invoice of theirs, whatever the invoice says, and one left out of
// late fees, of those.
const leftOut = computed(() => chosen.value?.reminders === false);
const feesLeftOut = computed(() => chosen.value?.late_fees === false);
// The late fee's rule an invoice is sent under while Settings › Late fees adds them, and whether this one would be.
const feeRule = computed(() => choices.data.value?.late_fee ?? null);
const underRule = computed(() => feeRule.value !== null && form.lateFees && !feesLeftOut.value);
// The line under the Reminders card's switches: as set for the customer, or what they are left out of, of what the
// card offers.
const remindersLine = computed(() => {
  const name = chosen.value?.name;
  const fees = feeRule.value !== null && feesLeftOut.value;
  if (leftOut.value) {
    return fees ? t("invoices.bothLeftOut", { name }) : t("invoices.remindersLeftOut", { name });
  }
  if (fees) {
    return t("invoices.lateFeesLeftOut", { name });
  }
  return name ? t("invoices.remindersAsSetFor", { name }) : t("invoices.remindersAsSet");
});

const currency = computed(
  () => chosen.value?.currency || draft.value?.currency || choices.data.value?.currency || "USD",
);
// How an invoice in the draft's currency can be paid online, as Settings › Payments has it, for How they can pay to turn
// off: a bank account pays only in the one currency bank payments are taken in, and PayPal is not offered in the few it
// refuses; null with no way left. A customer whose processing fees are waived is sent it with no fee.
const payable = computed(() => {
  const ch = choices.data.value;
  if (!ch?.paying) {
    return null;
  }
  const methods = ch.paying.methods.filter(
    (m) =>
      (m !== "bank_account" || currency.value === ch.bank_currency) &&
      (m !== "paypal" || !ch.paypal_refuses.includes(currency.value)),
  );
  if (methods.length === 0) {
    return null;
  }
  const waived = chosen.value?.fees === false;
  return waived
    ? { ...ch.paying, methods, fee_percent: 0, fee_fixed: 0, paypal_fee_percent: 0, paypal_fee_fixed: 0 }
    : { ...ch.paying, methods };
});
// How the sheet says the draft can be paid online, as it would once sent: by the ways it takes, and by those alone with a
// check turned off. With no way left, the sheet says how to pay by check.
const takes = (way: string): boolean => !form.waysOff.includes(way);
const paying = computed(() => {
  const methods = payable.value?.methods.filter(takes) ?? [];
  return payable.value && methods.length > 0 ? { ...payable.value, methods, online_only: !takes("by_hand") } : null;
});
const dueFollows = computed(() => (form.issuedOn ? addDays(form.issuedOn, form.termsDays) : ""));
const dueShown = computed(() => form.dueOn || dueFollows.value);
const termsFollow = computed(() =>
  underRule.value
    ? sentences([words.termsWords(form.termsDays), feeWords.sentence(feeRule.value!, currency.value)])
    : words.termsWords(form.termsDays),
);
const termsShown = computed(() => form.termsText || termsFollow.value);

// A new invoice is dated today, on the terms new customers start with, with one empty line to type on.
function startNew(): void {
  const c = choices.data.value!;
  Object.assign(form, { issuedOn: c.today, termsDays: c.terms_days });
  rows.value = [blankRow(locale.value)];
  const asked = typeof route.query.customer === "string" ? route.query.customer : "";
  if (asked && c.customers.some((x) => x.slug === asked)) {
    void choose(asked);
  }
}

// fill puts a draft in the form as it was kept, with the totals it was kept with until the server has worked them out
// again, which also says why there is no tax when there is none: a draft does not keep that, so it stays as the server
// last said until it says again. A draft kept with no lines has an empty one to type on, as a new invoice has. What was
// typed while it was being kept stays as typed (take), and fill returns what that was in.
function fill(d: Draft): string[] {
  draft.value = d;
  const lines = d.lines.map((l) => rowOf(l, d.currency, locale.value));
  const since = take({
    customer: d.customer.slug,
    sendTo: [...d.send_to],
    title: d.title,
    issuedOn: d.issued_on,
    termsDays: d.terms_days,
    dueOn: d.due_on === addDays(d.issued_on, d.terms_days) ? "" : d.due_on,
    note: d.note,
    termsText: d.terms_text,
    reminders: d.reminders,
    lateFees: d.late_fees,
    autopay: d.autopay,
    waysOff: [...d.ways_off],
    parts: d.parts,
    values: { ...d.fields },
    rows: lines.length > 0 ? lines : [blankRow(locale.value)],
  });
  if (!since.includes("rows")) {
    worked.value = {
      lines: d.lines.map((l) => l.amount),
      subtotal: d.subtotal,
      taxes: d.taxes,
      tax_total: d.tax_total,
      // What the lines come to with their tax, as the server works it out: before the deposit a draft for the rest of a
      // quote takes off, which its total kept is less.
      total: d.total + (d.deposit?.amount ?? 0),
      none: worked.value?.none ?? "",
      by: worked.value?.by ?? "",
      including_tax: worked.value?.including_tax ?? false,
    };
    workedKeys.value = lines.map((r) => r.key);
  }
  if (form.customer === d.customer.slug && chosen.value?.slug !== d.customer.slug) {
    chosen.value = null;
    autopay.value = null;
    void readAutopay(d.customer.slug);
    void readCustomer(d.customer.slug);
  }
  return since;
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

// choose is a customer chosen: the invoice goes where theirs go, on their terms, due as the terms say, but for what is
// set here while they are being read.
async function choose(slug: string): Promise<void> {
  form.customer = slug;
  chosen.value = null;
  autopay.value = null;
  if (!slug) {
    customerError.value = "";
    autopayError.value = "";
    form.sendTo = [];
    return;
  }
  void readAutopay(slug);
  const takeTheirs = keepTyped(form);
  const c = await readCustomer(slug);
  if (c && form.customer === slug) {
    takeTheirs({ sendTo: [...c.send_to], termsDays: c.terms_days, dueOn: "" });
  }
}

// ---- autopay
// The chosen customer's autopay, null until it has been read.
const autopay = ref<StaffAutopay | null>(null);
const autopayError = ref("");
const autopayWords = useAutopayWords();
async function readAutopay(slug: string): Promise<void> {
  autopayError.value = "";
  try {
    const a = await getAutopay(slug);
    if (form.customer === slug) {
      autopay.value = a;
    }
  } catch (e) {
    if (form.customer === slug) {
      autopayError.value = errorMessage(e);
    }
  }
}
// The card or bank account autopay charges, while it is on.
const charging = computed(() => (autopay.value?.status === "on" ? autopay.value.method : null));
// Whether the subscription that made the draft charges itself, which puts the invoice on autopay once sent, tick or
// none.
const byRun = computed(() => {
  const run = draft.value?.subscription;
  return run != null && (autopay.value?.subscriptions.some((s) => s.id === run && s.charges) ?? false);
});
// Why autopay will not charge this invoice though it charges a method: the invoice does not take the way it pays.
const notTaken = computed(() => {
  const m = charging.value;
  return m && !takes(m.method) ? t(`invoices.autopay.notTaken.${m.method}`, { name: customerName.value }) : "";
});
// The tick is offered while autopay charges a method the invoice takes and the draft's own subscription does not put it
// on autopay.
const offered = computed(() => charging.value !== null && !notTaken.value && !byRun.value);
// What autopay pays, and on what day: "Pays Managed IT by autopay, on the issue date, their choice".
const pays = computed(() => {
  const a = autopay.value;
  if (!a) {
    return "";
  }
  const day = autopayWords.day(a.charge_on, a.fixed, t("invoices.autopay.their"));
  const names = a.subscriptions.filter((s) => s.charges).map((s) => s.name);
  return names.length > 0
    ? t("invoices.autopay.pays", { names: every(names), day })
    : t("invoices.autopay.paysAll", { day });
});
// What the tick says: charged when it is sent, or on its due date for a customer charged then.
const tickLabel = computed(() =>
  autopay.value?.charge_on === "due"
    ? t("invoices.autopay.tickDue", { date: calendarDay(dueShown.value) })
    : t("invoices.autopay.tickSent"),
);
// Whose agreement the tick needs, by the name a sentence calls the contact by.
const agreer = computed(() => autopayWords.who(chosen.value?.contact ?? "", customerName.value));
// What the card says while autopay charges no method for the customer: off, or paused for want of one, naming a PayPal
// account among the ways only while the customer can save one, and none of them while autopay is kept from the one it
// charged, which another like it would not mend.
const notOn = computed(() => {
  const a = autopay.value;
  const name = customerName.value;
  if (!a || charging.value) {
    return "";
  }
  if (a.status !== "paused") {
    return t("invoices.autopay.off", { name });
  }
  if (a.left_out) {
    return t("invoices.autopay.pausedLeftOut", { name });
  }
  return a.kinds.includes("paypal")
    ? t("invoices.autopay.pausedPayPal", { name })
    : t("invoices.autopay.paused", { name });
});
// What the draft is sent with: the tick while it is offered, off once autopay is read and does not offer it, and left
// out while it is not read, which keeps the draft's as it is.
const autopaySent = computed(() => (autopay.value ? offered.value && form.autopay : undefined));

// The customers a draft can be to, with its own among them when they are archived, so that the field says who it is.
const customers = computed(() => {
  const offered = choices.data.value?.customers ?? [];
  const own = draft.value?.customer;
  return own && !offered.some((c) => c.slug === own.slug) ? [own, ...offered] : offered;
});
// The chosen customer's name as the field says it, which the page has before it has read the rest of them, and when it
// cannot.
const customerName = computed(() => customers.value.find((c) => c.slug === form.customer)?.name ?? "");
// The terms offered, with the draft's own among them when the list has not got it.
const terms = computed(() => {
  const days = [...(choices.data.value?.terms ?? [])];
  if (!days.includes(form.termsDays)) {
    days.push(form.termsDays);
    days.sort((a, b) => a - b);
  }
  return days;
});

function chooseTerms(days: number): void {
  form.termsDays = days;
  form.dueOn = "";
}
function typeDue(day: string): void {
  form.dueOn = day === dueFollows.value ? "" : day;
}
// The terms printed are what is typed in their box, or the terms in words when it is emptied, which the box shows
// again once it is left rather than while it is being typed in.
const termsTyping = ref<string | null>(null);
function typeTerms(text: string): void {
  termsTyping.value = text;
  form.termsText = text.trim() === termsFollow.value || text.trim() === "" ? "" : text;
}

// ---- the totals, worked out as the lines are typed
const worked = ref<Worked | null>(null);
// The rows the totals were worked out for, by their keys, in the order they were sent.
const workedKeys = ref<number[]>([]);
// What each line comes to, as last worked out. A line with nothing typed on it comes to nothing, as the drawing's new
// invoice has it; one that cannot be worked out yet is a dash until it can.
const amounts = computed(() =>
  rows.value.map((r) => {
    const at = workedKeys.value.indexOf(r.key);
    if (at >= 0 && worked.value) {
      return worked.value.lines[at] ?? null;
    }
    return r.kind === "item" && readRow(r, currency.value, locale.value).blank ? 0 : null;
  }),
);

// What the totals need, and nothing else: the customer, for their rates; the issue day, for the rates on it; and
// the rows complete enough to be worked out. Nothing is asked while the issue day is empty.
const toWorkOut = computed(() => {
  if (!ready.value || !form.issuedOn) {
    return null;
  }
  const a = asked(rows.value, currency.value, locale.value);
  const sent: InvoiceForm = {
    customer: form.customer,
    send_to: [],
    title: "",
    issued_on: form.issuedOn,
    terms_days: form.termsDays,
    due_on: "",
    note: "",
    terms_text: "",
    lines: a.lines,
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

// The tax under the subtotal: a line for each rate, or one saying why there is none.
const taxRows = computed(() => {
  const w = worked.value;
  if (!w || w.none === "no_customer" || (w.taxes.length === 0 && !form.customer)) {
    return [{ label: t("invoices.salesTax"), value: "", quiet: t("invoices.fromAddress") }];
  }
  if (w.taxes.length === 0) {
    const where = { country: chosen.value?.country ?? "", region: chosen.value?.region ?? "" };
    const why = words.noTax(w.none, where);
    return why ? [{ label: words.taxLabel(where.country), value: "", quiet: why }] : [];
  }
  return w.taxes.map((x) => ({
    label: words.taxName(x),
    value: x.base === 0 ? "" : money(x.amount, currency.value, locale.value),
    quiet: x.base === 0 ? t("invoices.noTaxable") : "",
  }));
});
const subtotal = computed(() => money(worked.value?.subtotal ?? 0, currency.value, locale.value));
// The deposit a draft for the rest of a quote takes off, a row of its own after the taxes, and what that leaves: the
// draft's total, which its email and Preview say.
const deposit = computed(() => draft.value?.deposit ?? null);
const net = computed(() => (worked.value?.total ?? 0) - (deposit.value?.amount ?? 0));
const depositRow = computed(() => {
  const d = deposit.value;
  if (!d) {
    return null;
  }
  return {
    label: d.number ? t("invoices.sheet.depositOn", { number: d.number }) : t("invoices.sheet.deposit"),
    value: money(-d.amount, currency.value, locale.value),
  };
});
const total = computed(() => money(net.value, currency.value, locale.value));

const linesSub = computed(() => {
  if (choices.data.value?.tax_by === "one_rate") {
    return t("invoices.linesSubOneRate");
  }
  return customerName.value ? t("invoices.linesSub", { name: customerName.value }) : t("invoices.linesSubNoCustomer");
});

// ---- adding lines
const editor = useTemplateRef<InstanceType<typeof LinesEditor>>("editor");
// A product fills in the empty line at the foot, as a new invoice's first is, or else a line of its own.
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

// ---- time from a project
const canTime = computed(() => session.can("time.invoice"));
const projectWords = useProjectWords();
const timing = ref(false);
const timeProjects = ref<{ id: number; name: string }[]>([]);
// addTime keeps the draft, then offers the projects of its customer with time to put on it.
async function addTime(): Promise<void> {
  if (!(await save(true))) {
    return;
  }
  const bills = draft.value?.project?.id;
  try {
    const { items } = await getCustomerProjects(form.customer);
    timeProjects.value = items
      .filter(
        (p) =>
          p.billing === "hourly" &&
          p.currency === currency.value &&
          p.unbilled_minutes > p.drafted_minutes &&
          (bills === undefined || p.id === bills),
      )
      .map((p) => ({ id: p.id, name: p.name }));
  } catch (e) {
    toasts.error(errorMessage(e));
    return;
  }
  if (timeProjects.value.length === 0) {
    toasts.error(t("invoices.noTimeToInvoice", { name: customerName.value }));
    return;
  }
  timing.value = true;
}
// sendTime puts the time chosen on the draft, under its lines, and under those typed since the draft was kept: a draft
// saved without the time's lines lets go of the time.
async function sendTime(project: number, time: TimeChosen): Promise<void> {
  const d = await addDraftTime(id.value, { project, ...time });
  if (fill(d).includes("rows")) {
    const here = rows.value.map((r) => r.timeRef);
    const added = d.lines.filter((l) => l.time_ref && !here.includes(l.time_ref));
    rows.value = [...rows.value, ...added.map((l) => rowOf(l, d.currency, locale.value))];
  }
  timing.value = false;
  toasts.success(t("invoices.timeAdded"));
}
// What From project time says of the project the draft bills: its time's hours, rate and who logged them; or that it
// is a milestone of a fixed price.
const work = computed(() => draft.value?.project ?? null);
const workLine = computed(() => {
  const w = work.value;
  if (!w) {
    return "";
  }
  return w.billing === "hourly"
    ? t("invoices.fromTimeLine", {
        hours: projectWords.hours(w.minutes),
        rate: money(w.rate, currency.value, locale.value),
        who: and(w.logged_by),
      })
    : t("invoices.fromMilestoneLine");
});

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
    case "terms_days":
      return String(form.termsDays);
    case "due_on":
      return form.dueOn;
    case "note":
      return form.note;
    case "terms_text":
      return form.termsText;
    case "autopay":
      return String(form.autopay);
    case "ways_off":
      return JSON.stringify(form.waysOff);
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
  "terms_days",
  "due_on",
  "note",
  "terms_text",
  "autopay",
  "ways_off",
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
function sent(lines: Line[]): InvoiceForm {
  return {
    customer: form.customer,
    send_to: form.sendTo,
    title: form.title,
    issued_on: form.issuedOn,
    terms_days: form.termsDays,
    due_on: form.dueOn,
    note: form.note,
    terms_text: form.termsText,
    reminders: form.reminders,
    late_fees: form.lateFees,
    autopay: autopaySent.value,
    ways_off: form.waysOff,
    parts: form.parts,
    lines,
    // Every field, an empty one as nothing, which empties it.
    fields: Object.fromEntries(
      ownFields.value.map((f) => [f.var, values.value[f.var] ?? (f.kind === "several_of" ? [] : "")]),
    ),
  };
}

// save keeps the draft as it is, and says whether it did; quiet, it says nothing of it, as when Send keeps it first, and
// keeps again what was typed meanwhile, as what follows is done with the draft as kept. A number that cannot be read is
// said under it already, and the save waits until it is changed. The draft as kept is put back in the form, before a new
// one's address becomes the draft's, so that the form stays as it is while the address changes.
async function save(quiet = false): Promise<boolean> {
  const read = rows.value.map((r) => readRow(r, currency.value, locale.value));
  if (busy.value || !ready.value || read.some((r) => r.unread.length > 0)) {
    return false;
  }
  busy.value = true;
  saveRefusal.value = null;
  const keys = rows.value.map((r) => r.key);
  const out = sent(read.map((r) => r.line));
  take = keepTyped(typed, "values");
  let since: string[];
  try {
    const kept = editing.value ? await saveDraft(id.value, out) : await createDraft(out);
    if (!quiet) {
      toasts.success(t("invoices.saved"));
    }
    since = fill(kept);
    if (!editing.value) {
      id.value = kept.id;
      recent.note(`invoice:${kept.id}`);
      await router.become({
        name: "admin-invoice-draft",
        params: { id: String(kept.id) },
        query: previewing.value ? { view: "preview" } : {},
      });
    }
  } catch (e) {
    whyNot(e);
    saveRefusal.value = refusalOf(e, keys);
    // Autopay was turned off since it was read: what the card offers is read again.
    if (isRefusal(e, "autopay_off")) {
      void readAutopay(form.customer);
    }
    return false;
  } finally {
    busy.value = false;
  }
  return quiet && since.length > 0 ? save(true) : true;
}

// ---- sending
const canSend = computed(() => session.can("invoices.send"));
const sending = ref(false);
async function startSend(): Promise<void> {
  if (waiting.value || (await save(true))) {
    sending.value = true;
  }
}
const loadEmail = (): Promise<Email> => getDraftEmail(id.value);
const send = (o: Outgoing): Promise<Sent> => sendDraft(id.value, o);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const overdue = useOverdueStore();
// wentOut is the draft sent, as the invoice it now is: a sent invoice is never edited, so the page moves on to its own.
// An invoice dated long enough ago can be overdue as soon as it is sent, so the rail's count is asked for again.
function wentOut(inv: Sent): void {
  toasts.success(t("invoices.sending.sent", { number: inv.number, to: and(inv.send_to) }));
  void overdue.load();
  void router.push({ name: "admin-invoice", params: { number: inv.number } });
}

// ---- sending later
// The draft's send, while it waits to be made, and one that could not be made.
const waiting = computed(() =>
  draft.value?.schedule && !draft.value.schedule.failed_at ? draft.value.schedule : null,
);
const notSent = computed(() => (draft.value?.schedule?.failed_at ? draft.value.schedule : null));
// What the window needs to send the draft later: the business's today and time zone, the day the draft as kept falls
// due, and when it goes if it is scheduled already.
const later = computed(() => {
  const ch = choices.data.value;
  const d = draft.value;
  if (!ch || !d) {
    return undefined;
  }
  return {
    today: ch.today,
    timeZone: ch.time_zone,
    dueOn: d.due_on,
    sendsAt: waiting.value?.local ?? "",
    schedule: (l: Later): Promise<Draft> => scheduleDraft(d.id, l),
  };
});
// wentLater is the draft scheduled: the same draft, now waiting to be sent, which the page shows as it is.
function wentLater(d: Draft): void {
  draft.value = d;
  if (d.schedule) {
    toasts.success(t("invoices.sending.scheduled", { when: wallTime(d.schedule.local), to: and(d.schedule.to) }));
  }
}
// Cancel the send, and Dismiss of one that could not be made, both take the draft's send away: only the first says
// so, as only it changes what the draft can be.
const unscheduling = useAction(async (cancelled: boolean) => {
  draft.value = await unscheduleDraft(id.value);
  if (cancelled) {
    toasts.success(t("invoices.unscheduled"));
  }
});

// The email beside a kept draft's preview, as sending would send it: asked for when Preview is opened, and again each
// time the draft is kept, since what the template writes follows the draft as kept.
const email = ref<Email | null>(null);
const emailError = ref("");
watch(
  [previewing, draft],
  async ([open, d]) => {
    if (!open || !d) {
      return;
    }
    try {
      const e = await getDraftEmail(d.id);
      if (draft.value === d) {
        email.value = e;
        emailError.value = "";
      }
    } catch (e) {
      if (draft.value === d) {
        emailError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);
// The address the email comes from, as the drawing writes it after the business's name: whole, on the name's line if it
// fits and on the next if not, and parted after its @ only when it is wider than a line by itself.
const sender = computed(() => {
  const address = choices.data.value?.business.email ?? "";
  const at = address.lastIndexOf("@") + 1;
  return { mailbox: address.slice(0, at), domain: address.slice(at) };
});
// The message as the email's paragraphs, which a blank line parts.
const paragraphs = computed(() =>
  (email.value?.message ?? "")
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean),
);
// What of the customer's account credit comes off the draft as it is sent, as things stand, and the amount the email
// says under the message: what that leaves to pay, with what the credit paid under when it is due; or, when the credit
// pays all of it, what it comes to, with that it was paid so in place of when it is due.
const credit = computed(() => email.value?.credit ?? 0);
const creditPays = computed(() => credit.value > 0 && credit.value >= net.value);
const mailAmount = computed(() =>
  creditPays.value ? total.value : money(net.value - credit.value, currency.value, locale.value),
);
const mailCredit = computed(() =>
  credit.value > 0 && !creditPays.value
    ? t("invoices.mailCredit", { amount: money(credit.value, currency.value, locale.value) })
    : "",
);
// The email's button, and the words under it: while the invoice can be paid online, it pays it, by the ways named.
const paysBy = computed(() => wayNames(email.value?.paying ?? []));
const button = computed(() => (paysBy.value.length > 0 ? t("invoices.viewAndPay") : t("invoices.viewInvoice")));
const buttonNote = computed(() =>
  paysBy.value.length > 0 ? t("invoices.buttonOpensToPay", { ways: either(paysBy.value) }) : t("invoices.buttonOpens"),
);
// Whether autopay charges it once sent, as the checks say it: to the method, when it is sent or on its due date; or not,
// as drawn. Nothing is said while the customer's autopay is not read.
const autopayLine = computed(() => {
  const a = autopay.value;
  if (!a) {
    return "";
  }
  if (!charging.value || notTaken.value || !(byRun.value || form.autopay)) {
    return t("invoices.readyAutopayNot");
  }
  const method = autopayWords.method(charging.value);
  return a.charge_on === "due"
    ? t("invoices.readyAutopayDue", { method, date: longDay(dueShown.value) })
    : t("invoices.readyAutopaySent", { method });
});
// What sending will do, as the drawing's checks say it: when it is due and on what terms, the language and currency it
// is written in, the ways it can be paid online while it can be, what of the customer's account credit comes off it,
// whether autopay charges it, and the number it takes.
const checks = computed(() => {
  const c = chosen.value;
  if (!c || !email.value) {
    return [];
  }
  const due = longDay(dueShown.value);
  const named = te(`currencies.${currency.value}`) ? t(`currencies.${currency.value}`, 2) : currency.value;
  const number = email.value.number;
  return [
    form.termsDays === 0
      ? t("invoices.readyDueNow", { date: due })
      : t("invoices.readyDue", { date: due, n: form.termsDays }),
    t("invoices.readyLanguage", { language: customerWords.language(c.language), currency: named, name: c.name }),
    ...(paysBy.value.length > 0
      ? [t("invoices.readyPaying", { ways: upperFirst(every(paysBy.value)) })]
      : payable.value && !paying.value
        ? [t("invoices.readyByHand")]
        : []),
    ...(creditPays.value
      ? [t("invoices.readyCreditAll")]
      : credit.value > 0
        ? [t("invoices.readyCredit", { amount: money(credit.value, currency.value, locale.value) })]
        : []),
    ...(autopayLine.value ? [autopayLine.value] : []),
    waiting.value
      ? t("invoices.readySends", { when: wallTime(waiting.value.local), number })
      : t("invoices.readyNumber", { number }),
  ];
});

// ---- deleting
// A draft deleted goes back to the list once its window has closed: a window taken away while it closes is left half
// closed, the page under it held still.
const confirming = ref(false);
const { handOn: deleted, closed: confirmClosed } = useHandOn(confirming, () => {
  toasts.success(t("invoices.deleted"));
  void router.push({ name: "admin-invoices" });
});
const deleting = useAction(
  async () => {
    await deleteDraft(id.value);
    deleted();
  },
  { seen: confirming },
);

// ---- what the page says of itself
const heading = computed(() => (editing.value ? t("invoices.draftTitle") : t("invoices.newTitle")));
usePageTitle(heading);
usePageCrumb(() => (editing.value ? t("invoices.draftCrumb") : ""));

const views = computed(() => {
  const keep = { ...route.query };
  delete keep.view;
  return [
    { id: false, label: t("invoices.edit"), query: keep },
    { id: true, label: t("invoices.preview"), query: { ...keep, view: "preview" } },
  ];
});

// The sheet, as Preview shows it: the draft as it stands, given the number it takes when it is sent, its lines as the
// server last worked them out.
const sheet = computed<SheetInvoice | null>(() => {
  const w = worked.value;
  const ch = choices.data.value;
  if (!w || !ch) {
    return null;
  }
  const lines = workedKeys.value.flatMap((key, i) => {
    const r = rows.value.find((x) => x.key === key);
    if (!r) {
      return [];
    }
    const l = readRow(r, currency.value, locale.value).line;
    return [{ ...l, amount: w.lines[i] ?? 0 }];
  });
  return {
    number: ch.next_number,
    status: "draft",
    issued_on: form.issuedOn,
    due_on: dueShown.value,
    terms_days: form.termsDays,
    title: form.title,
    note: form.note,
    terms_text: termsShown.value,
    currency: currency.value,
    lines,
    taxes: w.taxes,
    subtotal: w.subtotal,
    total: net.value,
    amount_paid: 0,
    amount_credit: 0,
    balance: net.value,
    paid_on: "",
    late_fees: [],
    deposit: deposit.value,
  };
});
// Why Preview has no invoice to show though a customer is chosen: they could not be read, or what it comes to could not
// be worked out. The form says so beside what it is about, which Preview hides.
const previewError = computed(
  () => customerError.value || (worked.value ? "" : (standing(workRefusal.value)?.message ?? "")),
);
// The fields the preview prints, as the invoice sent now would keep them.
const sheetFields = computed(() =>
  draftFields(customFields.data.value ?? [], "invoice", values.value, chosen.value?.fields ?? {}),
);

// ---- reading what the page needs
// This runs as the page is set up, so it comes after everything it touches.
async function start(): Promise<void> {
  await Promise.all([choices.load(), customFields.load()]);
  if (!editing.value) {
    if (choices.data.value) {
      startNew();
    }
    return;
  }
  try {
    // A draft nobody has, or one sent since, is the not-found page, at the address asked for.
    const d = await router.orNotFound(getDraft(id.value));
    // The deposit a quote holds is changed with the quote, whose page it opens in its place, at the draft's address
    // replaced, from wherever it was linked.
    if (d?.held_by) {
      await router.replace({ name: "admin-quote", params: { number: d.held_by } });
    } else if (d) {
      fill(d);
      recent.note(`invoice:${d.id}`);
    }
  } catch (e) {
    loadError.value = errorMessage(e);
  }
}
void start();
</script>

<template>
  <PageHead :title="heading">
    <template #title>
      <span>{{ heading }}</span>
      <StatusBadge v-if="editing" :tone="waiting ? 'accent' : undefined">{{
        words.status(waiting ? "scheduled" : "draft")
      }}</StatusBadge>
    </template>
    <template #sub>
      <I18nT v-if="draft" :keypath="draft.title ? 'invoices.draftSub' : 'invoices.draftSubUntitled'" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: draft.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ draft.customer.name }}</RouterLink
          >
        </template>
        <template #title>{{ draft.title }}</template>
      </I18nT>
      <template v-else-if="!editing">{{ t("invoices.noNumberYet") }}</template>
    </template>
    <template #actions>
      <button
        v-if="!waiting"
        type="button"
        class="btn btn-outline-secondary"
        :disabled="!ready || busy"
        @click="save()"
      >
        {{ t("invoices.saveDraft") }}
      </button>
      <button
        v-if="canSend"
        type="button"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="!ready || busy"
        @click="startSend"
      >
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("invoices.send") }}
      </button>
      <div v-if="editing && !waiting" class="dropdown">
        <button
          type="button"
          class="btn btn-outline-secondary"
          data-bs-toggle="dropdown"
          aria-expanded="false"
          :title="t('invoices.more')"
          :aria-label="t('invoices.more')"
          :disabled="!ready"
        >
          <i class="bi bi-three-dots" aria-hidden="true"></i>
        </button>
        <ul class="dropdown-menu dropdown-menu-end">
          <li>
            <button
              type="button"
              class="dropdown-item d-flex align-items-center gap-2 text-danger"
              @click="confirming = true"
            >
              <i class="bi bi-trash" aria-hidden="true"></i>{{ t("invoices.deleteDraft") }}
            </button>
          </li>
        </ul>
      </div>
    </template>
  </PageHead>
  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('invoices.views')">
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
  <div v-if="waiting" class="alert alert-info d-flex gap-2 align-items-start bc-alert-acts" role="status">
    <i class="bi bi-clock-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("invoices.scheduledHead", { when: wallTime(waiting.local) }) }}</b>
      {{ t("invoices.scheduledMore", { to: and(waiting.to), name: waiting.scheduled_by }) }}
      <div v-if="unscheduling.error.value" class="text-danger mt-1" role="alert">{{ unscheduling.error.value }}</div>
    </div>
    <div v-if="canSend" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary"
        :disabled="unscheduling.busy.value"
        @click="unscheduling.run(true)"
      >
        {{ t("invoices.cancelSend") }}
      </button>
    </div>
  </div>
  <div v-else-if="notSent" class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("invoices.notSentHead", { when: wallTime(notSent.local) }) }}</b> {{ notSent.problem }}
      <div v-if="unscheduling.error.value" class="mt-1">{{ unscheduling.error.value }}</div>
    </div>
    <div v-if="canSend" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary"
        :disabled="unscheduling.busy.value"
        @click="unscheduling.run(false)"
      >
        {{ t("invoices.dismiss") }}
      </button>
    </div>
  </div>

  <template v-if="ready && choices.data.value">
    <form :class="{ 'd-none': previewing }" novalidate @submit.prevent="save()">
      <fieldset :disabled="waiting !== null" class="d-grid gap-4">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.billTo") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="row g-3">
              <div class="col-md-6 col-xl-4">
                <label class="form-label" :for="ids.customer">
                  {{ t("invoices.customerLabel") }} <span class="text-danger" aria-hidden="true">*</span>
                </label>
                <select
                  :id="ids.customer"
                  :value="form.customer"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('customer') || customerError }"
                  required
                  @change="choose(($event.target as HTMLSelectElement).value)"
                >
                  <option value="">{{ t("invoices.chooseCustomer") }}</option>
                  <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
                </select>
                <div v-if="fieldError('customer') || customerError" class="invalid-feedback">
                  {{ fieldError("customer") || customerError }}
                </div>
              </div>
              <div class="col-md-6 col-xl-4">
                <label class="form-label" :for="ids.sendTo">{{ t("invoices.sendTo") }}</label>
                <RecipientsField
                  :id="ids.sendTo"
                  v-model="form.sendTo"
                  :label="t('invoices.sendTo')"
                  :placeholder="form.customer ? t('invoices.sendToAdd') : t('invoices.sendToWaits')"
                  :invalid="fieldError('send_to') !== ''"
                />
                <div v-if="fieldError('send_to')" class="invalid-feedback d-block">{{ fieldError("send_to") }}</div>
              </div>
              <div class="col-md-12 col-xl-4">
                <label class="form-label" :for="ids.title">
                  {{ t("invoices.titleLabel") }}
                  <span class="text-body-secondary fw-normal">{{ t("invoices.optional") }}</span>
                </label>
                <input
                  :id="ids.title"
                  v-model="form.title"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('title') }"
                  :placeholder="t('invoices.titlePlaceholder')"
                  autocomplete="off"
                />
                <div v-if="fieldError('title')" class="invalid-feedback">{{ fieldError("title") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.issued">{{ t("invoices.issueDate") }}</label>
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
                <label class="form-label" :for="ids.terms">{{ t("invoices.terms") }}</label>
                <select
                  :id="ids.terms"
                  :value="form.termsDays"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('terms_days') }"
                  @change="chooseTerms(Number(($event.target as HTMLSelectElement).value))"
                >
                  <option v-for="days in terms" :key="days" :value="days">{{ words.terms(days) }}</option>
                </select>
                <div v-if="fieldError('terms_days')" class="invalid-feedback">{{ fieldError("terms_days") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.due">{{ t("invoices.dueLabel") }}</label>
                <input
                  :id="ids.due"
                  :value="dueShown"
                  type="date"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('due_on') }"
                  @input="typeDue(($event.target as HTMLInputElement).value)"
                />
                <div v-if="fieldError('due_on')" class="invalid-feedback">{{ fieldError("due_on") }}</div>
              </div>
              <div class="col-6 col-md-3">
                <label class="form-label" :for="ids.number">{{ t("invoices.number") }}</label>
                <input
                  :id="ids.number"
                  :value="choices.data.value.next_number"
                  class="form-control bg-body-tertiary"
                  readonly
                  :aria-describedby="ids.numberHelp"
                />
                <div :id="ids.numberHelp" class="form-text">{{ t("invoices.numberHelp") }}</div>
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
              <h2>{{ t("invoices.lines") }}</h2>
              <p class="bc-sub">{{ linesSub }}</p>
            </div>
          </div>
          <LinesEditor
            ref="editor"
            v-model:rows="rows"
            :amounts="amounts"
            :currency="currency"
            :error-of="lineError"
            :project="work?.billing === 'hourly' ? work.name : ''"
          />
          <div class="d-flex flex-wrap align-items-start gap-3 border-top bc-admin-strip">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <AddLineMenu
                :currency="currency"
                :time="canTime"
                @product="addProduct"
                @time="addTime"
                @discount="addDiscount"
                @blank="addBlank"
              />
              <button type="button" class="btn btn-sm btn-link" @click="addDiscount">
                {{ t("invoices.addDiscount") }}
              </button>
            </div>
            <div class="ms-auto bc-admin-totals">
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("invoices.subtotal") }}</span>
                <span class="text-end"
                  ><span class="bc-money">{{ subtotal }}</span></span
                >
              </div>
              <div v-for="(x, i) in taxRows" :key="i" class="bc-row-line">
                <span class="text-body-secondary">{{ x.label }}</span>
                <span class="text-end">
                  <span v-if="x.value" class="bc-money">{{ x.value }}</span>
                  <span v-else class="text-body-secondary">{{ x.quiet }}</span>
                </span>
              </div>
              <div v-if="depositRow" class="bc-row-line" data-test="deposit">
                <span class="text-body-secondary">{{ depositRow.label }}</span>
                <span class="text-end"
                  ><span class="bc-money">{{ depositRow.value }}</span></span
                >
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary"
                  ><b class="text-body">{{ t("invoices.total") }}</b></span
                >
                <span class="text-end"
                  ><b class="bc-money">{{ total }}</b></span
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
            <div class="card">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("invoices.notes") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <div class="mb-3">
                  <label class="form-label" :for="ids.note">
                    {{ t("invoices.note") }}
                    <span class="text-body-secondary fw-normal">{{ t("invoices.optional") }}</span>
                  </label>
                  <textarea
                    :id="ids.note"
                    v-model="form.note"
                    class="form-control"
                    :class="{ 'is-invalid': fieldError('note') }"
                    rows="3"
                    :placeholder="t('invoices.notePlaceholder')"
                  ></textarea>
                  <div v-if="fieldError('note')" class="invalid-feedback">{{ fieldError("note") }}</div>
                </div>
                <div>
                  <label class="form-label" :for="ids.termsText">{{ t("invoices.termsText") }}</label>
                  <textarea
                    :id="ids.termsText"
                    :value="termsTyping ?? termsShown"
                    class="form-control"
                    :class="{ 'is-invalid': fieldError('terms_text') }"
                    rows="3"
                    :aria-describedby="ids.termsTextHelp"
                    @input="typeTerms(($event.target as HTMLTextAreaElement).value)"
                    @blur="termsTyping = null"
                  ></textarea>
                  <div v-if="fieldError('terms_text')" class="invalid-feedback">{{ fieldError("terms_text") }}</div>
                  <div :id="ids.termsTextHelp" class="form-text">
                    {{ form.termsText ? t("invoices.termsTextTyped") : t("invoices.termsTextHelp") }}
                  </div>
                </div>
              </div>
            </div>
            <div v-if="work" class="card" data-test="project-time">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ work.billing === "hourly" ? t("invoices.fromTime") : t("invoices.fromMilestone") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <div class="d-flex align-items-start gap-3">
                  <span class="bc-org" aria-hidden="true"><i class="bi bi-stopwatch"></i></span>
                  <div class="min-w-0">
                    <div class="fw-semibold">
                      <RouterLink :to="{ name: 'admin-project', params: { id: String(work.id) } }">{{
                        work.name
                      }}</RouterLink>
                    </div>
                    <div class="small text-body-secondary">{{ workLine }}</div>
                  </div>
                </div>
              </div>
            </div>
          </div>
          <div class="col-lg-5 d-grid gap-4 align-content-start">
            <HowTheyPay
              v-if="payable"
              v-model:off="form.waysOff"
              v-model:parts="form.parts"
              :paying="payable"
              :currency="currency"
              :least="choices.data.value?.least ?? 0"
              :error="fieldError('ways_off')"
            />
            <div class="card" data-test="autopay-card">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("invoices.autopay.title") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <p v-if="!form.customer" class="small text-body-secondary mb-0">{{ t("invoices.autopay.choose") }}</p>
                <div v-else-if="autopayError" class="alert alert-danger small mb-0" role="alert">
                  {{ autopayError }}
                </div>
                <template v-else-if="charging">
                  <div class="d-flex align-items-center gap-3 mb-3">
                    <BrandMark :way="wayOf(charging)" />
                    <div class="min-w-0">
                      <div class="fw-semibold">{{ autopayWords.method(charging) }}</div>
                      <div class="small text-body-secondary">{{ pays }}</div>
                    </div>
                  </div>
                  <p v-if="notTaken" class="small text-body-secondary mb-0">{{ notTaken }}</p>
                  <p v-else-if="byRun" class="small text-body-secondary mb-0">{{ t("invoices.autopay.byRun") }}</p>
                  <div v-else class="form-check mb-0">
                    <input
                      :id="ids.autopay"
                      v-model="form.autopay"
                      class="form-check-input"
                      type="checkbox"
                      :aria-describedby="ids.autopayHelp"
                    />
                    <label class="form-check-label" :for="ids.autopay">{{ tickLabel }}</label>
                    <div :id="ids.autopayHelp" class="form-text mt-0">
                      {{ t("invoices.autopay.help", { name: agreer }) }}
                    </div>
                  </div>
                </template>
                <p v-else-if="notOn" class="small text-body-secondary mb-0">{{ notOn }}</p>
                <div v-if="fieldError('autopay')" class="small text-danger mt-2" role="alert">
                  {{ fieldError("autopay") }}
                </div>
              </div>
            </div>
            <div class="card">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("invoices.reminders") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <div class="form-check form-switch">
                  <input
                    :id="ids.reminders"
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                    :checked="form.reminders && !leftOut"
                    :disabled="leftOut"
                    :aria-describedby="ids.remindersHelp"
                    @change="form.reminders = ($event.target as HTMLInputElement).checked"
                  />
                  <label class="form-check-label" :for="ids.reminders">{{ t("invoices.sendReminders") }}</label>
                </div>
                <div v-if="feeRule" class="mt-2">
                  <div class="form-check form-switch">
                    <input
                      :id="ids.lateFees"
                      class="form-check-input"
                      type="checkbox"
                      role="switch"
                      :checked="form.lateFees && !feesLeftOut"
                      :disabled="feesLeftOut"
                      :aria-describedby="ids.remindersHelp"
                      @change="form.lateFees = ($event.target as HTMLInputElement).checked"
                    />
                    <label class="form-check-label" :for="ids.lateFees">{{ t("invoices.addLateFees") }}</label>
                  </div>
                </div>
                <p :id="ids.remindersHelp" class="small text-body-secondary mt-2 mb-0">{{ remindersLine }}</p>
              </div>
            </div>
          </div>
        </div>
      </fieldset>
    </form>

    <div v-if="previewing" class="row g-4">
      <div class="col-xl-8">
        <div class="bc-preview-pane p-2 p-md-3">
          <InvoiceSheet
            v-if="sheet && chosen"
            :invoice="sheet"
            :business="choices.data.value.business"
            :customer="chosen"
            :language="chosen.language"
            :show-rates="choices.data.value.show_rates"
            :tax-heading="choices.data.value.tax_heading"
            :foot-note="choices.data.value.note"
            :paying="paying"
            :fields="sheetFields.own"
            :customer-fields="sheetFields.customer"
          />
          <p v-else-if="!form.customer" class="text-body-secondary text-center my-5">
            {{ t("invoices.previewWaits") }}
          </p>
          <div v-else-if="previewError" class="alert alert-danger mb-0" role="alert">{{ previewError }}</div>
        </div>
      </div>
      <div v-if="editing && (email || emailError)" class="col-xl-4 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.theEmail") }}</h2>
            </div>
            <div v-if="session.can('settings.read')" class="bc-acts">
              <RouterLink
                :to="{ name: 'admin-settings-template', params: { kind: 'invoice' } }"
                class="btn btn-sm btn-outline-secondary"
              >
                {{ t("invoices.emailTemplate") }}
              </RouterLink>
            </div>
          </div>
          <div class="card-body">
            <div v-if="emailError" class="alert alert-danger mb-0" role="alert">{{ emailError }}</div>
            <template v-else-if="email">
              <dl class="bc-dl">
                <dt>{{ t("invoices.emailFrom") }}</dt>
                <dd>
                  {{ choices.data.value.business.name }}
                  <span class="d-inline-block mw-100 text-break"
                    >&lt;{{ sender.mailbox }}<wbr />{{ sender.domain }}&gt;</span
                  >
                </dd>
                <dt>{{ t("invoices.emailTo") }}</dt>
                <dd>
                  <span v-for="a in email.to" :key="a" class="d-block text-break">{{ a }}</span>
                </dd>
                <dt>{{ t("invoices.emailSubject") }}</dt>
                <dd>{{ email.subject }}</dd>
              </dl>
              <div class="border rounded-3 p-3 mt-3 small">
                <p v-for="(p, i) in paragraphs" :key="i" class="bc-mail-para mb-2">{{ p }}</p>
                <p class="fs-5 fw-bold lh-sm mt-3 mb-0">{{ mailAmount }}</p>
                <p :class="mailCredit ? 'mb-0' : 'mb-3'">
                  {{ creditPays ? t("invoices.mailPaidByCredit") : t("invoices.mailDue", { date: longDay(dueShown) }) }}
                </p>
                <p v-if="mailCredit" class="mb-3">{{ mailCredit }}</p>
                <span class="btn btn-sm btn-primary pe-none" aria-hidden="true">{{ button }}</span>
                <p class="mt-3 mb-0 text-body-secondary">{{ buttonNote }}</p>
              </div>
            </template>
          </div>
        </div>
        <div v-if="email && checks.length > 0" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.ready") }}</h2>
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
                @click="startSend"
              >
                <i class="bi bi-send" aria-hidden="true"></i>{{ t("invoices.send") }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </template>

  <InvoiceTimeModal
    v-if="canTime && editing && timeProjects.length > 0"
    v-model:open="timing"
    :project="timeProjects[0]!.id"
    :projects="timeProjects"
    adding
    :send="sendTime"
  />

  <SendModal
    v-if="canSend && editing"
    v-model:open="sending"
    :customer="draft?.customer.name ?? ''"
    :load="loadEmail"
    :send="send"
    :later="later"
    @sent="wentOut"
    @scheduled="wentLater"
  />

  <BaseModal
    v-model:open="confirming"
    :title="t('invoices.deleteTitle')"
    @submit="deleting.run()"
    @closed="confirmClosed"
  >
    <p class="mb-0">{{ t("invoices.deleteBody") }}</p>
    <div v-if="deleting.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ deleting.error.value }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("invoices.keep") }}</button>
      <button type="submit" class="btn btn-danger" :disabled="deleting.busy.value">
        {{ t("invoices.deleteDraft") }}
      </button>
    </template>
  </BaseModal>
</template>
