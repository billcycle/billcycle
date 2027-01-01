<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, refusedField } from "@/api/http";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { getCustomFields } from "@/features/custom-fields/api";
import { getCustomer } from "@/features/customers/api";
import { getChoices, getOpen, recordPayment, type LeftOver, type Method, type Open } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import type { FieldValues } from "@/utils/customFields";
import { calendarDay, daysApart, fromToday } from "@/utils/dates";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Record a payment, at /payments/new, as the drawing's: a check, a transfer or cash that came in, from one customer,
// shared between their open invoices. The payment: whom it came from, how much, the day it came in (today unless
// another is chosen, and never a day to come), how it came and what staff write with it. The customer's open invoices,
// the soonest due first, are filled in that order with the amount received, each with no more than is left to pay of
// it, and one the amount does not reach is left unticked, as the drawing has it. Any share can be changed and any
// invoice left out, which the amount then passes over; ticking one again puts it back, with all it is owed when the
// amount has nothing left for it, for the person to make the sums agree. Clear all leaves them all out. The line under
// each number says what it was for, and the late fees it is owed with, as drawn, since a payment pays them with it. On a
// phone the due day and what is owed are hidden, and the line says what it owes in their place.
// What a payment smaller than what is owed leaves owed is said under them, and what it brings beyond what the invoices
// take is kept as the customer's account credit, or marked to give back, under What is left over, as the drawing's two
// choices there have it, credit unless the other is chosen. Credit comes off on the day the customer's next invoice is
// made, which the choice says when one of their subscriptions will make one. Money marked to give back is no credit: it
// is listed under Payments' Refunds until a refund takes it. A customer with nothing open can be paid into credit
// alone, or have all of it marked to give back. The summary says what it comes to, what goes to each invoice, what is
// kept as account credit or to give back and what is owed after it, with the button that records it and the number it
// takes, and that it shows in their portal at once where they have the portal. The page is one column until 1200px, as
// drawn.
//
// Shares that come to more than the amount, or give an invoice more than it owes, do not add up: the summary says so,
// and the button waits until they do. Over the button, a switch, on unless turned off, emails the receipt to every
// address the customer's invoices go to, named as the drawing names them; a customer whose invoices go nowhere has no
// switch, and no receipt emailed. A customer given in the address (?customer=kestrel-law), as the customer page and the
// search box open it, is chosen to begin with. Invoices of theirs given with them
// (&invoice=INV-2026-0281&invoice=INV-2026-0402), as the invoices list's Record payments opens it, are the only ones
// ticked, each filled to what is left to pay of it, the amount their sum; those no longer open are passed over, and
// with none open the page begins as it does with the customer alone. Once recorded, the payment's page takes this one's
// place.
//
// After the reference come the business's own fields on payments, as the drawing's Deposit slip, each under the words
// that it is a custom field, linked to where it is set for those who may open Settings. One required of the payment is
// marked so: always, or while the chosen customer holds yes in their field it depends on, for which their fields are
// read as they are chosen, only when a field on payments depends on one. The server refuses one left empty under it.
const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const overdue = useOverdueStore();
const words = usePaymentWords();
const session = useAdminSessionStore();
const ids = {
  customer: useId(),
  amount: useId(),
  receivedOn: useId(),
  how: useId(),
  howHelp: useId(),
  reference: useId(),
  receipt: useId(),
  credit: useId(),
  creditHelp: useId(),
  giveBack: useId(),
  giveBackHelp: useId(),
};

const choices = useLoad(() => getChoices());
const customFields = useLoad(() => getCustomFields());
const paymentFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "payment"));
const dependsOnTheirs = computed(() => paymentFields.value.some((f) => f.required_when !== ""));
// What the payment holds in the fields, by variable, and what the chosen customer holds in theirs.
const values = ref<FieldValues>({});
const theirs = ref<FieldValues>({});
const form = reactive({
  customer: "",
  amount: "",
  receivedOn: "",
  method: "check" as Method,
  reference: "",
  leftOver: "credit" as Exclude<LeftOver, "">,
  emailReceipt: true,
});
// Row is one open invoice as the page lists it: whether the person left it out (dropped), and its share as typed.
interface Row {
  number: string;
  title: string;
  due_on: string;
  balance: number;
  late_fees: number;
  fees_total: number;
  dropped: boolean;
  typed: string;
}
const open = ref<Open | null>(null);
const rows = ref<Row[]>([]);
const loadingOpen = ref(false);
const openError = ref("");
const error = reactive({ field: "", message: "" });
const busy = ref(false);

