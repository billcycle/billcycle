<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import FileDrop from "@/components/FileDrop.vue";
import { approveQuote, type Given, type Proof, type Quote, uploadProof } from "@/features/quotes/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { callName } from "@/utils/names";

// Approve for them, in the drawing's window over a quote waiting on its customer: staff's record of a yes the customer
// gave them by phone, by email, in person or on paper. It asks who said yes, the contact the quote was sent to unless
// another name is typed; how, by email unless another way is chosen, as drawn; and the day, today unless another is
// chosen, which is never a day to come nor before the quote was last sent. Under the fields, what approving it starts
// at once, as the editor chose: the deposit invoice or an invoice for all of it, and the subscription its monthly lines
// join, or one of their own, which is what approving does when the one they would join has ended.
//
// The proof, if staff have it, is the email the yes came in, saved as a .eml, or the page they signed, as a PDF or a
// picture. It is uploaded as it is chosen, and the box then names it; a file the server refuses is said under the box.
// Marking it approved keeps it with the approval, and until then it is not kept.
//
// What the server refuses is said under the field it names until that field is changed, and anything else, such as
// the quote having been sent again since the page was read, over the buttons. Once approved, the window closes, and
// only then says so (approved), with the quote as its page shows it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ quote: Quote }>();
const emit = defineEmits<{ approved: [quote: Quote] }>();
const { t } = useI18n();
const words = useQuoteWords();
const ids = { by: useId(), how: useId(), on: useId(), proof: useId(), proofError: useId() };

