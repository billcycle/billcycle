<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import type { CustomerRef } from "@/features/invoices/api";
import { getChoices, getOpen, recordPayment, type Method } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { FieldShape, FieldValues } from "@/utils/customFields";
import { money } from "@/utils/money";

// Recording a payment from each of several customers at once, for the invoices chosen of theirs on the invoices list,
// in a window over it, as Record payments opens it when those owed are more than one customer's: a payment is one
// customer's, and in one currency, so each customer's invoices in each currency make one (payments). The drawing has no
// such window: it is made of the Record a payment window's fields and words. Each payment pays exactly what its
// invoices owe, so nothing of it is left over: it lists each customer with what their payment comes to and a line for
// each invoice, read afresh from what is open as the window opens, as an invoice paid or voided since the list was read
// is passed over and said to be no longer open. It asks once for the day they were paid (today unless another is
// chosen, and never a day to come) and how, as Settings › Payments offers the ways, the first unless another is chosen;
// and for each customer a reference of its own (a check's number), the business's own fields a payment from them must
// hold, as the server says, and the receipt, emailed to every address their invoices go to unless turned off, with no
// switch for a customer whose invoices go nowhere. Record waits until every field required holds something.
//
// Record makes each payment in turn as Record a payment makes one, through the same endpoint, then says what came of
// each, what was recorded and what was not and why, and hands the list the word to be read again (done). Closed before
// it has finished, it says so in notices instead. What the list passed over as it opened it (passedOver) is said under
// the customers, with those no longer open.
export interface Chosen {
  customer: CustomerRef;
  currency: string;
  // The numbers of the invoices chosen of theirs in the currency, as the list shows them.
  numbers: string[];
}
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ payments: Chosen[]; passedOver: string[] }>();
const emit = defineEmits<{ done: [] }>();
const tell = useLateEmit(emit);
const { t, locale } = useI18n();
const words = usePaymentWords();
const toasts = usePageToasts();
const ids = { paidOn: useId(), how: useId(), row: useId() };

// Row is one payment the window records: whose, in which currency, the invoices it pays and what each owes, where its
// receipt goes and the fields it must hold; and what is typed and chosen for it.
interface Row {
  key: string;
  customer: CustomerRef;
  currency: string;
  invoices: { number: string; balance: number }[];
  sendTo: string[];
  fields: FieldShape[];
  reference: string;
  emailReceipt: boolean;
  values: FieldValues;
}
// Said is what came of recording one: recorded (ok), or why not.
interface Said {
  key: string;
  ok: boolean;
  text: string;
}
const form = reactive({ paidOn: "", method: "check" as Method });
const methods = ref<Method[]>([]);
const today = ref("");
const rows = ref<Row[]>([]);
const notOpen = ref(0);
const reading = ref(false);
const readError = ref("");
const busy = ref(false);
const said = ref<Said[] | null>(null);
// Each opening is a run of its own: what is read or recorded for one opened before is no longer this window's to say.
let run = 0;

const total = (r: Row): number => r.invoices.reduce((sum, inv) => sum + inv.balance, 0);
const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const passed = computed(() => {
  const all = [
    ...props.passedOver,
    ...(notOpen.value ? [t("invoices.recordPassed.notOpen", { n: count(notOpen.value) })] : []),
  ];
  return all.length ? t("invoices.recordPassed.passedOver", { list: and(all) }) : "";
});
// Under each of the business's fields, that it is one, as the Record a payment window says.
const helpOf = (fields: FieldShape[]): Record<string, string> =>
  Object.fromEntries(fields.map((f) => [f.var, t("customFields.help")]));
// A field holds something once text is typed in it, or a choice of a list is ticked.
const holds = (r: Row, f: FieldShape): boolean => {
  const v = r.values[f.var];
  return Array.isArray(v) ? v.length > 0 : (v ?? "").trim() !== "";
};
const ready = computed(
  () =>
    !reading.value &&
    rows.value.length > 0 &&
    form.paidOn !== "" &&
    rows.value.every((r) => r.fields.every((f) => holds(r, f))),
);

watch(open, (now) => {
  if (now) {
    void start();
  }
});

// start reads what recording offers and what is open of each customer's, and lists what each payment pays: the
// invoices chosen that are still open, each for what can be paid of it now.
async function start(): Promise<void> {
  const mine = ++run;
  const asked = props.payments.map((p) => ({ ...p, numbers: [...p.numbers] }));
  Object.assign(form, { paidOn: "", method: "check" });
  rows.value = [];
  notOpen.value = 0;
  readError.value = "";
  said.value = null;
  busy.value = false;
  reading.value = true;
  const slugs = [...new Set(asked.map((p) => p.customer.slug))];
  try {
    const [choices, ...opens] = await Promise.all([getChoices(), ...slugs.map((slug) => getOpen(slug))]);
    if (mine !== run) {
      return;
    }
    today.value = choices.today;
    methods.value = choices.methods;
    // Settings › Payments always offers one way at least.
    Object.assign(form, { paidOn: choices.today, method: choices.methods[0] ?? "check" });
    let gone = 0;
    rows.value = asked.flatMap((p) => {
      const o = opens[slugs.indexOf(p.customer.slug)]!;
      const invoices = o.invoices
        .filter((inv) => inv.currency === p.currency && p.numbers.includes(inv.number))
        .map((inv) => ({ number: inv.number, balance: inv.balance }));
      gone += p.numbers.length - invoices.length;
      if (!invoices.length) {
        return [];
      }
      return [
        {
          key: `${p.customer.slug} ${p.currency}`,
          customer: o.customer,
          currency: p.currency,
          invoices,
          sendTo: o.send_to,
          fields: o.payment_fields,
          reference: "",
          emailReceipt: true,
          values: {},
        },
      ];
    });
    notOpen.value = gone;
  } catch (e) {
    if (mine === run) {
      readError.value = errorMessage(e);
    }
  } finally {
    if (mine === run) {
      reading.value = false;
    }
  }
}

