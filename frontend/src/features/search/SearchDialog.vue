<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Modal from "bootstrap/js/dist/modal";
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { errorMessage } from "@/api/http";
import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useMakes } from "@/composables/useMakes";
import { useOpened } from "@/composables/useOpened";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid, stamped } from "@/features/invoices/paid";
import { getInvoiceTries, getPayments, type InvoiceAutopay, type Sum } from "@/features/payments/api";
import { useAutopayActions } from "@/features/payments/composables/useAutopayActions";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { APPROVE, useTriesWords, type Failed } from "@/features/payments/composables/useTriesWords";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import {
  opened,
  search,
  type CustomerHit,
  type Found,
  type InvoiceHit,
  type Opened,
  type PaymentHit,
  type QuoteHit,
  type SubscriptionHit,
  type TryHit,
} from "@/features/search/api";
import MarkedText from "@/features/search/components/MarkedText.vue";
import SearchHit from "@/features/search/components/SearchHit.vue";
import { getSubscriptions } from "@/features/subscriptions/api";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore, type Owed } from "@/stores/overdue";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, shortDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Admin's search box (the drawing's admin-search), over whatever page is open, opened through open (v-model:open) by the
// bar's field and by ⌘K, Ctrl K or / (components/AdminLayout.vue). It is Bootstrap's modal, which keeps the focus in it,
// closes on Escape or a click beside it, and holds the page still behind it, drawn as the drawing's box: 640px wide, 72px
// from the top, with its list scrolling inside it. It opens empty each time, and closes when the page changes.
//
// With nothing typed it lists what was opened lately (the last four the browser kept, as each is now), what the person's
// role may make (the New menu's, with its keys), and where somebody is needed: the overdue invoices, the bank payments
// clearing, as Payments' Clearing tab counts them, and the subscriptions autopay is failing for, as Subscriptions'
// Failing tab counts them, each while any are.
//
// What is typed is searched a moment after typing stops, and what was found stays until what is found next arrives, so
// the list does not flicker between keys. Customers come first, then invoices, then quotes, then payments, then
// subscriptions, three
// of each with a line to the rest when there are more, as the drawing groups them; then what can be done for the one
// invoice found when autopay could not charge it, as the drawing's number does, and for the first customer found, for a
// role that may do it. Nothing found says so, with the drawing's hint, and the customer whose name is nearest what was
// typed. An invoice says what is left to pay and when it is due, or, paid, what it came to and the day it was paid, as
// the drawing's do, or that autopay is retrying it, and when it tries next; a quote, whose it is and what it comes to
// once and every month, badged as its list badges it, and opened lately, what it comes to once, as drawn; a payment, what it came to and the invoices
// it paid, which say why an invoice's number found it, and who it came from, how and when, or, still clearing, since
// when, as the drawing's does; a subscription, whose it is, what it bills and how often, and its next run, or for one
// cancelled the day it ends, badged as its list badges it. An invoice's number finds autopay's tries the bank declined
// against it too, after its payments, each with the card or bank account it tried, when, and what the bank said, as the
// drawing's do, each opening its page.
//
// The field keeps the keyboard throughout, as a combobox: ↑ and ↓ choose among the results, going round at either end,
// and ↵ opens the one chosen, which is the first until another is. A result the role may not open (a draft, for a role
// that writes no invoices) is listed and passed over.
const open = defineModel<boolean>("open", { required: true });
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const overdue = useOverdueStore();
const makes = useMakes();
const recent = useOpened();
const viewing = useViewAsCustomer();
const words = useInvoiceWords();
const payWords = usePaymentWords();
const quoteWords = useQuoteWords();
const subWords = useSubscriptionWords();
const autopayWords = useAutopayWords();
const triesWords = useTriesWords();
const toasts = useToastsStore();
const listId = useId();

// WAIT is how long after the last key a search goes; LATELY, how many records opened lately are shown.
const WAIT = 120;
const LATELY = 4;

const typed = ref("");
// What the last search found, and what was typed for it, which is what its marks are of.
const found = shallowRef<{ q: string; data: Found } | null>(null);
const failure = ref("");
const lately = shallowRef<Opened[]>([]);
// The bank payments clearing: how many, and what they come to in each currency, nothing until the server has said.
const clearing = shallowRef<{ count: number; sums: Sum[] } | null>(null);
// The subscriptions autopay is failing for: how many, and whose is tried next, and when, nothing until the server has
// said.
const failingAutopay = shallowRef<{ count: number; customer: string; next: string } | null>(null);
// Where autopay is with the one invoice found when the bank declined its try at it (getInvoiceTries): what its next try
// charges, and whom to ask for a new card, for what Do something offers about it, nothing until the server has said.
const declined = shallowRef<InvoiceAutopay | null>(null);
const q = computed(() => found.value?.q ?? "");

