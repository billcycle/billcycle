<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, toRefs, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { getCustomer, type Customer } from "@/features/customers/api";
import { getChoices, type Line } from "@/features/invoices/api";
import AddLineMenu from "@/features/invoices/components/AddLineMenu.vue";
import LinesEditor from "@/features/invoices/components/LinesEditor.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { asked, blankRow, discountRow, productRow, readRow, rowOf, type Row } from "@/features/invoices/lines";
import { getAutopay, sendAutopayLink, type StaffAutopay } from "@/features/payments/api";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import type { Product } from "@/features/products/api";
import {
  createSubscription,
  getSubscription,
  saveSubscription,
  units,
  workOut,
  type Ends,
  type Run,
  type Subscription,
  type SubscriptionForm,
  type Unit,
  type Worked,
} from "@/features/subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, dayAndYear, longDay, monthName } from "@/utils/dates";
import { money } from "@/utils/money";
import { readUnits } from "@/utils/numbers";
import { keepTyped } from "@/utils/typed";
import { every } from "@/utils/ways";

// Setting up a subscription, at /subscriptions/new, or changing one, at /subscriptions/{id}/edit: who it bills and
// what for, the lines each of its invoices bills, how often it runs, from when to when, and whether each invoice is
// emailed on the day or made as a draft. What each invoice comes to and the next three runs are worked out by the
// server as the form is typed, so that what the page shows is what each run will do, to the cent and to the day.
//
// A new one starts on the first of next month, every month on the day it starts, on the terms new customers start
// with until a customer is chosen, whose terms it takes; /subscriptions/new?customer={slug}, as a customer's page leads
// here, starts with that customer chosen. The day of the month it runs on follows the day it starts until a day is
// typed in it, as an invoice's due day follows its terms.
//
// Until its first run, the customer and the day it starts can be changed; after, it bills the same customer for good,
// and the day it started is only shown, with how many invoices it issued this year. A change applies from the next
// run, as the page says beside the runs, where it says too that the customer's contact is emailed when the amount
// changes. One that has ended is kept as it ended: its form is shown but cannot be changed.
//
// What the runs need (the schedule, the terms and the lines complete enough to be worked out) is sent a moment after
// it changes. A part of the schedule left empty, as while a number is typed again, is worked out as it last was, and
// the runs wait until it is filled in. What the server refuses is said under the field it names until that field is
// changed.
//
// Charge by itself has autopay charge each invoice, which it can only while the customer's autopay is on or paused, as
// their autopay is read once they are chosen: it says the card or bank account autopay charges, the day, and who turned
// autopay on, and each of the next three says it is charged. A new subscription for a customer on autopay starts with
// it on, as the drawing has it; one being changed keeps what it was kept with. While autopay is off it is off, and says
// who can turn autopay on, and when it would charge. Autopay turned off since it was read is found out when the server
// refuses the save, which reads it again.
const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const toasts = usePageToasts(() => kept.value?.name ?? form.name);
const whyNot = useWhyNot();
const words = useSubscriptionWords();
const invoiceWords = useInvoiceWords();
const ids = {
  customer: useId(),
  customerHelp: useId(),
  name: useId(),
  nameHelp: useId(),
  every: useId(),
  starts: useId(),
  startedHelp: useId(),
  terms: useId(),
  ends: useId(),
  sendItself: useId(),
  sendHelp: useId(),
  chargeItself: useId(),
  chargeHelp: useId(),
  note: useId(),
};

// The subscription being changed, 0 for a new one until it is made.
const id = ref(route.name === "admin-subscription-edit" ? Number(route.params.id) : 0);
const editing = computed(() => id.value > 0);

const choices = useLoad(() => getChoices());
// The subscription as it was last kept, which the head says; null for a new one, and while it is read. Its page counts
// the invoices it issued this year.
const kept = ref<Subscription | null>(null);
const issuedThisYear = ref(0);
const loadError = ref("");
const ready = computed(() => choices.data.value !== null && (!editing.value || kept.value !== null));
// Once it has made an invoice its customer and start stay as they are; once ended, nothing changes.
const started = computed(() => kept.value !== null && kept.value.status !== "scheduled");
const ended = computed(() => kept.value?.status === "ended");

const form = reactive({
  customer: "",
  name: "",
  // How many units apart its runs are, as typed.
  everyCount: "1",
  everyUnit: "months" as Unit,
  // The day of the month typed, or "" while it follows the day it starts.
  onDay: "",
  startsOn: "",
  termsDays: 0,
  ends: "never" as Ends,
  endsOn: "",
  endsAfter: "",
  sendItself: true,
  chargeItself: false,
  note: "",
});
const rows = ref<Row[]>([]);
// typed is all that is typed in, the form with its lines, and take puts what the server kept of it in it, but for what
// has been typed since that was asked for (keepTyped).
const typed = reactive({ ...toRefs(form), rows });
let take = keepTyped(typed);
// The chosen customer, as their page has them: who each invoice goes to, and the currency it is priced in.
const chosen = ref<Customer | null>(null);
const customerError = ref("");

