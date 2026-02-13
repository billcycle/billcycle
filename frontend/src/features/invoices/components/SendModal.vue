<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import type { Email, Outgoing, Sent } from "@/features/invoices/api";

// The send window, as the drawing's: who the email goes to, its subject and its message, each as the customer's
// template writes them until they are changed here, and what sending does. The editor opens it to send a draft, which
// sending numbers (again false), and an invoice's page to send one again (again true), with a link of its own for each
// address. The email is asked for each time the window opens (load), so that it says what the invoice says as it was
// last kept; send sends it.
//
// What the server refuses is said under the field it names until that field is changed, and anything else under the
// fields. Once sent, the window closes, and only then says so (sent), so that a page that moves on when it hears does
// not take the window away half closed. The drawing's Attach the PDF joins with the PDF, and Send later with sending
// later.
//
// A draft's number is the next one when the window opens, and its email is written for it; but another invoice may be
// sent first, or the count raised, while the window is open. The server then refuses the draft rather than email a
// number it will not have, and names the one sending gives now: the window writes that one in where the email named the
// old, and says so above Send, so that the email is checked before it goes.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  // Who the invoice is to, as the title names them.
  customer: string;
  again?: boolean;
  load: () => Promise<Email>;
  send: (email: Outgoing) => Promise<Sent>;
}>();
const emit = defineEmits<{ sent: [invoice: Sent] }>();
const { t } = useI18n();
const ids = { to: useId(), toHelp: useId(), subject: useId(), message: useId() };

const form = reactive({ to: [] as string[], subject: "", message: "" });
const email = ref<Email | null>(null);
const loadError = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
const moved = ref<{ was: string; now: string } | null>(null);
let done: Sent | null = null;

// held is what a field holds, as a refusal of it saw it.
function held(field: string): string {
  switch (field) {
    case "to":
      return JSON.stringify(form.to);
    case "subject":
      return form.subject;
    case "message":
      return form.message;
    default:
      return "";
  }
}
const FIELDS = new Set(["to", "subject", "message"]);
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !FIELDS.has(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts again from the email as the template writes it.
watch(
  open,
  async (now) => {
    if (!now) {
      return;
    }
    done = null;
    email.value = null;
    loadError.value = "";
    refusal.value = null;
    moved.value = null;
    try {
      const e = await props.load();
      if (open.value) {
        // A copy, the window's own, as it may write another number in.
        email.value = { ...e };
        Object.assign(form, { to: [...e.to], subject: e.subject, message: e.message });
      }
    } catch (e) {
      loadError.value = errorMessage(e);
    }
  },
  { immediate: true },
);

const note = computed(() =>
  props.again ? t("invoices.sending.againNote") : t("invoices.sending.numberNote", { number: email.value?.number }),
);

// numberNow is the number a refusal says sending gives the draft now, when it refused an email written for another.
function numberNow(e: unknown): string {
  return isRefusal(e, "number_changed") && typeof e.details.number === "string" ? e.details.number : "";
}

// swapped is text with was, where it is named as a whole rather than as part of a longer number or word, written now.
function swapped(text: string, was: string, now: string): string {
  const name = was.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return text.replace(new RegExp(`(?<![\\p{L}\\p{N}])${name}(?![\\p{L}\\p{N}])`, "gu"), () => now);
}

async function submit(): Promise<void> {
  const shown = email.value;
  if (busy.value || !shown) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  moved.value = null;
  const outgoing: Outgoing = { to: form.to, subject: form.subject, message: form.message };
  if (!props.again) {
    outgoing.number = shown.number;
  }
  try {
    done = await props.send(outgoing);
    open.value = false;
  } catch (e) {
    const now = numberNow(e);
    if (now && outgoing.number) {
      form.subject = swapped(form.subject, outgoing.number, now);
      form.message = swapped(form.message, outgoing.number, now);
      moved.value = { was: outgoing.number, now };
      shown.number = now;
    } else {
      const field = refusedField(e);
      refusal.value = { field, message: errorMessage(e), seen: held(field) };
    }
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("sent", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('invoices.sending.title', { name: customer })"
    size="lg"
    @submit="submit"
    @closed="closed"
  >
    <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
    <template v-else-if="email">
      <div class="mb-3">
        <label class="form-label" :for="ids.to">{{ t("invoices.sending.to") }}</label>
        <RecipientsField
          :id="ids.to"
          v-model="form.to"
          :label="t('invoices.sending.to')"
          :placeholder="t('invoices.sending.toAdd')"
          :invalid="fieldError('to') !== ''"
          :describedby="ids.toHelp"
        />
        <div v-if="fieldError('to')" class="invalid-feedback d-block">{{ fieldError("to") }}</div>
        <div :id="ids.toHelp" class="form-text">{{ t("invoices.sending.toHelp", { name: customer }) }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.subject">{{ t("invoices.sending.subject") }}</label>
        <input
          :id="ids.subject"
          v-model="form.subject"
          class="form-control"
          :class="{ 'is-invalid': fieldError('subject') }"
          autocomplete="off"
        />
        <div v-if="fieldError('subject')" class="invalid-feedback">{{ fieldError("subject") }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.message">{{ t("invoices.sending.message") }}</label>
        <textarea
          :id="ids.message"
          v-model="form.message"
          class="form-control"
          :class="{ 'is-invalid': fieldError('message') }"
          rows="6"
        ></textarea>
        <div v-if="fieldError('message')" class="invalid-feedback">{{ fieldError("message") }}</div>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start small mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ note }}</div>
      </div>
      <div v-if="moved" class="alert alert-warning d-flex gap-2 align-items-start small mt-3 mb-0" role="alert">
        <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("invoices.sending.renumbered", moved) }}</div>
      </div>
      <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("invoices.sending.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="!email || busy">
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("invoices.sending.send") }}
      </button>
    </template>
  </BaseModal>
</template>