// Each row of the list: a customer, an invoice, or a line that leads somewhere or does something, with an icon's tile.
// A named line has a customer's name in its words, marked as names are. to is where a row leads, and act what it does
// instead; a row with neither is there to be seen.
interface Base {
  id: string;
  to?: RouteLocationRaw | null;
  act?: () => void;
}
type Row = Base &
  (
    | { kind: "customer"; customer: CustomerHit; opened: boolean }
    | { kind: "invoice"; invoice: InvoiceHit; opened: boolean }
    | { kind: "quote"; quote: QuoteHit; opened: boolean }
    | { kind: "payment"; payment: PaymentHit }
    | { kind: "subscription"; subscription: SubscriptionHit }
    | { kind: "try"; tried: TryHit }
    | { kind: "line"; icon: string; words: string; sub?: string; key?: string }
    | { kind: "named"; icon: string; keypath: string; name: string; n?: number }
  );
interface Group {
  id: string;
  heading: string;
  rows: Row[];
}

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const owed = (amounts: Owed[]): string => and(amounts.map((o) => money(o.total, o.currency, locale.value)));

const customerRow = (c: CustomerHit, id: string, wasOpened = false): Row => ({
  kind: "customer",
  id,
  to: { name: "admin-customer", params: { slug: c.slug } },
  customer: c,
  opened: wasOpened,
});

// An invoice sent opens on its own page, and a draft in the editor, for a role that may write one, as the lists open
// them.
const invoiceRow = (inv: InvoiceHit, id: string, wasOpened = false): Row => ({
  kind: "invoice",
  id,
  to:
    inv.status !== "draft"
      ? { name: "admin-invoice", params: { number: inv.number } }
      : session.can("documents.write")
        ? { name: "admin-invoice-draft", params: { id: String(inv.id) } }
        : null,
  invoice: inv,
  opened: wasOpened,
});

// A draft quote opens in the editor, for a role that may write one, as the list opens it; a quote sent opens its own
// page.
const quoteRow = (qt: QuoteHit, id: string, wasOpened = false): Row => ({
  kind: "quote",
  id,
  to:
    qt.status !== "draft"
      ? { name: "admin-quote", params: { number: qt.number } }
      : session.can("documents.write")
        ? { name: "admin-quote-edit", params: { number: qt.number } }
        : null,
  quote: qt,
  opened: wasOpened,
});

const paymentRow = (p: PaymentHit, id: string): Row => ({
  kind: "payment",
  id,
  to: { name: "admin-payment", params: { number: p.number } },
  payment: p,
});

const subscriptionRow = (s: SubscriptionHit, id: string): Row => ({
  kind: "subscription",
  id,
  to: { name: "admin-subscription", params: { id: String(s.id) } },
  subscription: s,
});

// A try of autopay's opens its own page, by its invoice's number and its number there.
const tryRow = (tr: TryHit, id: string): Row => ({
  kind: "try",
  id,
  to: { name: "admin-payment-try", params: { invoice: tr.invoice, attempt: String(tr.attempt) } },
  tried: tr,
});

// openedRow is a record opened lately, whichever of the four it is.
function openedRow(o: Opened, id: string): Row {
  if (o.customer) {
    return customerRow(o.customer, id, true);
  }
  if (o.quote) {
    return quoteRow(o.quote, id, true);
  }
  return o.invoice ? invoiceRow(o.invoice, id, true) : paymentRow(o.payment!, id);
}

// What the box lists with nothing typed. The overdue invoices are all of them, whatever their date, as the rail counts
// them, so they open the Overdue tab over any time.
const idle = computed<Group[]>(() => {
  const groups: Group[] = [];
  const opens = lately.value.slice(0, LATELY).map((o, i) => openedRow(o, `${listId}-o${i}`));
  if (opens.length > 0) {
    groups.push({ id: "opened", heading: t("search.opened"), rows: opens });
  }
  const creates = makes.value.filter((m) => !m.menuOnly);
  if (creates.length > 0) {
    groups.push({
      id: "create",
      heading: t("search.create"),
      rows: creates.map((m) => ({
        kind: "line",
        id: `${listId}-c-${m.id}`,
        to: m.to,
        icon: m.icon,
        words: t(`search.new.${m.id}`),
        key: m.key,
      })),
    });
  }
  const go: Row[] = [];
  if (overdue.count > 0) {
    const invoices = t("search.invoiceCount", { n: count(overdue.count) }, overdue.count);
    go.push({
      kind: "line",
      id: `${listId}-g-overdue`,
      to: { name: "admin-invoices", query: { status: "overdue", when: "any-time" } },
      icon: "exclamation-octagon",
      words: t("search.overdue"),
      sub: t("search.overdueSub", { invoices, amounts: owed(overdue.totals) }),
    });
  }
  const c = clearing.value;
  if (c && c.count > 0) {
    // The business's currency is among the sums at nothing; only what is coming is said.
    const coming = c.sums.filter((s) => s.amount > 0).map((s) => ({ currency: s.currency, total: s.amount }));
    go.push({
      kind: "line",
      id: `${listId}-g-clearing`,
      to: { name: "admin-payments", query: { show: "pending" } },
      icon: "bank",
      words: t("search.clearing"),
      sub: t("search.clearingSub", {
        payments: t("search.paymentCount", { n: count(c.count) }, c.count),
        amounts: owed(coming),
      }),
    });
  }
  const f = failingAutopay.value;
  if (f && f.count > 0) {
    const who = f.count === 1 ? f.customer : t("search.failingCount", { n: count(f.count) }, f.count);
    go.push({
      kind: "line",
      id: `${listId}-g-failing`,
      to: { name: "admin-subscriptions", query: { failing: "1" } },
      icon: "arrow-repeat",
      words: t("search.failing"),
      sub: f.next ? t("search.failingSub", { who, day: calendarDay(f.next) }) : who,
    });
  }
  if (go.length > 0) {
    groups.push({ id: "go", heading: t("search.goTo"), rows: go });
  }
  return groups;
});