const currency = computed(
  () => chosen.value?.currency || kept.value?.currency || choices.data.value?.currency || "USD",
);

// whole is a number typed, or 0, which the server refuses with words saying what it takes, for anything else.
function whole(typed: string): number {
  const n = readUnits(typed, 0, locale.value) ?? 0;
  return n < 1_000_000 ? n : 0;
}

// ---- the day of the month, which follows the day it starts until one is typed
const startDay = computed(() => (form.startsOn ? String(Number(form.startsOn.slice(8, 10))) : ""));
const inMonths = computed(() => form.everyUnit === "months" || form.everyUnit === "years");
// What is typed in the field while it is being typed in, so that emptying it to type another day does not put the
// start's back under the cursor; it is shown again once the field is left.
const onDayTyping = ref<string | null>(null);
function typeOnDay(text: string): void {
  onDayTyping.value = text;
  const s = text.trim();
  form.onDay = s === "" || s === startDay.value ? "" : s;
}
const onDayShown = computed(() => form.onDay || startDay.value);

// firstOfNextMonth is the day a new subscription starts on, as the drawing has it.
function firstOfNextMonth(today: string): string {
  const [year, month] = today.split("-").map(Number);
  const next = new Date(Date.UTC(year!, month!, 1));
  return next.toISOString().slice(0, 10);
}

function startNew(): void {
  const c = choices.data.value!;
  Object.assign(form, { startsOn: firstOfNextMonth(c.today), termsDays: c.terms_days });
  rows.value = [blankRow(locale.value)];
  const asked = typeof route.query.customer === "string" ? route.query.customer : "";
  if (asked && c.customers.some((x) => x.slug === asked)) {
    void choose(asked);
  }
}

