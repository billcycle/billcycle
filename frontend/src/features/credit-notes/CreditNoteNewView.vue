<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, refusedField } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { issueCreditNote, workOut, type CreditNoteForm, type Worked } from "@/features/credit-notes/api";
import { useCreditNoteWords } from "@/features/credit-notes/composables/useCreditNoteWords";
import { getChoices } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import { calendarDay } from "@/utils/dates";
import { currencySymbol, moneyTyped, parseMoney } from "@/utils/money";

// New credit note, at /credit-notes/new, as the drawing's. What it is for: the customer; the open invoice of theirs it
// is for, or none; why it is given, which the customer reads on it; the amount before tax; and whether it is taxable,
// which starts as the invoice's lines were (taxable when any of them was) and takes the customer's rates today off too.
// What happens to it: applied now to the invoice it is for, as it starts once there is one; kept as account credit,
// which comes off their next invoice on its own; or, for a role that may refund, refunded at once through the payment
// a refund goes back through, which its help names, and which cannot be chosen while nothing paid can take it, saying
// why; and, on unless turned off, emailed with its PDF to the addresses the customer's invoices go to, named as the
// drawing names them: the first, and how many others. A customer whose invoices go nowhere has the switch off, and says
// why. When issued, beside it, says what it comes to, with each of the customer's rates (nothing off while it is not
// taxable), or a Sales tax row saying why a customer with none pays none, as the invoice editor says it, and what the
// invoice owes now and after when it is applied now, where it is refunded to, or what is kept as credit.
//
// The server works it out as it is filled in, a moment after typing stops, recording nothing: the number it takes, the
// customer's open invoices, their rates and the most it may come to, which the amount's help says: the invoice's
// total, or what can be paid of it now, when that is less and it is applied now, or, refunded, what the payment it goes
// back through can give back, when that is less. A refusal is said under the field it
// names, until that field changes. A customer and an invoice given in the address (?customer=kestrel-law&invoice=…),
// as a customer's Credit tab and an invoice open it, are chosen to begin with. Issued, the credit note's page takes this
// one's place.
const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const overdue = useOverdueStore();
const session = useAdminSessionStore();
const words = useCreditNoteWords();
const pay = usePaymentWords();
const taxWords = useTaxWords();
const invoiceWords = useInvoiceWords();
usePageCrumb(() => t("creditNotes.newView.crumb"));
const ids = {
  customer: useId(),
  invoice: useId(),
  reason: useId(),
  reasonHelp: useId(),
  amount: useId(),
  amountHelp: useId(),
  tax: useId(),
  taxHelp: useId(),
  apply: useId(),
  keep: useId(),
  refund: useId(),
  email: useId(),
};

const choices = useLoad(() => getChoices());
void choices.load();

const asked = (key: string): string => (typeof route.query[key] === "string" ? route.query[key] : "");
const form = reactive({
  customer: asked("customer"),
  invoice: asked("invoice"),
  reason: "",
  amount: "",
  taxable: false,
  // What happens to it: applied now, kept as credit, or refunded.
  use: (asked("invoice") !== "" ? "apply" : "keep") as "apply" | "keep" | "refund",
  email: true,
});

// ---- worked out as it is filled in
const worked = ref<Worked | null>(null);
// What was worked out for the customer chosen now, null while it is still being for another, or for none.
const mine = computed(() => {
  const w = worked.value;
  return w?.customer && w.customer.slug === form.customer ? w : null;
});
const invoices = computed(() => mine.value?.invoices ?? []);
const invoice = computed(() => invoices.value.find((i) => i.number === form.invoice) ?? null);
const addresses = computed(() => mine.value?.customer?.send_to ?? []);
const currency = computed(() => worked.value?.currency || choices.data.value?.currency || "USD");
const symbol = computed(() => currencySymbol(currency.value, locale.value));
const typed = computed(() => (form.amount.trim() ? parseMoney(form.amount, currency.value, locale.value) : 0));
const sent = computed<CreditNoteForm>(() => ({
  customer: form.customer,
  invoice: form.invoice,
  reason: form.reason,
  amount: typed.value ?? 0,
  taxable: form.taxable,
  apply: form.use === "apply" && form.invoice !== "",
  refund: form.use === "refund",
  email: form.email && addresses.value.length > 0,
}));