// A group's heading says how many there are in all when it shows fewer.
const heading = (name: string, group: { total: number; items: unknown[] }): string =>
  group.total > group.items.length ? t("search.more", { group: name, n: count(group.total) }) : name;

// What the box lists for what was found.
const results = computed<Group[]>(() => {
  const f = found.value!;
  const { customers, invoices, quotes, payments, subscriptions, tries, suggestion } = f.data;
  const groups: Group[] = [];
  if (customers.items.length > 0) {
    const rows = customers.items.map((c, i) => customerRow(c, `${listId}-k${i}`));
    if (customers.total > customers.items.length) {
      rows.push({
        kind: "line",
        id: `${listId}-k-all`,
        to: { name: "admin-customers", query: { q: f.q } },
        icon: "three-dots",
        words: t("search.allCustomers", { n: count(customers.total), q: f.q }),
      });
    }
    groups.push({ id: "customers", heading: heading(t("search.customers"), customers), rows });
  }
  if (invoices.items.length > 0) {
    const rows = invoices.items.map((inv, i) => invoiceRow(inv, `${listId}-i${i}`));
    if (invoices.total > invoices.items.length) {
      rows.push(
        invoices.of
          ? {
              kind: "named",
              id: `${listId}-i-all`,
              to: { name: "admin-customer-invoices", params: { slug: invoices.of.slug } },
              icon: "three-dots",
              keypath: "search.allInvoicesFor",
              name: invoices.of.name,
              n: invoices.total,
            }
          : {
              kind: "line",
              id: `${listId}-i-all`,
              to: { name: "admin-invoices", query: { q: f.q, when: "any-time" } },
              icon: "three-dots",
              words: t("search.allInvoices", { n: count(invoices.total), q: f.q }),
            },
      );
    }
    groups.push({ id: "invoices", heading: heading(t("search.invoices"), invoices), rows });
  }
  if (quotes.items.length > 0) {
    const rows = quotes.items.map((qt, i) => quoteRow(qt, `${listId}-q${i}`));
    if (quotes.total > quotes.items.length) {
      rows.push({
        kind: "line",
        id: `${listId}-q-all`,
        to: { name: "admin-quotes", query: { q: f.q, when: "any-time" } },
        icon: "three-dots",
        words: t("search.allQuotes", { n: count(quotes.total), q: f.q }),
      });
    }
    groups.push({ id: "quotes", heading: heading(t("search.quotes"), quotes), rows });
  }
  if (payments.items.length > 0 || tries.items.length > 0) {
    const rows = payments.items.map((p, i) => paymentRow(p, `${listId}-p${i}`));
    rows.push(...tries.items.map((tr, i) => tryRow(tr, `${listId}-t${i}`)));
    if (payments.total > payments.items.length) {
      rows.push({
        kind: "line",
        id: `${listId}-p-all`,
        to: { name: "admin-payments", query: { q: f.q, when: "any-time" } },
        icon: "three-dots",
        words: t("search.allPayments", { n: count(payments.total), q: f.q }),
      });
    }
    const both = { total: payments.total + tries.total, items: [...payments.items, ...tries.items] };
    groups.push({ id: "payments", heading: heading(t("search.payments"), both), rows });
  }
  if (subscriptions.items.length > 0) {
    const rows = subscriptions.items.map((s, i) => subscriptionRow(s, `${listId}-r${i}`));
    if (subscriptions.total > subscriptions.items.length) {
      rows.push({
        kind: "line",
        id: `${listId}-r-all`,
        to: { name: "admin-subscriptions", query: { q: f.q } },
        icon: "three-dots",
        words: t("search.allSubscriptions", { n: count(subscriptions.total), q: f.q }),
      });
    }
    groups.push({ id: "subscriptions", heading: heading(t("search.subscriptions"), subscriptions), rows });
  }
  const first = customers.items[0];
  const doing: Row[] = declinedRows(f.data);
  if (first && session.can("documents.write")) {
    doing.push({
      kind: "named",
      id: `${listId}-d-invoice`,
      to: { name: "admin-invoice-new", query: { customer: first.slug } },
      icon: "plus-lg",
      keypath: "search.newInvoiceFor",
      name: first.name,
    });
  }
  if (first && session.can("payments.record")) {
    doing.push({
      kind: "named",
      id: `${listId}-d-payment`,
      to: { name: "admin-payment-new", query: { customer: first.slug } },
      icon: "cash-coin",
      keypath: "search.paymentFrom",
      name: first.name,
    });
  }
  if (first && session.can("customers.view_as")) {
    doing.push({
      kind: "named",
      id: `${listId}-d-view`,
      act: () => void viewing.open(first.slug),
      icon: "eye",
      keypath: "search.viewAs",
      name: first.name,
    });
  }
  if (doing.length > 0) {
    groups.push({ id: "do", heading: t("search.doSomething"), rows: doing });
  }
  if (suggestion) {
    groups.push({ id: "nearest", heading: t("search.didYouMean"), rows: [customerRow(suggestion, `${listId}-s`)] });
  }
  return groups;
});