onMounted(async () => {
  await Promise.all([choices.load(), customFields.load()]);
  const c = choices.data.value;
  if (!c || !customFields.data.value) {
    return;
  }
  form.receivedOn = c.today;
  const asked = typeof route.query.customer === "string" ? route.query.customer : "";
  if (asked && c.customers.some((x) => x.slug === asked)) {
    await choose(asked);
    const invoices = route.query.invoice;
    tickOnly((Array.isArray(invoices) ? invoices : [invoices]).filter((n) => typeof n === "string"));
  }
});

const currency = computed(() => open.value?.currency ?? "USD");
const symbol = computed(() => currencySymbol(currency.value, locale.value));
const amount = (minor: number): string => money(minor, currency.value, locale.value);
const typedAmount = computed(() => parseMoney(form.amount, currency.value, locale.value));
// A share is what is typed beside an invoice, nothing for one left out, and null for what cannot be read as an amount.
// An invoice is ticked when it has a share, or one typed that cannot be read yet.
const shareOf = (r: Row): number | null => (r.dropped ? 0 : parseMoney(r.typed || "0", currency.value, locale.value));
const ticked = (r: Row): boolean => {
  const share = shareOf(r);
  return !r.dropped && (share === null || share > 0);
};
const owed = computed(() => rows.value.reduce((sum, r) => sum + r.balance, 0));
const applied = computed(() => rows.value.reduce((sum, r) => sum + (shareOf(r) ?? 0), 0));
// What the amount brings beyond what the invoices take, which is kept as account credit, or marked to give back.
const leftOver = computed(() => Math.max((typedAmount.value ?? 0) - applied.value, 0));
const shared = computed(() => rows.value.filter((r) => (shareOf(r) ?? 0) > 0));
const typedOf = (minor: number): string => moneyTyped(minor, currency.value, locale.value);

// fill shares the amount received between the invoices not left out, the soonest due first, each its balance at most.
function fill(): void {
  let left = typedAmount.value ?? 0;
  for (const r of rows.value) {
    const share = r.dropped ? 0 : Math.min(r.balance, Math.max(left, 0));
    left -= share;
    r.typed = typedOf(share);
  }
}

async function choose(slug: string): Promise<void> {
  form.customer = slug;
  open.value = null;
  rows.value = [];
  theirs.value = {};
  openError.value = "";
  Object.assign(error, { field: "", message: "" });
  // Only the customer chosen last is being read: what becomes of one chosen before is no longer the page's to say,
  // whether their invoices come or could not be read.
  loadingOpen.value = slug !== "";
  if (!slug) {
    return;
  }
  try {
    const [o, c] = await Promise.all([getOpen(slug), dependsOnTheirs.value ? getCustomer(slug) : null]);
    if (form.customer !== slug) {
      return;
    }
    open.value = o;
    theirs.value = c?.fields ?? {};
    rows.value = o.invoices.map((inv) => ({
      number: inv.number,
      title: inv.title,
      due_on: inv.due_on,
      balance: inv.balance,
      late_fees: inv.late_fees,
      fees_total: inv.fees_total,
      dropped: false,
      typed: "",
    }));
    fill();
  } catch (e) {
    if (form.customer === slug) {
      openError.value = errorMessage(e);
    }
  } finally {
    if (form.customer === slug) {
      loadingOpen.value = false;
    }
  }
}

// tickOnly leaves out every open invoice but those numbered, and makes the amount what they owe together, which fills
// each of them to what it owes (fill). With none of them open, the page is left as it is.
function tickOnly(numbers: string[]): void {
  const these = rows.value.filter((r) => numbers.includes(r.number));
  if (!these.length) {
    return;
  }
  for (const r of rows.value) {
    r.dropped = !these.includes(r);
  }
  form.amount = typedOf(these.reduce((sum, r) => sum + r.balance, 0));
}