async function submit(): Promise<void> {
  if (!ready.value || busy.value || said.value) {
    return;
  }
  const mine = run;
  busy.value = true;
  const out: Said[] = [];
  for (const r of rows.value) {
    try {
      const p = await recordPayment({
        customer: r.customer.slug,
        amount: total(r),
        received_on: form.paidOn,
        method: form.method,
        reference: r.reference,
        invoices: r.invoices.map((inv) => ({ number: inv.number, amount: inv.balance })),
        left_over: "",
        email_receipt: r.emailReceipt && r.sendTo.length > 0,
        fields: { ...r.values },
      });
      out.push({
        key: r.key,
        ok: true,
        text: t("payments.new.recorded", {
          number: p.number,
          amount: amount(p.amount, p.currency),
          customer: p.customer.name,
        }),
      });
    } catch (e) {
      out.push({
        key: r.key,
        ok: false,
        text: t("invoices.recordSeveral.failed", { customer: r.customer.name, why: errorMessage(e) }),
      });
    }
  }
  tell("done");
  if (mine === run && open.value && !toasts.gone()) {
    busy.value = false;
    said.value = out;
    return;
  }
  // Closed, opened afresh or gone with its page before it had finished: what came of each is said all the same, or the
  // list would be left to say it alone.
  for (const s of out) {
    if (s.ok) {
      toasts.success(s.text);
    } else {
      toasts.error(s.text);
    }
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('invoices.recordSeveral.title')" size="lg" @submit="submit">
    <div v-if="readError" class="alert alert-danger mb-0" role="alert">{{ readError }}</div>
    <ul v-else-if="said" class="list-unstyled d-grid gap-2 mb-0" data-test="record-said">
      <li v-for="s in said" :key="s.key" class="d-flex align-items-start gap-2">
        <i
          class="bi flex-none mt-1"
          :class="s.ok ? 'bi-check-circle-fill text-success' : 'bi-exclamation-triangle-fill text-danger'"
          aria-hidden="true"
        ></i>
        <span class="min-w-0 text-break">{{ s.text }}</span>
      </li>
    </ul>
    <template v-else-if="!reading">
      <p>{{ t("invoices.recordSeveral.about") }}</p>
      <div class="row g-3 mb-3">
        <div class="col-sm-6">
          <label class="form-label" :for="ids.paidOn">{{ t("payments.dialog.paidOn") }}</label>
          <input :id="ids.paidOn" v-model="form.paidOn" type="date" class="form-control" :max="today" />
        </div>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.how">{{ t("payments.dialog.how") }}</label>
          <select :id="ids.how" v-model="form.method" class="form-select">
            <option v-for="m in methods" :key="m" :value="m">{{ words.methodName(m) }}</option>
          </select>
        </div>
      </div>
      <div v-if="rows.length" class="list-group">
        <fieldset v-for="(r, i) in rows" :key="r.key" class="list-group-item" :data-customer="r.customer.slug">
          <legend class="fs-6 mb-1">
            <span class="d-flex flex-wrap align-items-baseline column-gap-2">
              <span class="fw-semibold flex-grow-1 min-w-0 text-break">{{ r.customer.name }}</span>
              <span class="fw-semibold bc-money">{{ amount(total(r), r.currency) }}</span>
            </span>
          </legend>
          <div class="small text-body-secondary mb-2">
            <div v-for="inv in r.invoices" :key="inv.number" class="d-flex justify-content-between column-gap-2">
              <span>{{ t("payments.new.to", { number: inv.number }) }}</span>
              <span class="bc-money">{{ amount(inv.balance, r.currency) }}</span>
            </div>
          </div>
          <div class="row g-3">
            <div class="col-sm-6">
              <label class="form-label" :for="`${ids.row}-${i}-reference`">
                {{ t("payments.dialog.reference") }}
                <span class="fw-normal text-body-secondary">{{ t("payments.dialog.optional") }}</span>
              </label>
              <input
                :id="`${ids.row}-${i}-reference`"
                v-model="r.reference"
                class="form-control"
                :placeholder="t('payments.new.referencePlaceholder')"
                maxlength="200"
                autocomplete="off"
              />
            </div>
            <CustomFieldInputs v-model="r.values" :fields="r.fields" :help="helpOf(r.fields)" col="col-sm-6" />
            <div v-if="r.sendTo.length" class="col-12">
              <div class="form-check form-switch">
                <input
                  :id="`${ids.row}-${i}-receipt`"
                  v-model="r.emailReceipt"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                />
                <label class="form-check-label" :for="`${ids.row}-${i}-receipt`">{{
                  t("payments.dialog.emailReceipt", { to: words.toWhom(r.sendTo) })
                }}</label>
              </div>
            </div>
          </div>
        </fieldset>
      </div>
      <p v-if="passed" class="small text-body-secondary mt-3 mb-0">{{ passed }}</p>
    </template>
    <template #footer>
      <button v-if="said" type="button" class="btn btn-primary" data-bs-dismiss="modal">{{ t("modal.close") }}</button>
      <template v-else>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
          {{ t("payments.dialog.cancel") }}
        </button>
        <button type="submit" class="btn btn-primary" :disabled="!ready || busy">
          {{ t("invoices.recordSeveral.record", { n: count(rows.length) }, rows.length) }}
        </button>
      </template>
    </template>
  </BaseModal>
</template>