// DECLINED are the states autopay leaves an invoice in once the bank declined its try at it: it tries again, or it made
// its last and kept the invoice due or marked it uncollectible.
const DECLINED = ["retrying", "kept_due", "uncollectible"];

// declinedOf is the one invoice found when Do something offers what to do about autopay's declines at it, as the
// drawing's number does: one still owed that the bank declined autopay's try at, for a role that may try it now while
// autopay is retrying it or ask for a new card; but not while its own page or one of its tries' is open, which offers
// both itself and would not show what came of either done from here.
function declinedOf(f: Found): InvoiceHit | null {
  const inv = f.invoices.total === 1 ? f.invoices.items[0] : undefined;
  if (!inv || (inv.status !== "due" && inv.status !== "overdue") || !DECLINED.includes(inv.autopay)) {
    return null;
  }
  const here = route.name === "admin-invoice" ? route.params.number : route.params.invoice;
  if ((route.name === "admin-invoice" || route.name === "admin-payment-try") && here === inv.number) {
    return null;
  }
  const may = (inv.autopay === "retrying" && session.can("payments.charge")) || session.can("autopay.turn_on");
  return may ? inv : null;
}

// declinedRows are what Do something offers about the invoice declinedOf finds, once its tries are read, as the
// drawing's: Try now while autopay is retrying it and has a card, bank account or PayPal account to charge, with what
// it charges and the fee the method adds; and Ask for a new card, which emails the customer's contact, or the customer
// when they name none, worded for what autopay could not charge (asks).
function declinedRows(f: Found): Row[] {
  const inv = declinedOf(f);
  const a = declined.value;
  if (!inv || !a || a.invoice !== inv.number) {
    return [];
  }
  const rows: Row[] = [];
  if (a.state === "retrying" && a.method && session.can("payments.charge")) {
    const said = { method: autopayWords.method(a.method), amount: words.amount(a.amount, inv.currency) };
    rows.push({
      kind: "line",
      id: `${listId}-d-try`,
      act: () => void tryAgain(a.invoice),
      icon: "arrow-repeat",
      words: t(
        a.method.method === "bank_account"
          ? "search.tryBankAgain"
          : a.method.method === "paypal"
            ? "search.tryPayPalAgain"
            : "search.tryCardAgain",
      ),
      sub: t(
        a.fee > 0
          ? a.method.method === "paypal"
            ? "search.tryAgainPayPalFee"
            : "search.tryAgainFee"
          : "search.tryAgainSub",
        said,
      ),
    });
  }
  if (DECLINED.includes(a.state) && session.can("autopay.turn_on")) {
    const contact = a.contact || a.customer.name;
    const failed = triesWords.failed(a);
    rows.push({
      kind: "line",
      id: `${listId}-d-ask`,
      act: () => void askFor(a.invoice, contact, failed),
      icon: "envelope",
      ...asks(contact, failed),
    });
  }
  return rows;
}

// asks is what the row that asks for another says, by what autopay could not charge: a new card, as drawn, another bank
// account, or that the PayPal account, named by its address as the emails name it, be updated; or, after a try the
// bank, or PayPal, wanted the customer to approve, which leaves the invoice theirs to pay, that they pay it.
function asks(contact: string, failed: Failed): { words: string; sub: string } {
  if (failed.code === APPROVE) {
    return { words: t("search.askToPay", { contact }), sub: t("search.askToPaySub") };
  }
  if (failed.method === "paypal") {
    return {
      words: t("search.askPayPal", { contact, what: triesWords.what(failed) }),
      sub: t("search.askPayPalSub"),
    };
  }
  return failed.method === "bank_account"
    ? { words: t("search.askBank", { contact }), sub: t("search.askBankSub") }
    : { words: t("search.askCard", { contact }), sub: t("search.askCardSub") };
}

// Where autopay is with the invoice declinedOf finds is read as it is found, once while the same one is found as more
// is typed, so that Do something does not flicker; a read that fails leaves Do something without it.
let declinedRead: { number: string; controller: AbortController } | null = null;
watch(found, async (now) => {
  const inv = now ? declinedOf(now.data) : null;
  if (inv && declinedRead?.number === inv.number) {
    return;
  }
  declinedRead?.controller.abort();
  declinedRead = null;
  declined.value = null;
  if (!inv) {
    return;
  }
  const read = { number: inv.number, controller: new AbortController() };
  declinedRead = read;
  try {
    const a = await getInvoiceTries(inv.number, read.controller.signal);
    if (declinedRead === read) {
      declined.value = a;
    }
  } catch {
    // Do something offers the rest without it.
  }
});