// Refusal is what the server refused, under the field it named, with what that field held then: it is said until the
// field changes.
interface Refusal {
  field: string;
  message: string;
  seen: string;
}
const FIELDS = ["customer", "invoice", "reason", "amount", "refund", "email"] as const;
const held = (field: string): string => {
  switch (field) {
    case "customer":
      return form.customer;
    case "invoice":
      return `${form.invoice}:${form.use}`;
    case "reason":
      return form.reason;
    case "amount":
      return `${form.amount}:${form.taxable}:${form.use}:${form.invoice}`;
    case "refund":
      return `${form.customer}:${form.invoice}:${form.use}`;
    case "email":
      return `${form.email}`;
    default:
      return JSON.stringify(sent.value);
  }
};
const workRefusal = ref<Refusal | null>(null);
const issueRefusal = ref<Refusal | null>(null);
const refusalOf = (e: unknown): Refusal => {
  const field = refusedField(e);
  return { field, message: errorMessage(e), seen: held(field) };
};
const standing = (r: Refusal | null): Refusal | null => (r && held(r.field) === r.seen ? r : null);
const fieldError = (field: string): string =>
  [standing(issueRefusal.value), standing(workRefusal.value)].find((r) => r?.field === field)?.message ?? "";
const formError = computed(() => {
  const r = standing(issueRefusal.value) ?? standing(workRefusal.value);
  return r && !(FIELDS as readonly string[]).includes(r.field) ? r.message : "";
});

// An invoice given in the address that is not open, as it may no longer be, is let go, and why is said over the page
// until another customer is chosen.
const dropped = ref("");
let soon: ReturnType<typeof setTimeout> | undefined;
let asking: AbortController | null = null;
async function askNow(): Promise<void> {
  asking?.abort();
  const ours = new AbortController();
  asking = ours;
  const ask = { ...sent.value, reason: "", email: false };
  try {
    const w = await workOut(ask, ours.signal);
    if (asking === ours) {
      worked.value = w;
      workRefusal.value = null;
    }
  } catch (e) {
    if (asking !== ours || ours.signal.aborted) {
      return;
    }
    const r = refusalOf(e);
    if (r.field === "invoice" && form.invoice) {
      dropped.value = r.message;
      form.invoice = "";
      form.use = "keep";
      return;
    }
    workRefusal.value = r;
  }
}
// The first ask goes at once; the rest a moment after typing stops. The reason and the email change nothing worked out.
watch(
  () => JSON.stringify({ ...sent.value, reason: "", email: false }),
  (_now, before) => {
    clearTimeout(soon);
    soon = setTimeout(() => void askNow(), before === undefined ? 0 : 300);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(soon);
  asking?.abort();
});

// Another customer has other invoices: the one chosen goes, and what is done with it goes back to keeping it.
watch(
  () => form.customer,
  () => {
    form.invoice = "";
    form.use = "keep";
    dropped.value = "";
  },
);
// Another invoice starts its tax as the invoice's lines were, and the credit as applied to it now.
watch(invoice, (now, before) => {
  if (now && now.number !== before?.number) {
    form.taxable = now.taxed;
    form.use = "apply";
  }
  if (!now && form.use === "apply") {
    form.use = "keep";
  }
});
// Refund it can be chosen for a role that may refund while a payment of the customer's can take it; once none can, as
// for another invoice, the credit is kept.
const mayRefund = computed(() => session.can("payments.refund"));
const back = computed(() => mine.value?.back ?? null);
watch(back, (now) => {
  if (!now && form.use === "refund") {
    form.use = "keep";
  }
});