// fill puts a subscription in the form as it was kept, with what it was kept with as worked out until the server has
// worked it out again, and gives the fields that keep what has been typed since.
function fill(s: Subscription): string[] {
  kept.value = s;
  const lines = s.lines.map((l) => rowOf(l, s.currency, locale.value));
  const since = take({
    customer: s.customer.slug,
    name: s.name,
    everyCount: String(s.every_count),
    everyUnit: s.every_unit,
    onDay: s.on_day > 0 && s.on_day !== Number(s.starts_on.slice(8, 10)) ? String(s.on_day) : "",
    startsOn: s.starts_on,
    termsDays: s.terms_days,
    ends: s.ends,
    endsOn: s.ends_on ?? "",
    endsAfter: s.ends_after ? String(s.ends_after) : "",
    sendItself: s.send_itself,
    chargeItself: s.charge_itself,
    note: s.note,
    rows: lines.length > 0 ? lines : [blankRow(locale.value)],
  });
  if (!since.includes("rows")) {
    worked.value = { lines: s.lines.map((l) => l.amount), amount: s.amount, next: s.next };
    workedKeys.value = lines.map((r) => r.key);
    // Its next runs are those of the schedule it was kept with, which may be what has been typed in since.
    workedPlan.value = since.length === 0 ? JSON.stringify(plan.value) : "";
  }
  if (form.customer === s.customer.slug && chosen.value?.slug !== s.customer.slug) {
    chosen.value = null;
    autopay.value = null;
    void readCustomer(s.customer.slug);
    void readAutopay(s.customer.slug, false);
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

// choose is a customer chosen: their invoices are priced in their currency, on their terms, but for terms chosen while
// they were being read.
async function choose(slug: string): Promise<void> {
  form.customer = slug;
  chosen.value = null;
  autopay.value = null;
  if (!slug) {
    customerError.value = "";
    autopayError.value = "";
    form.chargeItself = false;
    return;
  }
  const takeTheirs = keepTyped(form);
  void readAutopay(slug, !editing.value);
  const c = await readCustomer(slug);
  if (c && form.customer === slug) {
    takeTheirs({ termsDays: c.terms_days });
  }
}

// ---- charging by itself
// The chosen customer's autopay, null until it has been read. Off, it turns Charge by itself off; on or paused, it
// turns it on for a new subscription (fresh).
const autopay = ref<StaffAutopay | null>(null);
const autopayError = ref("");
const autopayWords = useAutopayWords();
async function readAutopay(slug: string, fresh: boolean): Promise<void> {
  autopayError.value = "";
  try {
    const a = await getAutopay(slug);
    if (form.customer !== slug) {
      return;
    }
    autopay.value = a;
    if (a.status === "off") {
      form.chargeItself = false;
    } else if (fresh) {
      form.chargeItself = true;
    }
  } catch (e) {
    if (form.customer === slug) {
      autopayError.value = errorMessage(e);
    }
  }
}
// Off, while Settings let staff turn it on with a support code, a role that may is told it can, and Turn on with a
// support code opens the customer's Payment methods with its window open. Off, for a subscription already made that
// has not ended, the same role may Send them the link: an email that signs the contact in and opens the subscription in
// the portal, where they turn autopay on themselves.
const session = useAdminSessionStore();
const byCode = computed(() => autopay.value?.status === "off" && autopay.value.codes && session.can("autopay.turn_on"));
const byLink = computed(
  () => autopay.value?.status === "off" && editing.value && !ended.value && session.can("autopay.turn_on"),
);
const link = useAction(
  async () => {
    const sent = await sendAutopayLink(form.customer, id.value);
    toasts.success(t("subscriptions.editor.linkSent", { to: sent.sent_to }));
  },
  { seen: false },
);
// The method autopay charges, while it is on.
const charging = computed(() => (autopay.value?.status === "on" ? autopay.value.method : null));
const chargeLabel = computed(() =>
  charging.value
    ? t("subscriptions.editor.chargeTo", { method: autopayWords.method(charging.value) })
    : t("subscriptions.editor.chargeItself"),
);
// What the switch says under it, "" while the customer or their autopay is being read.
const chargeHelp = computed(() => {
  const a = autopay.value;
  const c = chosen.value;
  if (!form.customer) {
    return t("subscriptions.editor.chargeFirst");
  }
  if (!a || !c) {
    return "";
  }
  const who = autopayWords.who(c.contact, c.name);
  if (a.status === "off") {
    const day = autopayWords.day(a.charge_on, a.fixed, autopayWords.theCustomers());
    return t(byCode.value ? "subscriptions.editor.chargeOffCode" : "subscriptions.editor.chargeOff", {
      name: c.name,
      who,
      day,
    });
  }
  if (!a.method) {
    // Another like the one autopay is kept from would not mend it, so no way is named then.
    if (a.left_out) {
      return t("subscriptions.editor.chargePausedLeftOut", { who });
    }
    // A PayPal account is named among the ways only while the customer can save one.
    return a.kinds.includes("paypal")
      ? t("subscriptions.editor.chargePausedPayPal", { who })
      : t("subscriptions.editor.chargePaused", { who });
  }
  const said = {
    // The editor calls the day the customer's choice, as the drawing's help does, where the customer's page names them.
    day: autopayWords.day(a.charge_on, a.fixed, autopayWords.theCustomers()),
    contact: a.agreement?.agreed_by || c.contact.trim() || c.name,
  };
  const turned =
    a.agreement?.how === "support_code"
      ? t("subscriptions.editor.chargeHelpCode", said)
      : t("subscriptions.editor.chargeHelp", said);
  return `${turned} ${retried(a.retries)}`;
});

// retried is what the switch's help says of a declined charge, as drawn: the days after the first try that it is tried
// again, as Settings › Autopay & retries sets them, or that it is not.
function retried(days: number[]): string {
  const last = days.at(-1);
  if (last === undefined) {
    return t("subscriptions.editor.notRetried");
  }
  const list = t("subscriptions.editor.retryDays", { list: every(days.map(String)) }, last);
  return t("subscriptions.editor.retried", { days: list });
}

// The customers it can bill, with its own among them when they are archived, so that the field says who it is.
const customers = computed(() => {
  const offered = choices.data.value?.customers ?? [];
  const own = kept.value?.customer;
  return own && !offered.some((c) => c.slug === own.slug) ? [own, ...offered] : offered;
});
// The terms offered, with its own among them when the list has not got it.
const terms = computed(() => {
  const days = [...(choices.data.value?.terms ?? [])];
  if (!days.includes(form.termsDays)) {
    days.push(form.termsDays);
    days.sort((a, b) => a - b);
  }
  return days;
});

// ---- what each invoice comes to, and the next three runs, worked out as the form is typed
const worked = ref<Worked | null>(null);
// The rows the amounts were worked out for, by their keys, in the order they were sent, and the schedule the runs were.
const workedKeys = ref<number[]>([]);
const workedPlan = ref("");

// plan is the schedule as the server reads it, with the terms, which say when each run's invoice is due; null while a
// part of it is empty. One that has made an invoice runs next on its next run, from which its runs are worked out, the
// invoices it made counting against an end after so many.
const plan = computed(() => {
  const from = started.value ? (kept.value?.next_run_on ?? "") : form.startsOn;
  if (
    !from ||
    form.everyCount.trim() === "" ||
    (inMonths.value && onDayShown.value === "") ||
    (form.ends === "on" && !form.endsOn) ||
    (form.ends === "after" && form.endsAfter.trim() === "")
  ) {
    return null;
  }
  return {
    every_count: whole(form.everyCount),
    every_unit: form.everyUnit,
    on_day: inMonths.value ? whole(onDayShown.value) : 0,
    starts_on: from,
    terms_days: form.termsDays,
    ends: form.ends,
    ends_on: form.ends === "on" ? form.endsOn : "",
    ends_after: form.ends === "after" ? whole(form.endsAfter) : 0,
    made: started.value ? (kept.value?.runs ?? 0) : 0,
  };
});
// The schedule as it last could be read, which the lines are worked out with while a part of it is empty.
const lastPlan = ref<NonNullable<typeof plan.value> | null>(null);
watch(
  plan,
  (p) => {
    if (p) {
      lastPlan.value = p;
    }
  },
  { immediate: true },
);

// What each line comes to, as last worked out. A line with nothing typed on it comes to nothing; one that cannot be
// worked out yet is a dash until it can.
const amounts = computed(() =>
  rows.value.map((r) => {
    const at = workedKeys.value.indexOf(r.key);
    if (at >= 0 && worked.value) {
      return worked.value.lines[at] ?? null;
    }
    return r.kind === "item" && readRow(r, currency.value, locale.value).blank ? 0 : null;
  }),
);
const amount = computed(() => worked.value?.amount ?? 0);
// The runs as worked out, while the schedule is still what they were worked out from; null while they wait.
const runs = computed<Run[] | null>(() =>
  plan.value && worked.value && workedPlan.value === JSON.stringify(plan.value) ? worked.value.next : null,
);

// What the runs need, and nothing else: who it bills, its name, whether it sends itself and its note change none of
// them.
const toWorkOut = computed(() => {
  const p = plan.value ?? lastPlan.value;
  if (!ready.value || !p) {
    return null;
  }
  const a = asked(rows.value, currency.value, locale.value);
  const sent: SubscriptionForm = {
    customer: "",
    name: "",
    send_itself: false,
    charge_itself: false,
    note: "",
    lines: a.lines,
    ...p,
  };
  return { form: sent, keys: a.rows.map((i) => rows.value[i]!.key), plan: JSON.stringify(p) };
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
      workedPlan.value = ask.plan;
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

// ---- adding lines
const editor = useTemplateRef<InstanceType<typeof LinesEditor>>("editor");
// A product fills in the empty line at the foot, as a new one's first is, or else a line of its own.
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
    case "name":
      return form.name;
    case "every_count":
      return form.everyCount;
    case "every_unit":
      return form.everyUnit;
    case "on_day":
      return onDayShown.value;
    case "starts_on":
      return form.startsOn;
    case "terms_days":
      return String(form.termsDays);
    case "ends":
      return form.ends;
    case "ends_on":
      return form.endsOn;
    case "ends_after":
      return form.endsAfter;
    case "lines":
      return JSON.stringify(rows.value);
    case "note":
      return form.note;
    default:
      return "";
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
  "name",
  "every_count",
  "every_unit",
  "on_day",
  "starts_on",
  "terms_days",
  "ends",
  "ends_on",
  "ends_after",
  "lines",
  "line",
  "note",
]);
const formError = computed(() => {
  const r = standing(saveRefusal.value);
  return r && !FIELDS.has(r.field) ? r.message : "";
});
const workError = computed(() => {
  const r = standing(workRefusal.value);
  return r && !FIELDS.has(r.field) ? r.message : "";
});
// The schedule's refusals, under the row of fields they are about.
const everyError = computed(() => fieldError("every_count") || fieldError("every_unit") || fieldError("on_day"));
const endsError = computed(() => fieldError("ends") || fieldError("ends_on") || fieldError("ends_after"));

// ---- saving
const busy = ref(false);
function sent(lines: Line[]): SubscriptionForm {
  return {
    customer: form.customer,
    name: form.name,
    lines,
    every_count: whole(form.everyCount),
    every_unit: form.everyUnit,
    on_day: inMonths.value ? whole(onDayShown.value) : 0,
    starts_on: form.startsOn,
    terms_days: form.termsDays,
    ends: form.ends,
    ends_on: form.ends === "on" ? form.endsOn : "",
    ends_after: form.ends === "after" ? whole(form.endsAfter) : 0,
    send_itself: form.sendItself,
    charge_itself: form.chargeItself,
    note: form.note,
    made: kept.value?.runs ?? 0,
  };
}

// save keeps the subscription and goes to its page, unless more has been typed since it was asked for: that is still to
// be saved, so the editor stays with it, and says why. It is then the subscription's own, for one just made too, which
// another save changes. A number on a line that cannot be read is said under it already, and the save waits until it is
// changed.
async function save(): Promise<void> {
  const read = rows.value.map((r) => readRow(r, currency.value, locale.value));
  if (busy.value || !ready.value || ended.value || read.some((r) => r.unread.length > 0)) {
    return;
  }
  busy.value = true;
  saveRefusal.value = null;
  const keys = rows.value.map((r) => r.key);
  take = keepTyped(typed);
  const making = !editing.value;
  try {
    const out = sent(read.map((r) => r.line));
    const done = making ? await createSubscription(out) : await saveSubscription(id.value, out);
    const more = fill(done).length > 0;
    toasts.success(
      t(making ? "subscriptions.editor.made" : "subscriptions.editor.saved"),
      more ? t("toasts.typedSince") : undefined,
    );
    if (!more) {
      await router.push({ name: "admin-subscription", params: { id: String(done.id) } });
      return;
    }
    id.value = done.id;
    if (making) {
      await router.become({ name: "admin-subscription-edit", params: { id: String(done.id) } });
    }
  } catch (e) {
    whyNot(e);
    saveRefusal.value = refusalOf(e, keys);
    // Autopay was turned off since it was read: what the switch can be is read again.
    if (isRefusal(e, "autopay_off")) {
      void readAutopay(form.customer, false);
    }
  } finally {
    busy.value = false;
  }
}

// ---- what the page says
const heading = computed(() => (editing.value ? (kept.value?.name ?? "") : t("subscriptions.newTitle")));
usePageTitle(heading);
usePageCrumb(() => (editing.value ? (kept.value?.customer.name ?? "") : t("subscriptions.editor.newCrumb")));
const back = computed(() =>
  editing.value ? { name: "admin-subscription", params: { id: String(id.value) } } : { name: "admin-subscriptions" },
);

// The lines card's example of {month} and {year} filled in, from its first run.
const example = computed(() => {
  const first = runs.value?.[0]?.on || form.startsOn || choices.data.value?.today || "";
  return first ? `${monthName(first)} ${first.slice(0, 4)}` : "";
});

// Who each invoice is emailed to, as Send by itself says it: the one address, or how many.
const recipients = computed(() => {
  const to = chosen.value?.send_to ?? [];
  return to.length > 1 ? t("subscriptions.editor.recipients", { n: to.length }, to.length) : (to[0] ?? "");
});
// What a run does, under its day: charged to the method autopay charges, emailed to the customer's contact, due on its
// terms, or made as a draft.
function what(run: Run): string {
  const c = chosen.value;
  if (!c) {
    return form.sendItself
      ? t("subscriptions.editor.issuedAndEmailed")
      : t("subscriptions.editor.madeAsDraftNoCustomer");
  }
  if (form.chargeItself && charging.value) {
    return t("subscriptions.editor.chargedTo", { method: autopayWords.method(charging.value) });
  }
  const date = calendarDay(run.due_on);
  return form.sendItself
    ? t("subscriptions.editor.emailedTo", { who: c.contact || c.send_to[0] || c.name, date })
    : t("subscriptions.editor.madeAsDraft", { date });
}

// ---- reading what the page needs
// This runs as the page is set up, so it comes after everything it touches.
async function start(): Promise<void> {
  await choices.load();
  if (!editing.value) {
    if (choices.data.value) {
      startNew();
    }
    return;
  }
  try {
    // A subscription nobody has is the not-found page, at the address asked for.
    const s = await router.orNotFound(getSubscription(id.value));
    if (s) {
      issuedThisYear.value = s.this_year.count;
      fill(s);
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
      <StatusBadge v-if="kept" :tone="words.tone(kept.status)">{{ words.status(kept.status) }}</StatusBadge>
    </template>
    <template #sub>
      <I18nT v-if="kept" keypath="subscriptions.editor.editSub" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: kept.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ kept.customer.name }}</RouterLink
          >
        </template>
        <template #amount>{{ words.amountPer(kept.amount, kept.currency, kept) }}</template>
      </I18nT>
      <template v-else-if="!editing">{{ t("subscriptions.editor.newSub") }}</template>
    </template>
    <template #actions>
      <RouterLink :to="back" class="btn btn-outline-secondary">{{ t("subscriptions.editor.cancel") }}</RouterLink>
      <button v-if="!ended" type="button" class="btn btn-primary" :disabled="!ready || busy" @click="save">
        {{ editing ? t("subscriptions.editor.saveChanges") : t("subscriptions.editor.saveNew") }}
      </button>
    </template>
  </PageHead>

  <div v-if="loadError || choices.error.value" class="alert alert-danger" role="alert">
    {{ loadError || choices.error.value }}
  </div>
  <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
  <div v-if="ended" class="alert alert-secondary d-flex gap-2 align-items-start" role="status">
    <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ t("subscriptions.editor.ended") }}</div>
  </div>

  <form v-if="ready && choices.data.value" novalidate @submit.prevent="save">
    <fieldset :disabled="ended" class="d-grid gap-4">
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("subscriptions.editor.customerCard") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <div class="row g-3">
            <div class="col-md-6">
              <label class="form-label" :for="ids.customer">
                {{ t("subscriptions.editor.customer") }} <span class="text-danger" aria-hidden="true">*</span>
              </label>
              <select
                :id="ids.customer"
                :value="form.customer"
                class="form-select"
                :class="{ 'is-invalid': fieldError('customer') || customerError }"
                required
                :disabled="started"
                :aria-describedby="started ? ids.customerHelp : undefined"
                @change="choose(($event.target as HTMLSelectElement).value)"
              >
                <option value="">{{ t("subscriptions.editor.chooseCustomer") }}</option>
                <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
              </select>
              <div v-if="fieldError('customer') || customerError" class="invalid-feedback">
                {{ fieldError("customer") || customerError }}
              </div>
              <div v-if="started" :id="ids.customerHelp" class="form-text">
                {{ t("subscriptions.editor.sameCustomer") }}
              </div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.name">{{ t("subscriptions.editor.name") }}</label>
              <input
                :id="ids.name"
                v-model="form.name"
                class="form-control"
                :class="{ 'is-invalid': fieldError('name') }"
                :placeholder="t('subscriptions.editor.namePlaceholder')"
                autocomplete="off"
                :aria-describedby="ids.nameHelp"
              />
              <div v-if="fieldError('name')" class="invalid-feedback">{{ fieldError("name") }}</div>
              <div :id="ids.nameHelp" class="form-text">{{ t("subscriptions.editor.nameHelp") }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("subscriptions.editor.lines") }}</h2>
            <p class="bc-sub">
              {{ t("subscriptions.editor.linesSub", { month: "{month}", year: "{year}", example }) }}
            </p>
          </div>
        </div>
        <LinesEditor ref="editor" v-model:rows="rows" :amounts="amounts" :currency="currency" :error-of="lineError" />
        <div class="d-flex flex-wrap align-items-start gap-3 border-top bc-admin-strip">
          <div class="d-flex flex-wrap align-items-center gap-2">
            <AddLineMenu :currency="currency" @product="addProduct" @discount="addDiscount" @blank="addBlank" />
          </div>
          <div class="ms-auto bc-admin-totals">
            <div class="bc-row-line">
              <span class="text-body-secondary"
                ><b class="text-body">{{ t("subscriptions.editor.eachInvoice") }}</b></span
              >
              <span class="text-end"
                ><b class="bc-money">{{ money(amount, currency, locale) }}</b></span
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
                <h2>{{ t("subscriptions.editor.schedule") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div class="row g-3">
                <div class="col-12">
                  <label class="form-label" :for="ids.every">{{ t("subscriptions.editor.every") }}</label>
                  <div class="d-flex flex-wrap gap-2 bc-admin-every">
                    <div class="input-group" style="width: 230px">
                      <input
                        :id="ids.every"
                        v-model="form.everyCount"
                        class="form-control text-end"
                        :class="{ 'is-invalid': fieldError('every_count') }"
                        inputmode="numeric"
                        autocomplete="off"
                        :aria-label="t('subscriptions.editor.howMany')"
                      />
                      <select
                        v-model="form.everyUnit"
                        class="form-select"
                        :class="{ 'is-invalid': fieldError('every_unit') }"
                        :aria-label="t('subscriptions.editor.unit')"
                      >
                        <option v-for="u in units" :key="u" :value="u">
                          {{ t(`subscriptions.editor.units.${u}`) }}
                        </option>
                      </select>
                    </div>
                    <div v-if="inMonths" class="input-group" style="width: 170px">
                      <span class="input-group-text">{{ t("subscriptions.editor.onDay") }}</span>
                      <input
                        :value="onDayTyping ?? onDayShown"
                        class="form-control text-end"
                        :class="{ 'is-invalid': fieldError('on_day') }"
                        inputmode="numeric"
                        autocomplete="off"
                        :aria-label="t('subscriptions.editor.dayOfMonth')"
                        @input="typeOnDay(($event.target as HTMLInputElement).value)"
                        @blur="onDayTyping = null"
                      />
                    </div>
                  </div>
                  <div v-if="everyError" class="invalid-feedback d-block">{{ everyError }}</div>
                </div>
                <div class="col-md-6">
                  <template v-if="started && kept">
                    <label class="form-label" :for="ids.starts">{{ t("subscriptions.editor.started") }}</label>
                    <input
                      :id="ids.starts"
                      :value="dayAndYear(kept.starts_on)"
                      class="form-control bg-body-tertiary"
                      readonly
                      :aria-describedby="ids.startedHelp"
                    />
                    <div :id="ids.startedHelp" class="form-text">
                      {{ t("subscriptions.editor.startedHelp", issuedThisYear) }}
                    </div>
                  </template>
                  <template v-else>
                    <label class="form-label" :for="ids.starts">{{ t("subscriptions.editor.starts") }}</label>
                    <input
                      :id="ids.starts"
                      v-model="form.startsOn"
                      type="date"
                      class="form-control"
                      :class="{ 'is-invalid': fieldError('starts_on') }"
                      :min="choices.data.value.today"
                      required
                    />
                    <div v-if="fieldError('starts_on')" class="invalid-feedback">{{ fieldError("starts_on") }}</div>
                  </template>
                </div>
                <div class="col-md-6">
                  <label class="form-label" :for="ids.terms">{{ t("subscriptions.editor.terms") }}</label>
                  <select
                    :id="ids.terms"
                    v-model.number="form.termsDays"
                    class="form-select"
                    :class="{ 'is-invalid': fieldError('terms_days') }"
                  >
                    <option v-for="days in terms" :key="days" :value="days">{{ invoiceWords.terms(days) }}</option>
                  </select>
                  <div v-if="fieldError('terms_days')" class="invalid-feedback">{{ fieldError("terms_days") }}</div>
                </div>
                <div class="col-12">
                  <div :id="ids.ends" class="form-label">{{ t("subscriptions.editor.ends") }}</div>
                  <div class="d-grid gap-2" role="radiogroup" :aria-labelledby="ids.ends">
                    <div class="form-check">
                      <input
                        :id="`${ids.ends}-never`"
                        v-model="form.ends"
                        class="form-check-input"
                        type="radio"
                        :name="ids.ends"
                        value="never"
                      />
                      <label class="form-check-label" :for="`${ids.ends}-never`">
                        {{ t("subscriptions.editor.endsNever") }}
                      </label>
                    </div>
                    <div class="d-flex flex-wrap align-items-center gap-2">
                      <div style="min-width: 4.5rem">
                        <div class="form-check form-check-inline">
                          <input
                            :id="`${ids.ends}-on`"
                            v-model="form.ends"
                            class="form-check-input"
                            type="radio"
                            :name="ids.ends"
                            value="on"
                          />
                          <label class="form-check-label" :for="`${ids.ends}-on`">
                            {{ t("subscriptions.editor.endsOn") }}
                          </label>
                        </div>
                      </div>
                      <input
                        v-model="form.endsOn"
                        type="date"
                        class="form-control w-auto"
                        :class="{ 'is-invalid': fieldError('ends_on') }"
                        :aria-label="t('subscriptions.editor.endDate')"
                        @input="form.ends = 'on'"
                      />
                    </div>
                    <div class="d-flex flex-wrap align-items-center gap-2">
                      <div style="min-width: 4.5rem">
                        <div class="form-check form-check-inline">
                          <input
                            :id="`${ids.ends}-after`"
                            v-model="form.ends"
                            class="form-check-input"
                            type="radio"
                            :name="ids.ends"
                            value="after"
                          />
                          <label class="form-check-label" :for="`${ids.ends}-after`">
                            {{ t("subscriptions.editor.endsAfter") }}
                          </label>
                        </div>
                      </div>
                      <div class="input-group bc-admin-every" style="width: 180px">
                        <input
                          v-model="form.endsAfter"
                          class="form-control text-end"
                          :class="{ 'is-invalid': fieldError('ends_after') }"
                          inputmode="numeric"
                          autocomplete="off"
                          placeholder="12"
                          :aria-label="t('subscriptions.editor.runs')"
                          @input="form.ends = 'after'"
                        />
                        <span class="input-group-text">{{ t("subscriptions.editor.invoices") }}</span>
                      </div>
                    </div>
                  </div>
                  <div v-if="endsError" class="invalid-feedback d-block">{{ endsError }}</div>
                </div>
              </div>
            </div>
          </div>

          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("subscriptions.editor.sending") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div class="form-check form-switch">
                <input
                  :id="ids.sendItself"
                  v-model="form.sendItself"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="ids.sendHelp"
                />
                <label class="form-check-label" :for="ids.sendItself">{{ t("subscriptions.editor.sendItself") }}</label>
                <div :id="ids.sendHelp" class="form-text mt-0">
                  {{
                    recipients
                      ? t("subscriptions.editor.sendHelpTo", { to: recipients })
                      : t("subscriptions.editor.sendHelp")
                  }}
                </div>
              </div>
              <div class="mt-3">
                <div class="form-check form-switch">
                  <input
                    :id="ids.chargeItself"
                    v-model="form.chargeItself"
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                    :disabled="!autopay || autopay.status === 'off'"
                    :aria-describedby="chargeHelp ? ids.chargeHelp : undefined"
                  />
                  <label class="form-check-label" :for="ids.chargeItself">{{ chargeLabel }}</label>
                  <div v-if="chargeHelp && autopay?.status !== 'off'" :id="ids.chargeHelp" class="form-text mt-0">
                    {{ chargeHelp }}
                  </div>
                </div>
                <div v-if="autopayError" class="alert alert-danger small mt-2 mb-0" role="alert">
                  {{ autopayError }}
                </div>
                <div
                  v-else-if="chargeHelp && autopay?.status === 'off'"
                  class="mt-2 p-3 rounded-3 bg-body-tertiary small"
                >
                  <div class="d-flex gap-2">
                    <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
                    <span :id="ids.chargeHelp" class="min-w-0">{{ chargeHelp }}</span>
                  </div>
                  <div v-if="(byCode || byLink) && chosen" class="d-flex flex-wrap gap-2 mt-2">
                    <RouterLink
                      v-if="byCode"
                      :to="{ name: 'admin-customer-methods', params: { slug: chosen.slug }, query: { code: '' } }"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-shield-lock" aria-hidden="true"></i>{{ t("subscriptions.editor.turnOnCode") }}
                    </RouterLink>
                    <button
                      v-if="byLink"
                      type="button"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                      :disabled="link.busy.value"
                      @click="link.run()"
                    >
                      <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("subscriptions.editor.sendLink") }}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("subscriptions.editor.notes") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <label class="form-label" :for="ids.note">
                {{ t("subscriptions.editor.note") }}
                <span class="text-body-secondary fw-normal">{{ t("subscriptions.editor.optional") }}</span>
              </label>
              <textarea
                :id="ids.note"
                v-model="form.note"
                class="form-control"
                :class="{ 'is-invalid': fieldError('note') }"
                rows="3"
                :placeholder="t('subscriptions.editor.notePlaceholder')"
              ></textarea>
              <div v-if="fieldError('note')" class="invalid-feedback">{{ fieldError("note") }}</div>
            </div>
          </div>
        </div>

        <div class="col-lg-5 d-grid gap-4 align-content-start">
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("subscriptions.editor.nextThree") }}</h2>
                <p class="bc-sub">{{ t("subscriptions.editor.nextThreeSub") }}</p>
              </div>
            </div>
            <div class="card-body">
              <ul v-if="runs && runs.length > 0" class="list-group list-group-flush">
                <li v-for="run in runs" :key="run.on" class="list-group-item d-flex align-items-center gap-3 px-0">
                  <span class="bc-org" style="width: 44px" aria-hidden="true">{{ Number(run.on.slice(8, 10)) }}</span>
                  <div class="flex-grow-1 min-w-0">
                    <div class="fw-semibold">{{ longDay(run.on) }}</div>
                    <div class="small text-body-secondary">{{ what(run) }}</div>
                  </div>
                  <span class="bc-money fw-semibold">{{ money(amount, currency, locale) }}</span>
                </li>
              </ul>
              <p v-else class="small text-body-secondary mb-0">
                {{ runs ? t("subscriptions.editor.noRuns") : t("subscriptions.editor.nextWaits") }}
              </p>
            </div>
          </div>

          <div v-if="!editing" class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("subscriptions.editor.makes") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <p class="small text-body-secondary mb-0">
                {{ form.sendItself ? t("subscriptions.editor.makesEmailed") : t("subscriptions.editor.makesDraft") }}
              </p>
            </div>
          </div>
          <div v-else-if="kept?.next_run_on" class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("subscriptions.editor.changes") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <p class="small mb-2">
                {{ t("subscriptions.editor.changesFrom", { date: calendarDay(kept.next_run_on) }) }}
              </p>
              <p class="small text-body-secondary mb-0">
                {{ t("subscriptions.editor.changesEmailed", { who: chosen?.contact || kept.customer.name }) }}
              </p>
            </div>
          </div>
        </div>
      </div>
    </fieldset>
  </form>
</template>