// Try now and Ask for a new card, done from Do something once the box has closed: each opens the invoice afterwards,
// where its tries and its history say what came of it, Try now whichever way the try went, as a try counts either way.
// The box is in the frame round every page, so it is still there once the person has gone on from the page they opened
// it over: they are left where they went, as a page leaves them (usePageRouter). What went wrong is said in a toast, as
// the box that would say it is gone.
const acting = ref("");
let over = "";
const autopayActions = useAutopayActions(
  () => acting.value,
  async () => {
    if (route.path === over) {
      await router.push({ name: "admin-invoice", params: { number: acting.value } });
    }
  },
);
function act(number: string): void {
  acting.value = number;
  over = route.path;
}
async function tryAgain(number: string): Promise<void> {
  act(number);
  if (!(await autopayActions.trying.run())) {
    toasts.error(autopayActions.trying.error.value);
  }
}
async function askFor(number: string, contact: string, failed: Failed): Promise<void> {
  act(number);
  if (!(await autopayActions.asking.run(contact, failed))) {
    toasts.error(autopayActions.asking.error.value);
  }
}

// Nothing matches only when every group the results show came back empty: the customers, invoices, quotes, payments
// with autopay's tries, and subscriptions. Do something is offered for what was found, so it is no group of its own.
const nothing = computed(() => {
  const d = found.value?.data;
  return (
    d !== undefined &&
    [d.customers, d.invoices, d.quotes, d.payments, d.tries, d.subscriptions].every((g) => g.total === 0)
  );
});
const groups = computed<Group[]>(() => (failure.value ? [] : found.value ? results.value : idle.value));
const options = computed(() => groups.value.flatMap((g) => g.rows).filter((r) => r.to || r.act));
const chosen = ref(0);
const chosenId = computed(() => options.value[chosen.value]?.id);
watch(options, () => (chosen.value = 0));

// A customer found is told apart by their contact and email, with what they owe beside them; one opened lately, as the
// drawing has it, by their contact and what they owe, and is badged when archived since.
function customerSub(c: CustomerHit, wasOpened: boolean): string {
  const owes = c.owed.length > 0 ? t("search.owed", { amount: owed(c.owed) }) : "";
  return (wasOpened ? [c.contact || c.email, owes] : [c.contact, c.email]).filter((w) => w !== "").join(" · ");
}

// An invoice owing says what is left to pay of it and when it is due, or that autopay is retrying it, and when it tries
// next, though not for one opened lately, as the drawing has it; one paid, what it came to and the day it was paid; a
// draft or a void invoice, what it comes to.
function invoiceSub(inv: InvoiceHit, wasOpened: boolean): string {
  if (inv.status === "due" || inv.status === "overdue") {
    const left = words.amount(inv.balance, inv.currency);
    if (inv.autopay === "retrying") {
      const day = wasOpened ? "" : inv.next_try;
      return `${left} · ${day ? t("search.retryingNext", { day: calendarDay(day) }) : t("search.retrying")}`;
    }
    return `${left} · ${t("search.due", { day: calendarDay(inv.due_on) })}`;
  }
  const total = words.amount(inv.total, inv.currency);
  return inv.status === "paid" && inv.paid_on
    ? `${total} · ${t("search.paid", { day: calendarDay(inv.paid_on) })}`
    : total;
}

// What a quote comes to once and, when it bills any, every month: "$4,050.00 once, then $150.00 a month"; one opened
// lately, what it comes to once, as the drawing has it.
function quoteSub(qt: QuoteHit, wasOpened: boolean): string {
  const once = words.amount(qt.total, qt.currency);
  return qt.monthly_total > 0 && !wasOpened
    ? t("search.quoteSub", { once, monthly: words.amount(qt.monthly_total, qt.currency) })
    : t("search.quoteOnce", { once });
}

// What a subscription bills and how often, and its next run, or for one cancelled the day it ends: "$950.00 a month ·
// next Jan 1, 2027". One with no run to come says neither.
function subscriptionSub(s: SubscriptionHit): string {
  const when = s.cancelled
    ? t("search.ends", { day: calendarDay(s.cancelled.ends_on) })
    : s.next_run_on
      ? t("search.next", { day: calendarDay(s.next_run_on) })
      : "";
  return [subWords.amountPer(s.amount, s.currency, s), when].filter((w) => w !== "").join(" · ");
}

// The invoices a payment paid, as a sentence lists them, each number apart for its marks.
const listed = (numbers: string[]) => new Intl.ListFormat(locale.value, { type: "conjunction" }).formatToParts(numbers);

// How a payment came, as its list says it, and its reference beside that when the words do not name it already (a bank
// transfer's), since what was typed may be found in it; and for a payment online found by the provider's ID for it
// (Stripe's or PayPal's), the ID, for its marks to say why it was found. A bank payment still clearing says only that,
// and since when, as the drawing's does.
function paymentHow(p: PaymentHit): string[] {
  if (p.status === "pending") {
    return [];
  }
  const how = payWords.how(p);
  const said = p.reference && !how.includes(p.reference) ? [how, p.reference] : [how];
  const typed = q.value.trim().toLowerCase();
  const id = [p.provider_charge, p.provider_payment].find((ref) => typed && ref.toLowerCase().includes(typed));
  return id ? [...said, id] : said;
}