const amount = (minor: number): string => words.amount(minor, currency.value);
const rates = computed(() => mine.value?.rates ?? []);
// Why a customer with no rates pays no sales tax, naming their place where the reason does, which When issued says in
// a row of its own as the drawing does; "" while there is no customer, or they have rates.
const noTax = computed(() => {
  const c = mine.value?.customer;
  return c && rates.value.length === 0 ? invoiceWords.noTax(mine.value!.none, c) : "";
});
const rateWords = computed(() => rates.value.map((r) => taxWords.applied(r)).join(" + "));
const taxHelp = computed(() => {
  const w = mine.value;
  if (!w?.customer) {
    return "";
  }
  if (rates.value.length === 0) {
    return t("creditNotes.newView.taxNone", { customer: w.customer.name });
  }
  return invoice.value
    ? t("creditNotes.newView.taxHelpInvoice", { rates: rateWords.value })
    : t("creditNotes.newView.taxHelp", { rates: rateWords.value });
});
// No rates, nothing to take off: it is not taxable.
watch(
  () => mine.value !== null && rates.value.length === 0,
  (untaxed) => {
    if (untaxed) {
      form.taxable = false;
    }
  },
);
const amountHelp = computed(() => {
  const w = mine.value;
  const inv = invoice.value;
  const b = form.use === "refund" ? back.value : null;
  if (b && (!inv || b.amount < inv.total)) {
    return t("creditNotes.newView.upToRefund", { amount: amount(b.amount), number: b.payment.number });
  }
  if (!w || !inv || w.invoice?.number !== inv.number) {
    return "";
  }
  return w.limit < inv.total
    ? t("creditNotes.newView.upToOwed", { amount: amount(w.limit), number: inv.number })
    : t("creditNotes.newView.upToTotal", { amount: amount(w.limit) });
});
// How Refund it is helped: the payment it goes back through, or why there is none.
const refundHelp = computed(() => {
  const b = back.value;
  if (b) {
    return t("creditNotes.newView.refundHelp", {
      payment: b.payment.number,
      day: calendarDay(b.payment.received_on),
      how: pay.how(b.payment),
    });
  }
  if (invoice.value) {
    return t("creditNotes.newView.refundNothingOn", { number: invoice.value.number });
  }
  return mine.value?.customer ? t("creditNotes.newView.refundNothing", { customer: mine.value.customer.name }) : "";
});
// Where the money goes refunded, as When issued says it.
const refundedTo = computed(() =>
  back.value
    ? words.refundedTo(back.value.payment, "creditNotes.newView.refundedTo", "creditNotes.newView.refundedByHand")
    : "",
);

// What the invoice owes now, and would owe once the credit is applied to it.
const owes = computed(() => (mine.value?.invoice ? mine.value.owes : 0));
const after = computed(() => owes.value - (mine.value?.total ?? 0));

const emailLabel = computed(() =>
  addresses.value.length > 0
    ? t("creditNotes.newView.email", { to: pay.toWhom(addresses.value) })
    : t("creditNotes.newView.emailSomebody"),
);
const nowhere = computed(() =>
  mine.value?.customer && addresses.value.length === 0
    ? t("creditNotes.newView.emailNowhere", { customer: mine.value.customer.name })
    : "",
);