// The ways a yes is given, in the drawing's order.
const WAYS: Given[] = ["phone", "email", "in_person", "paper"];
const form = reactive({ by: "", how: "email" as Given, on: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Quote | null = null;

// The proof uploaded, while it is being, and what was wrong with the last file chosen.
const proof = ref<Proof | null>(null);
const uploading = ref(false);
const proofError = ref("");
// What a proof can be, as the chooser offers it.
const PROOFS = "message/rfc822,application/pdf,image/png,image/jpeg,.eml,.pdf,.png,.jpg,.jpeg";

const contact = computed(() => props.quote.sent_as?.customer.contact ?? "");
const about = computed(() => {
  const name = callName(contact.value);
  return name ? t("quotes.approving.about", { name }) : t("quotes.approving.aboutThem");
});
const amount = (minor: number): string => words.amount(minor, props.quote.currency);

// What approving it starts at once: a line for what it invoices now, and one for its monthly lines, followed by what
// it bills once when the subscription bills that with its first or next invoice.
const rows = computed(() => {
  const x = props.quote;
  const out: { label: string; amount: number; monthly: boolean }[] = [];
  if (x.one_time_as === "deposit" && x.deposit > 0) {
    out.push({ label: t("quotes.approving.deposit"), amount: x.deposit, monthly: false });
  } else if (x.one_time_as === "invoice" && x.total > 0) {
    out.push({ label: t("quotes.approving.invoice"), amount: x.total, monthly: false });
  }
  if (x.monthly_total > 0) {
    const sub = x.subscription;
    const joins = x.monthly_as === "add" && sub && sub.status !== "ended";
    out.push({
      label: joins ? t("quotes.approving.added", { name: sub.name }) : t("quotes.approving.own"),
      amount: x.monthly_total,
      monthly: true,
    });
    if (x.one_time_as === "subscription" && x.total > 0) {
      out.push({
        label: t(joins ? "quotes.approving.withNext" : "quotes.approving.withFirst"),
        amount: x.total,
        monthly: false,
      });
    }
  }
  return out;
});

const ready = computed(() => form.by.trim() !== "" && form.on !== "");
const held = (field: string): string =>
  field === "by" ? form.by : field === "how" ? form.how : field === "on" ? form.on : "";
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const FIELDS = new Set(["by", "how", "on"]);
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !FIELDS.has(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts afresh: the contact, by email, today, and no proof.
watch(open, (now) => {
  if (now) {
    Object.assign(form, { by: contact.value, how: "email", on: props.quote.today });
    refusal.value = null;
    done = null;
    proof.value = null;
    proofError.value = "";
  }
});

async function chooseProof(file: File): Promise<void> {
  uploading.value = true;
  proofError.value = "";
  try {
    proof.value = await uploadProof(props.quote.number, file, file.name);
  } catch (e) {
    proofError.value = errorMessage(e);
  } finally {
    uploading.value = false;
  }
}

async function submit(): Promise<void> {
  if (busy.value || uploading.value || !ready.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = await approveQuote(props.quote.number, {
      by: form.by.trim(),
      how: form.how,
      on: form.on,
      version: props.quote.version,
      proof: proof.value?.id ?? 0,
    });
    if (open.value) {
      open.value = false;
    } else {
      // Closed while it was being approved, before there was anything to say: it was approved all the same, and is
      // told of now, or the page would offer to approve it again.
      closed();
    }
  } catch (e) {
    const field = refusedField(e);
    refusal.value = { field, message: errorMessage(e), seen: held(field) };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("approved", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('quotes.approving.title', { customer: quote.customer.name })"
    @submit="submit"
    @closed="closed"
  >
    <p>{{ about }}</p>
    <div class="row g-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.by">{{ t("quotes.approving.by") }}</label>
        <input
          :id="ids.by"
          v-model="form.by"
          class="form-control"
          :class="{ 'is-invalid': fieldError('by') }"
          maxlength="255"
          autocomplete="off"
        />
        <div v-if="fieldError('by')" class="invalid-feedback">{{ fieldError("by") }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.how">{{ t("quotes.approving.how") }}</label>
        <select :id="ids.how" v-model="form.how" class="form-select" :class="{ 'is-invalid': fieldError('how') }">
          <option v-for="w in WAYS" :key="w" :value="w">{{ t(`quotes.approving.ways.${w}`) }}</option>
        </select>
        <div v-if="fieldError('how')" class="invalid-feedback">{{ fieldError("how") }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.on">{{ t("quotes.approving.on") }}</label>
        <input
          :id="ids.on"
          v-model="form.on"
          type="date"
          class="form-control"
          :class="{ 'is-invalid': fieldError('on') }"
          :min="quote.sent_on || undefined"
          :max="quote.today"
        />
        <div v-if="fieldError('on')" class="invalid-feedback">{{ fieldError("on") }}</div>
      </div>
      <div class="col-sm-6">
        <div :id="ids.proof" class="form-label">
          {{ t("quotes.approving.proof") }}
          <span class="text-body-secondary fw-normal">{{ t("quotes.approving.optional") }}</span>
        </div>
        <FileDrop
          class="py-2"
          :accept="PROOFS"
          :busy="uploading"
          :labelledby="ids.proof"
          :describedby="proofError ? ids.proofError : undefined"
          @choose="chooseProof"
        >
          <template #default="{ open: choose }">
            <i class="bi" :class="proof ? 'bi-paperclip' : 'bi-upload'" aria-hidden="true"></i>
            <button
              type="button"
              class="btn btn-link p-0 text-reset text-decoration-none text-break stretched-link"
              data-test="proof"
              @click="choose"
            >
              {{ proof ? proof.name : t("quotes.approving.attach") }}
            </button>
          </template>
        </FileDrop>
        <div v-if="proofError" :id="ids.proofError" class="invalid-feedback d-block">{{ proofError }}</div>
      </div>
    </div>
    <div v-if="rows.length > 0" class="mt-3" data-test="starts">
      <div v-for="r in rows" :key="r.label" class="bc-row-line">
        <span class="text-body-secondary">{{ r.label }}</span>
        <span class="text-end">
          <I18nT v-if="r.monthly" keypath="quotes.approving.aMonth" scope="global">
            <template #amount
              ><span class="bc-money">{{ amount(r.amount) }}</span></template
            >
          </I18nT>
          <span v-else class="bc-money">{{ amount(r.amount) }}</span>
        </span>
      </div>
    </div>
    <p class="small text-body-secondary mb-0" :class="rows.length > 0 ? 'mt-2' : 'mt-3'">
      {{ t("quotes.approving.record") }}
    </p>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("quotes.approving.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!ready || busy || uploading">
        {{ t("quotes.approving.mark") }}
      </button>
    </template>
  </BaseModal>
</template>