// How a try of autopay's was made, when, and what the bank said: "Visa ••5100 · Dec 5 · Declined. Your card has
// insufficient funds."
function trySub(tr: TryHit): string {
  const how = payWords.how({ method: tr.method, reference: "", card: tr.card, bank: tr.bank, last4: tr.last4 });
  const said = tr.reason ? t("search.declined", { reason: tr.reason }) : t("search.declinedBare");
  return [how, shortDay(tr.at), said].join(" · ");
}

// The day a payment came in, or for one still clearing, since when it has been: "clearing since Dec 4".
function paymentDay(p: PaymentHit): string {
  const day = calendarDay(p.received_on);
  return p.status === "pending" ? t("search.clearingSince", { day }) : day;
}

// Searching. Each search is numbered, so that one answered late, after a later one, is not shown over it, and calls off
// the one before, which nobody waits for any more.
let timer: ReturnType<typeof setTimeout> | undefined;
let asking = 0;
let controller: AbortController | null = null;
function stop(): void {
  clearTimeout(timer);
  asking++;
  controller?.abort();
  controller = null;
}
watch(typed, (now) => {
  const text = now.trim();
  stop();
  if (text === "") {
    found.value = null;
    failure.value = "";
    return;
  }
  timer = setTimeout(() => void look(text), WAIT);
});
async function look(text: string): Promise<void> {
  const n = ++asking;
  controller = new AbortController();
  try {
    const data = await search(text, controller.signal);
    if (n === asking) {
      found.value = { q: text, data };
      failure.value = "";
    }
  } catch (e) {
    if (n === asking) {
      found.value = null;
      failure.value = errorMessage(e);
    }
  }
}

// What was opened lately, as each is now, asked again each time the box opens; until the answer comes it shows what it
// had, and a question that fails leaves it so.
async function readLately(): Promise<void> {
  const refs = recent.read();
  if (refs.length === 0) {
    lately.value = [];
    return;
  }
  try {
    lately.value = await opened(refs);
  } catch {
    // The rest of the box works without it.
  }
}

// What is clearing is what Payments' Clearing tab counts, which its list answers with; one payment of it is asked for,
// as only the count and the sums are shown here. A role that may not see the payments is not told.
async function readClearing(): Promise<void> {
  if (!session.can("customers.read")) {
    return;
  }
  try {
    const page = await getPayments({ show: "pending", limit: 1 });
    clearing.value = { count: page.clearing_count, sums: page.clearing };
  } catch {
    // The rest of the box works without it.
  }
}

// The subscriptions autopay is failing for are what Subscriptions' Failing tab counts, whose list answers with them and
// the one tried next; one subscription of it is asked for, as only those are shown here. A role that may not see the
// subscriptions is not told.
async function readFailing(): Promise<void> {
  if (!session.can("customers.read")) {
    return;
  }
  try {
    const page = await getSubscriptions({ failing: "1", limit: 1 });
    const soonest = page.figures.soonest;
    failingAutopay.value = {
      count: page.figures.failing,
      customer: soonest?.customer ?? "",
      next: soonest?.next ?? "",
    };
  } catch {
    // The rest of the box works without it.
  }
}

// The keys the field keeps for the list. A key pressed while a word is being composed (an accent, a character of a
// script typed in parts) is the composing's.
const field = useTemplateRef<HTMLInputElement>("field");
function keyed(event: KeyboardEvent): void {
  if (event.isComposing) {
    return;
  }
  const n = options.value.length;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    if (n > 0) {
      chosen.value = (chosen.value + (event.key === "ArrowDown" ? 1 : n - 1)) % n;
      void nextTick(() => document.getElementById(chosenId.value!)?.scrollIntoView?.({ block: "nearest" }));
    }
  } else if (event.key === "Enter") {
    event.preventDefault();
    const row = options.value[chosen.value];
    if (row) {
      activate(row);
    }
  }
}

// activate opens what a row leads to, or does what it does, and closes the box.
function activate(row: Row): void {
  open.value = false;
  if (row.to) {
    void router.push(row.to);
  } else {
    row.act!();
  }
}

// The window itself. It opens and closes with open, and a page changed under it closes it. Closed without going
// anywhere, it gives the focus back to what had it, as a menu does; a page opened from it takes the focus itself
// (router/behaviour.ts). The rail's count of overdue invoices is asked again as it opens, what is clearing, and what
// autopay is failing for, so that Go to says what is overdue, clearing and failing today.
const el = useTemplateRef<HTMLElement>("el");
let modal: Modal | null = null;
let before: Element | null = null;
function opening(): void {
  before = document.activeElement;
  modal?.show();
  void readLately();
  void overdue.load();
  void readClearing();
  void readFailing();
}
function shown(): void {
  field.value?.focus();
}
function hidden(): void {
  open.value = false;
  typed.value = "";
  if (before instanceof HTMLElement && before.isConnected) {
    before.focus();
  }
  before = null;
}
onMounted(() => {
  const node = el.value!;
  modal = new Modal(node);
  node.addEventListener("shown.bs.modal", shown);
  node.addEventListener("hidden.bs.modal", hidden);
  if (open.value) {
    opening();
  }
});
watch(open, (value) => (value ? opening() : modal?.hide()));
watch(
  () => route.fullPath,
  () => (open.value = false),
);