// Typing the amount fills the shares afresh. Unticking an invoice leaves it out and shares the amount again among the
// rest; ticking one puts it back, and gives it all it is owed when the amount has nothing left for it.
watch(() => form.amount, fill);
function toggle(r: Row): void {
  r.dropped = ticked(r);
  fill();
  if (!r.dropped && (shareOf(r) ?? 0) === 0) {
    r.typed = typedOf(r.balance);
  }
}
// A share typed is the person's, and puts back an invoice that was left out.
function typedShare(r: Row, value: string): void {
  r.dropped = false;
  r.typed = value;
}
function clearAll(): void {
  for (const r of rows.value) {
    r.dropped = true;
    r.typed = typedOf(0);
  }
}

// How late an invoice is, or how soon it is due, under its due day.
// What an invoice was for, and the late fees it is owed with: "Fleet dashboard hosting · with a $25.00 late fee".
function about(r: Row): string {
  const fees = r.late_fees > 0 ? t("payments.new.withFees", { amount: amount(r.fees_total) }, r.late_fees) : "";
  return [r.title, fees].filter(Boolean).join(" · ");
}
function dueWords(r: Row): { words: string; late: boolean } {
  const today = open.value?.today ?? "";
  const late = today && r.due_on < today ? Math.max(1, daysApart(r.due_on, today)) : 0;
  return late
    ? { words: t("payments.new.daysLate", { n: late }, late), late: true }
    : { words: today ? fromToday(r.due_on, today) : "", late: false };
}
const anyLate = computed(() => rows.value.some((r) => dueWords(r).late));

// What does not add up, said under the summary before anything is sent: a share that cannot be read or is more than
// its invoice is owed, or shares that come to more than the amount received.
const problem = computed(() => {
  const received = typedAmount.value;
  if (!open.value || received === null || received <= 0) {
    return "";
  }
  const over = rows.value.find((r) => (shareOf(r) ?? 0) > r.balance);
  if (over) {
    return t("payments.new.overOwed", { number: over.number, owed: amount(over.balance) });
  }
  if (applied.value > received) {
    return t("payments.new.overApplied", { applied: amount(applied.value), amount: amount(received) });
  }
  return "";
});
const unreadShare = (r: Row): boolean => shareOf(r) === null;
const ready = computed(
  () =>
    open.value !== null &&
    typedAmount.value !== null &&
    typedAmount.value > 0 &&
    !rows.value.some(unreadShare) &&
    problem.value === "",
);
const owedAfter = computed(() => Math.max(owed.value - applied.value, 0));

const FIELDS = new Set(["customer", "amount", "received_on", "method", "reference", "invoices", "left_over"]);
const fieldError = (field: string): string => (error.field === field ? error.message : "");
// A refusal of one of the business's own fields is said under it, by the inputs.
const placed = (field: string): boolean =>
  FIELDS.has(field) || paymentFields.value.some((f) => field === `fields.${f.var}`);
const formError = computed(() => (error.message && !placed(error.field) ? error.message : ""));