// ---- issuing it
const busy = ref(false);
async function issue(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  issueRefusal.value = null;
  try {
    const n = await issueCreditNote(sent.value);
    toasts.success(t("creditNotes.newView.issued", { number: n.number }));
    void overdue.load();
    await router.push({ name: "admin-credit-note", params: { number: n.number } });
  } catch (e) {
    whyNot(e);
    issueRefusal.value = refusalOf(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <PageHead :title="t('creditNotes.new')" :sub="worked ? t('creditNotes.newView.sub', { number: worked.number }) : ''">
    <template #actions>
      <RouterLink :to="{ name: 'admin-credit-notes' }" class="btn btn-outline-secondary">{{
        t("creditNotes.newView.cancel")
      }}</RouterLink>
      <button type="button" class="btn btn-primary" :disabled="busy" @click="issue">
        {{ busy ? t("creditNotes.newView.issuing") : t("creditNotes.newView.issue") }}
      </button>
    </template>
  </PageHead>
  <div v-if="choices.error.value" class="alert alert-danger" role="alert">{{ choices.error.value }}</div>
  <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
  <div v-if="dropped" class="alert alert-warning" role="status">{{ dropped }}</div>

  <div class="row g-4">
    <div class="col-xl-8 d-grid gap-4 align-content-start">
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("creditNotes.newView.whatFor") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <div class="row g-3">
            <div class="col-md-6">
              <label class="form-label" :for="ids.customer"
                >{{ t("creditNotes.newView.customer") }} <span class="text-danger" aria-hidden="true">*</span></label
              >
              <select
                :id="ids.customer"
                v-model="form.customer"
                class="form-select"
                :class="{ 'is-invalid': fieldError('customer') }"
                required
              >
                <option value="">{{ t("creditNotes.newView.chooseCustomer") }}</option>
                <option v-for="c in choices.data.value?.customers ?? []" :key="c.slug" :value="c.slug">
                  {{ c.name }}
                </option>
              </select>
              <div v-if="fieldError('customer')" class="invalid-feedback">{{ fieldError("customer") }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.invoice"
                >{{ t("creditNotes.newView.invoice") }}
                <span class="text-body-secondary fw-normal">{{ t("creditNotes.newView.optional") }}</span></label
              >
              <select
                :id="ids.invoice"
                v-model="form.invoice"
                class="form-select"
                :class="{ 'is-invalid': fieldError('invoice') }"
                :disabled="!mine"
              >
                <option value="">{{ t("creditNotes.newView.noInvoice") }}</option>
                <option v-for="i in invoices" :key="i.number" :value="i.number">
                  {{
                    i.title ? t("creditNotes.newView.invoiceOption", { number: i.number, title: i.title }) : i.number
                  }}
                </option>
              </select>
              <div v-if="fieldError('invoice')" class="invalid-feedback">{{ fieldError("invoice") }}</div>
            </div>
            <div class="col-12">
              <label class="form-label" :for="ids.reason"
                >{{ t("creditNotes.newView.reason") }} <span class="text-danger" aria-hidden="true">*</span></label
              >
              <textarea
                :id="ids.reason"
                v-model="form.reason"
                class="form-control"
                :class="{ 'is-invalid': fieldError('reason') }"
                rows="2"
                maxlength="1000"
                required
                :aria-describedby="ids.reasonHelp"
              ></textarea>
              <div v-if="fieldError('reason')" class="invalid-feedback">{{ fieldError("reason") }}</div>
              <div :id="ids.reasonHelp" class="form-text">{{ t("creditNotes.newView.reasonHelp") }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.amount"
                >{{ t("creditNotes.newView.amount") }} <span class="text-danger" aria-hidden="true">*</span></label
              >
              <div class="input-group" :class="{ 'has-validation': fieldError('amount') }">
                <span class="input-group-text">{{ symbol }}</span>
                <input
                  :id="ids.amount"
                  v-model="form.amount"
                  class="form-control text-end"
                  :class="{ 'is-invalid': fieldError('amount') || typed === null }"
                  inputmode="decimal"
                  :placeholder="moneyTyped(0, currency, locale)"
                  autocomplete="off"
                  required
                  :aria-describedby="amountHelp ? ids.amountHelp : undefined"
                />
                <div v-if="fieldError('amount')" class="invalid-feedback">{{ fieldError("amount") }}</div>
              </div>
              <div v-if="amountHelp" :id="ids.amountHelp" class="form-text">{{ amountHelp }}</div>
            </div>
            <div class="col-md-6">
              <label class="form-label" :for="ids.tax">{{ t("creditNotes.newView.tax") }}</label>
              <select
                :id="ids.tax"
                v-model="form.taxable"
                class="form-select"
                :disabled="!mine || rates.length === 0"
                :aria-describedby="taxHelp ? ids.taxHelp : undefined"
              >
                <option :value="true">{{ t("creditNotes.newView.taxable") }}</option>
                <option :value="false">{{ t("creditNotes.newView.notTaxable") }}</option>
              </select>
              <div v-if="taxHelp" :id="ids.taxHelp" class="form-text">{{ taxHelp }}</div>
            </div>
          </div>
        </div>
      </div>
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("creditNotes.newView.whatHappens") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <div class="d-grid gap-3">
            <div class="form-check">
              <input
                :id="ids.apply"
                v-model="form.use"
                class="form-check-input"
                type="radio"
                name="use"
                value="apply"
                :disabled="!invoice"
              />
              <label class="form-check-label" :for="ids.apply">{{
                invoice
                  ? t("creditNotes.newView.applyNow", { number: invoice.number })
                  : t("creditNotes.newView.applyNoInvoice")
              }}</label>
              <div class="form-text mt-0">
                {{
                  invoice && mine?.invoice
                    ? t("creditNotes.newView.applyNowHelp", { from: amount(owes), to: amount(after) })
                    : t("creditNotes.newView.applyNoInvoiceHelp")
                }}
              </div>
            </div>
            <div class="form-check">
              <input :id="ids.keep" v-model="form.use" class="form-check-input" type="radio" name="use" value="keep" />
              <label class="form-check-label" :for="ids.keep">{{ t("creditNotes.newView.keep") }}</label>
              <div class="form-text mt-0">{{ t("creditNotes.newView.keepHelp") }}</div>
            </div>
            <div v-if="mayRefund" class="form-check">
              <input
                :id="ids.refund"
                v-model="form.use"
                class="form-check-input"
                :class="{ 'is-invalid': fieldError('refund') }"
                type="radio"
                name="use"
                value="refund"
                :disabled="!back"
              />
              <label class="form-check-label" :for="ids.refund">{{ t("creditNotes.newView.refund") }}</label>
              <div v-if="fieldError('refund')" class="invalid-feedback">{{ fieldError("refund") }}</div>
              <div v-else-if="refundHelp" class="form-text mt-0">{{ refundHelp }}</div>
            </div>
          </div>
          <hr />
          <div class="form-check form-switch">
            <input
              :id="ids.email"
              :checked="form.email && addresses.length > 0"
              class="form-check-input"
              :class="{ 'is-invalid': fieldError('email') }"
              type="checkbox"
              role="switch"
              :disabled="addresses.length === 0"
              @change="form.email = ($event.target as HTMLInputElement).checked"
            />
            <label class="form-check-label" :for="ids.email">{{ emailLabel }}</label>
            <div v-if="fieldError('email')" class="invalid-feedback">{{ fieldError("email") }}</div>
            <div v-else-if="nowhere" class="form-text mt-0">{{ nowhere }}</div>
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-4 d-grid gap-4 align-content-start">
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("creditNotes.newView.whenIssued") }}</h2>
          </div>
        </div>
        <div class="card-body" data-test="when-issued">
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("creditNotes.newView.number") }}</span><span class="text-end">{{
              worked?.number ?? ""
            }}</span>
          </div>
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("creditNotes.customer") }}</span><span class="text-end">{{
              mine?.customer?.name ?? t("creditNotes.nothing")
            }}</span>
          </div>
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("creditNotes.newView.credit") }}</span><span class="text-end"
              ><span class="bc-money">{{ amount(mine?.amount ?? 0) }}</span></span
            >
          </div>
          <div v-for="r in rates" :key="`${r.kind}:${r.region}:${r.town}:${r.name}`" class="bc-row-line">
            <span class="text-body-secondary">{{ taxWords.applied(r) }}</span><span class="text-end"
              ><span :class="{ 'text-body-secondary': !form.taxable }"
                ><span class="bc-money">{{ amount(r.amount) }}</span></span
              ></span
            >
          </div>
          <div v-if="noTax" class="bc-row-line">
            <span class="text-body-secondary">{{ taxWords.label(mine?.customer?.country ?? "") }}</span><span
              class="text-end text-body-secondary"
              >{{ noTax }}</span
            >
          </div>
          <template v-if="mine?.invoice && form.use === 'apply'">
            <div class="bc-row-line">
              <span class="text-body-secondary">{{
                t("creditNotes.newView.owesNow", { number: mine.invoice.number })
              }}</span><span class="text-end"
                ><span class="bc-money">{{ amount(owes) }}</span></span
              >
            </div>
            <div class="bc-row-line">
              <span class="text-body-secondary"
                ><b class="text-body">{{ t("creditNotes.newView.owesAfter") }}</b></span
              ><span class="text-end"
                ><b class="bc-money">{{ amount(after) }}</b></span
              >
            </div>
          </template>
          <div v-else-if="form.use === 'refund' && refundedTo" class="bc-row-line">
            <span class="text-body-secondary"
              ><b class="text-body">{{ refundedTo }}</b></span
            ><span class="text-end"
              ><b class="bc-money">{{ amount(mine?.total ?? 0) }}</b></span
            >
          </div>
          <div v-else class="bc-row-line">
            <span class="text-body-secondary"
              ><b class="text-body">{{ t("creditNotes.newView.keptAsCredit") }}</b></span
            ><span class="text-end"
              ><b class="bc-money">{{ amount(mine?.total ?? 0) }}</b></span
            >
          </div>
          <p class="small text-body-secondary mt-3 mb-0">{{ t("creditNotes.newView.gaps") }}</p>
        </div>
      </div>
    </div>
  </div>
</template>