// Admin's frame going (signing out) takes the box with it. Bootstrap tidies up after a window it closes, not one taken
// away, so what it put on the page for an open one goes here, as BaseModal does.
onBeforeUnmount(() => {
  stop();
  const node = el.value;
  node?.removeEventListener("shown.bs.modal", shown);
  node?.removeEventListener("hidden.bs.modal", hidden);
  modal?.dispose();
  modal = null;
  if (node?.classList.contains("show")) {
    document.querySelectorAll(".modal-backdrop").forEach((backdrop) => backdrop.remove());
    document.body.classList.remove("modal-open");
    document.body.style.removeProperty("overflow");
    document.body.style.removeProperty("padding-right");
  }
});
</script>

<template>
  <Teleport to="body">
    <div ref="el" class="modal bc-cmdk-modal" tabindex="-1" :aria-label="t('search.label')" aria-hidden="true">
      <div class="modal-dialog">
        <div class="modal-content bc-cmdk bc-admin-cmdk">
          <div class="bc-cmdk-in">
            <i class="bi bi-search" aria-hidden="true"></i>
            <input
              ref="field"
              v-model="typed"
              class="form-control border-0 shadow-none p-0 bg-transparent"
              role="combobox"
              aria-autocomplete="list"
              aria-expanded="true"
              :aria-controls="listId"
              :aria-activedescendant="chosenId"
              :aria-label="t('search.label')"
              :placeholder="t('search.field')"
              maxlength="100"
              autocomplete="off"
              spellcheck="false"
              @keydown="keyed"
            />
            <span class="bc-kbd flex-none d-none d-md-inline-block" aria-hidden="true">{{ t("search.esc") }}</span>
            <button
              type="button"
              class="btn-close flex-none d-md-none"
              data-bs-dismiss="modal"
              :aria-label="t('modal.close')"
            ></button>
          </div>
          <div class="bc-admin-cmdk-list">
            <p v-if="failure" class="small text-danger px-3 pt-3 pb-2 mb-0" role="alert">{{ failure }}</p>
            <div v-if="nothing" class="text-center px-4 pt-4 pb-3" role="status">
              <div class="fw-semibold">{{ t("search.nothing", { q }) }}</div>
              <div class="small text-body-secondary mt-1">{{ t("search.hint") }}</div>
            </div>
            <div :id="listId" role="listbox" :aria-label="t('search.results')">
              <div v-for="g in groups" :key="g.id" role="group" :aria-labelledby="`${listId}-${g.id}`">
                <h6 :id="`${listId}-${g.id}`" role="presentation">{{ g.heading }}</h6>
                <SearchHit
                  v-for="row in g.rows"
                  :id="row.id"
                  :key="row.id"
                  :on="row.id === chosenId"
                  :to="row.to"
                  :acts="Boolean(row.act)"
                  @followed="open = false"
                  @act="activate(row)"
                >
                  <template #lead>
                    <OrgTile v-if="row.kind === 'customer'" :name="row.customer.name" />
                    <span v-else-if="row.kind === 'invoice'" class="bc-org" aria-hidden="true"
                      ><i class="bi bi-receipt"></i
                    ></span>
                    <span v-else-if="row.kind === 'quote'" class="bc-org" aria-hidden="true"
                      ><i class="bi bi-file-earmark-text"></i
                    ></span>
                    <span v-else-if="row.kind === 'payment'" class="bc-org" aria-hidden="true"
                      ><i class="bi" :class="`bi-${payWords.icon(row.payment.method)}`"></i
                    ></span>
                    <span v-else-if="row.kind === 'subscription'" class="bc-org" aria-hidden="true"
                      ><i class="bi bi-arrow-repeat"></i
                    ></span>
                    <span v-else-if="row.kind === 'try'" class="bc-org" aria-hidden="true"
                      ><i class="bi" :class="`bi-${payWords.icon(row.tried.method)}`"></i
                    ></span>
                    <span v-else class="bc-org" aria-hidden="true"><i class="bi" :class="`bi-${row.icon}`"></i></span>
                  </template>

                  <MarkedText v-if="row.kind === 'customer'" :text="row.customer.name" :typed="q" />
                  <template v-else-if="row.kind === 'invoice'">
                    <template v-if="row.invoice.number"
                      ><MarkedText :text="row.invoice.number" :typed="q" /><template v-if="row.invoice.title">
                        · {{ row.invoice.title }}</template
                      ></template
                    >
                    <template v-else>{{ row.invoice.title || t("invoices.noNumber") }}</template>
                  </template>
                  <template v-else-if="row.kind === 'quote'"
                    ><MarkedText :text="row.quote.number" :typed="q" /><template v-if="row.quote.title">
                      · <MarkedText :text="row.quote.title" :typed="q" /></template
                  ></template>
                  <I18nT
                    v-else-if="row.kind === 'payment'"
                    :keypath="row.payment.invoices.length > 0 ? 'search.paymentFor' : 'search.payment'"
                    scope="global"
                  >
                    <template #number><MarkedText :text="row.payment.number" :typed="q" /></template>
                    <template #amount
                      ><MarkedText :text="payWords.amount(row.payment.amount, row.payment.currency)" :typed="q"
                    /></template>
                    <template #invoices
                      ><template v-for="(part, n) in listed(row.payment.invoices)" :key="n"
                        ><MarkedText v-if="part.type === 'element'" :text="part.value" :typed="q" /><template v-else>{{
                          part.value
                        }}</template></template
                      ></template
                    >
                  </I18nT>
                  <MarkedText v-else-if="row.kind === 'subscription'" :text="row.subscription.name" :typed="q" />
                  <I18nT v-else-if="row.kind === 'try'" keypath="search.tryFor" scope="global">
                    <template #n>{{ row.tried.attempt }}</template>
                    <template #invoice><MarkedText :text="row.tried.invoice" :typed="q" /></template>
                  </I18nT>
                  <template v-else-if="row.kind === 'line'">{{ row.words }}</template>
                  <I18nT v-else :keypath="row.keypath" scope="global">
                    <template #name><MarkedText :text="row.name" :typed="q" /></template>
                    <template #n>{{ count(row.n ?? 0) }}</template>
                  </I18nT>

                  <template v-if="row.kind === 'customer' && customerSub(row.customer, row.opened)" #sub>{{
                    customerSub(row.customer, row.opened)
                  }}</template>
                  <template v-else-if="row.kind === 'invoice'" #sub
                    ><MarkedText :text="row.invoice.customer.name" :typed="q" /> ·
                    {{ invoiceSub(row.invoice, row.opened) }}</template
                  >
                  <template v-else-if="row.kind === 'quote'" #sub
                    ><MarkedText :text="row.quote.customer.name" :typed="q" /> ·
                    {{ quoteSub(row.quote, row.opened) }}</template
                  >
                  <template v-else-if="row.kind === 'payment'" #sub
                    >{{ row.payment.customer.name
                    }}<template v-for="(how, n) in paymentHow(row.payment)" :key="n">
                      · <MarkedText :text="how" :typed="q"
                    /></template>
                    · {{ paymentDay(row.payment) }}</template
                  >
                  <template v-else-if="row.kind === 'subscription'" #sub
                    ><MarkedText :text="row.subscription.customer.name" :typed="q" /> ·
                    {{ subscriptionSub(row.subscription) }}</template
                  >
                  <template v-else-if="row.kind === 'try'" #sub>{{ trySub(row.tried) }}</template>
                  <template v-else-if="row.kind === 'line' && row.sub" #sub>{{ row.sub }}</template>

                  <template v-if="row.kind === 'customer' && row.customer.archived" #side>
                    <StatusBadge>{{ t("search.archived") }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'customer' && !row.opened && row.customer.owed.length > 0" #side>
                    <span class="small text-body-secondary text-nowrap">{{
                      t("search.owed", { amount: owed(row.customer.owed) })
                    }}</span>
                  </template>
                  <template v-else-if="row.kind === 'invoice'" #side>
                    <StatusBadge v-if="row.invoice.scheduled" tone="accent">{{
                      words.status("scheduled")
                    }}</StatusBadge>
                    <StatusBadge v-else :status="stamped(row.invoice.status)">{{
                      partPaid(row.invoice) ? words.status("partial") : words.status(row.invoice.status)
                    }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'quote'" #side>
                    <StatusBadge :status="quoteWords.stamp(row.quote.status)">{{
                      quoteWords.status(row.quote.status)
                    }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'payment'" #side>
                    <StatusBadge v-bind="payWords.badge(row.payment.status)">{{
                      payWords.status(row.payment.status)
                    }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'subscription'" #side>
                    <StatusBadge :tone="subWords.tone(standing(row.subscription))">{{
                      subWords.status(standing(row.subscription))
                    }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'try'" #side>
                    <StatusBadge v-bind="payWords.badge('failed')">{{ payWords.status("failed") }}</StatusBadge>
                  </template>
                  <template v-else-if="row.kind === 'line' && row.key" #side>
                    <span class="bc-kbd d-none d-md-inline-block" aria-hidden="true">{{ row.key }}</span>
                  </template>
                </SearchHit>
              </div>
            </div>
          </div>
          <div class="bc-cmdk-foot d-none d-md-flex">
            <span><span class="bc-kbd">↑</span> <span class="bc-kbd">↓</span> {{ t("search.move") }}</span>
            <span><span class="bc-kbd">↵</span> {{ t("search.open") }}</span>
            <span class="ms-auto d-none d-md-inline">{{ t("search.covers") }}</span>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>