async function submit(): Promise<void> {
  if (!ready.value || busy.value || !open.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  busy.value = true;
  try {
    const p = await recordPayment({
      customer: form.customer,
      amount: typedAmount.value ?? 0,
      received_on: form.receivedOn,
      method: form.method,
      reference: form.reference,
      invoices: shared.value.map((r) => ({ number: r.number, amount: shareOf(r) ?? 0 })),
      left_over: leftOver.value > 0 ? form.leftOver : "",
      email_receipt: form.emailReceipt && open.value.send_to.length > 0,
      fields: { ...values.value },
    });
    toasts.success(
      t("payments.new.recorded", {
        number: p.number,
        amount: money(p.amount, p.currency, locale.value),
        customer: p.customer.name,
      }),
    );
    void overdue.load();
    await router.push({ name: "admin-payment", params: { number: p.number } });
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <PageHead :title="t('payments.new.title')">
    <template #sub>
      <I18nT v-if="open" keypath="payments.new.from" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: open.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ open.customer.name }}</RouterLink
          >
        </template>
      </I18nT>
      <template v-else>{{ t("payments.new.outside") }}</template>
    </template>
    <template #actions>
      <RouterLink :to="{ name: 'admin-payments' }" class="btn btn-outline-secondary">{{
        t("payments.new.cancel")
      }}</RouterLink>
    </template>
  </PageHead>
  <div v-if="choices.error.value || customFields.error.value" class="alert alert-danger" role="alert">
    {{ choices.error.value || customFields.error.value }}
  </div>

  <form v-if="choices.data.value && customFields.data.value" class="row g-4" novalidate @submit.prevent="submit">
    <div class="col-xl-8 d-grid gap-4 align-content-start">
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("payments.new.payment") }}</h2>
            <p class="bc-sub">{{ t("payments.new.paymentAbout") }}</p>
          </div>
        </div>
        <div class="card-body">
          <div class="row g-3">
            <div class="col-md-6">
              <label class="form-label" :for="ids.customer">
                {{ t("payments.new.customer") }} <span class="text-danger" aria-hidden="true">*</span>
              </label>
              <select
                :id="ids.customer"
                :value="form.customer"
                class="form-select"
                :class="{ 'is-invalid': fieldError('customer') }"
                required
                @change="choose(($event.target as HTMLSelectElement).value)"
              >
                <option value="">{{ t("payments.new.chooseCustomer") }}</option>
                <option v-for="c in choices.data.value.customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
              </select>
              <div v-if="fieldError('customer')" class="invalid-feedback">{{ fieldError("customer") }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.amount">
                {{ t("payments.new.amount") }} <span class="text-danger" aria-hidden="true">*</span>
              </label>
              <div class="input-group" :class="{ 'has-validation': fieldError('amount') }">
                <span class="input-group-text">{{ symbol }}</span>
                <input
                  :id="ids.amount"
                  v-model="form.amount"
                  class="form-control text-end"
                  :class="{ 'is-invalid': fieldError('amount') }"
                  inputmode="decimal"
                  :placeholder="moneyTyped(0, currency, locale)"
                  autocomplete="off"
                  required
                />
                <div v-if="fieldError('amount')" class="invalid-feedback">{{ fieldError("amount") }}</div>
              </div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.receivedOn">{{ t("payments.new.receivedOn") }}</label>
              <input
                :id="ids.receivedOn"
                v-model="form.receivedOn"
                type="date"
                class="form-control"
                :class="{ 'is-invalid': fieldError('received_on') }"
                :max="choices.data.value.today"
              />
              <div v-if="fieldError('received_on')" class="invalid-feedback">{{ fieldError("received_on") }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.how">{{ t("payments.new.how") }}</label>
              <select
                :id="ids.how"
                v-model="form.method"
                class="form-select"
                :class="{ 'is-invalid': fieldError('method') }"
                :aria-describedby="ids.howHelp"
              >
                <option v-for="m in choices.data.value.methods" :key="m" :value="m">{{ words.methodName(m) }}</option>
              </select>
              <div v-if="fieldError('method')" class="invalid-feedback">{{ fieldError("method") }}</div>
              <div :id="ids.howHelp" class="form-text">{{ t("payments.new.howHelp") }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.reference">
                {{ t("payments.new.reference") }}
                <span class="fw-normal text-body-secondary">{{ t("payments.new.optional") }}</span>
              </label>
              <input
                :id="ids.reference"
                v-model="form.reference"
                class="form-control"
                :class="{ 'is-invalid': fieldError('reference') }"
                :placeholder="t('payments.new.referencePlaceholder')"
                maxlength="200"
                autocomplete="off"
              />
              <div v-if="fieldError('reference')" class="invalid-feedback">{{ fieldError("reference") }}</div>
            </div>
            <CustomFieldInputs v-model="values" :fields="paymentFields" :theirs="theirs" :error="error">
              <template #help>
                <I18nT keypath="customFields.helpSet" scope="global">
                  <template #settings>
                    <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-custom-fields' }">{{
                      t("customFields.settings")
                    }}</RouterLink>
                    <template v-else>{{ t("customFields.settings") }}</template>
                  </template>
                </I18nT>
              </template>
            </CustomFieldInputs>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("payments.new.openInvoices") }}</h2>
            <p v-if="open && rows.length" class="bc-sub">
              {{
                t(
                  "payments.new.openSub",
                  { customer: open.customer.name, n: rows.length, owed: amount(owed) },
                  rows.length,
                )
              }}
            </p>
          </div>
        </div>
        <div v-if="openError" class="card-body">
          <div class="alert alert-danger mb-0" role="alert">{{ openError }}</div>
        </div>
        <div v-else-if="!form.customer || loadingOpen" class="card-body">
          <EmptyState :title="t('payments.new.chooseFirst')">{{ t("payments.new.chooseFirstMore") }}</EmptyState>
        </div>
        <div v-else-if="open && rows.length === 0" class="card-body">
          <EmptyState :title="t('payments.new.nothingOpen')">
            {{ t("payments.new.nothingOpenMore", { customer: open.customer.name }) }}
          </EmptyState>
        </div>
        <template v-else-if="open">
          <div class="table-responsive">
            <table class="table align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col" class="text-center">
                    <span class="visually-hidden">{{ t("payments.new.include") }}</span>
                  </th>
                  <th scope="col">{{ t("payments.new.invoice") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("payments.new.due") }}</th>
                  <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("payments.new.owed") }}</th>
                  <th scope="col" class="bc-money">{{ t("payments.new.apply") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in rows" :key="r.number">
                  <td class="text-center">
                    <input
                      class="form-check-input"
                      type="checkbox"
                      :checked="ticked(r)"
                      :aria-label="t('payments.new.includeOne', { number: r.number })"
                      @change="toggle(r)"
                    />
                  </td>
                  <td>
                    <span class="fw-semibold text-nowrap">{{ r.number }}</span>
                    <span class="bc-cell-sub">
                      <span class="d-none d-md-inline">{{ about(r) }}</span>
                      <span class="d-md-none">{{ t("payments.new.owes", { amount: amount(r.balance) }) }}</span>
                    </span>
                  </td>
                  <td class="d-none d-md-table-cell">
                    <span class="bc-num">{{ calendarDay(r.due_on) }}</span>
                    <span class="bc-cell-sub text-nowrap" :class="{ 'text-danger': dueWords(r).late }">{{
                      dueWords(r).words
                    }}</span>
                  </td>
                  <td class="bc-money d-none d-md-table-cell">{{ amount(r.balance) }}</td>
                  <td>
                    <div class="input-group ms-auto" style="width: 128px">
                      <span class="input-group-text">{{ symbol }}</span>
                      <input
                        :value="r.typed"
                        class="form-control text-end"
                        :class="{ 'is-invalid': unreadShare(r) || (shareOf(r) ?? 0) > r.balance }"
                        inputmode="decimal"
                        autocomplete="off"
                        :aria-label="t('payments.new.applyTo', { number: r.number })"
                        @input="typedShare(r, ($event.target as HTMLInputElement).value)"
                      />
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="d-flex flex-wrap align-items-center gap-2 px-3 py-3 border-top small text-body-secondary">
            <span class="flex-grow-1">{{ t("payments.new.filled") }}</span>
            <button type="button" class="btn btn-link btn-sm" @click="clearAll">
              {{ t("payments.new.clearAll") }}
            </button>
          </div>
          <div v-if="fieldError('invoices')" class="px-3 pb-3 text-danger small" role="alert">
            {{ fieldError("invoices") }}
          </div>
        </template>
      </div>

      <div v-if="open && leftOver > 0" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("payments.new.leftOver") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <div class="d-grid gap-3">
            <div class="form-check">
              <input
                :id="ids.credit"
                v-model="form.leftOver"
                class="form-check-input"
                type="radio"
                name="left-over"
                value="credit"
                :class="{ 'is-invalid': fieldError('left_over') }"
                :aria-describedby="ids.creditHelp"
              />
              <label class="form-check-label" :for="ids.credit">{{
                t("payments.new.keepCredit", { amount: amount(leftOver) })
              }}</label>
              <div :id="ids.creditHelp" class="form-text mt-0">
                {{
                  open.next_invoice
                    ? t("payments.new.keepCreditHelpOn", { day: calendarDay(open.next_invoice) })
                    : t("payments.new.keepCreditHelp")
                }}
              </div>
            </div>
            <div class="form-check">
              <input
                :id="ids.giveBack"
                v-model="form.leftOver"
                class="form-check-input"
                type="radio"
                name="left-over"
                value="give_back"
                :class="{ 'is-invalid': fieldError('left_over') }"
                :aria-describedby="ids.giveBackHelp"
              />
              <label class="form-check-label" :for="ids.giveBack">{{
                t("payments.new.markGiveBack", { amount: amount(leftOver) })
              }}</label>
              <div :id="ids.giveBackHelp" class="form-text mt-0">{{ t("payments.new.markGiveBackHelp") }}</div>
            </div>
          </div>
          <div v-if="fieldError('left_over')" class="text-danger small mt-2" role="alert">
            {{ fieldError("left_over") }}
          </div>
        </div>
      </div>

      <div v-if="open && rows.length && typedAmount && owedAfter > 0" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("payments.new.stillOwed") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <p class="small mb-0">
            {{
              anyLate
                ? t("payments.new.stillOwedLate", { amount: amount(owedAfter) })
                : t("payments.new.stillOwedBody", { amount: amount(owedAfter) })
            }}
          </p>
        </div>
      </div>
    </div>

    <div class="col-xl-4">
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("payments.new.summary") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <template v-if="open && typedAmount">
            <div class="bc-row-line">
              <span class="text-body-secondary">{{ t("payments.new.received") }}</span><span
                class="text-end bc-money"
                >{{ amount(typedAmount) }}</span
              >
            </div>
            <div v-for="r in shared" :key="r.number" class="bc-row-line">
              <span class="text-body-secondary">{{ t("payments.new.to", { number: r.number }) }}</span><span
                class="text-end bc-money"
                >{{ amount(shareOf(r) ?? 0) }}</span
              >
            </div>
            <div v-if="leftOver > 0" class="bc-row-line">
              <span class="text-body-secondary">{{
                form.leftOver === "give_back" ? t("payments.new.giveBack") : t("payments.new.credit")
              }}</span><span class="text-end bc-money">{{ amount(leftOver) }}</span>
            </div>
            <div class="bc-row-line">
              <b class="text-body">{{ t("payments.new.owedAfter") }}</b><b class="text-end bc-money">{{
                amount(owedAfter)
              }}</b>
            </div>
            <div v-if="open.send_to.length" class="form-check form-switch mt-3">
              <input
                :id="ids.receipt"
                v-model="form.emailReceipt"
                class="form-check-input"
                type="checkbox"
                role="switch"
              />
              <label class="form-check-label" :for="ids.receipt">{{
                t("payments.new.emailReceipt", { to: words.toWhom(open.send_to) })
              }}</label>
            </div>
            <div v-if="problem" class="text-danger small mt-3" role="status">{{ problem }}</div>
            <div v-if="formError" class="text-danger small mt-3" role="alert">{{ formError }}</div>
            <button
              type="submit"
              class="btn btn-primary w-100 mt-3 d-inline-flex align-items-center gap-2"
              :disabled="!ready || busy"
            >
              <i class="bi bi-check2" aria-hidden="true"></i
              >{{ t("payments.new.recordAmount", { amount: amount(typedAmount) }) }}
            </button>
            <p class="small text-body-secondary mt-2 mb-0">
              {{
                t(open.portal ? "payments.new.takesNumberPortal" : "payments.new.takesNumber", { number: open.next })
              }}
            </p>
          </template>
          <template v-else>
            <p class="small text-body-secondary">{{ t("payments.new.startNote") }}</p>
            <button type="submit" class="btn btn-primary w-100" disabled>{{ t("payments.new.recordPayment") }}</button>
          </template>
        </div>
      </div>
    </div>
  </form>
</template>
