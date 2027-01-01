<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import type { Quote, QuoteEmail, Sending } from "@/features/quotes/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { sentences } from "@/utils/lists";

// The send window, as the drawing's: whom the email goes to, its subject and its message, as the customer's template
// writes them until they are changed here, and whether it carries the PDF, as Settings › Invoices & quotes says. Each
// address gets a link of its own, which the email's button opens. The editor opens it to send a draft, or to send a
// quote waiting on its customer again with what was changed; a quote's page opens it to extend one (extend), with a new
// last day first, which starts as today and as many days after as Settings says a quote is good for.
//
// The email is asked for each time the window opens (load), so that it says what the quote says now. What the server
// refuses is said under the field it names until that field is changed, and anything else under the fields. Once
// sent, the window closes, and only then says so (sent), so that a page that moves on when it hears does not take the
// window away half closed.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  number: string;
  // Whom the quote is for, as its contact is called ("Ava"), for the note; "" or left out for a customer with no
  // contact.
  who?: string;
  extend?: boolean;
  // The business's today, before which no last day can be chosen.
  today?: string;
  load: () => Promise<QuoteEmail>;
  send: (email: Sending) => Promise<Quote>;
}>();
const emit = defineEmits<{ sent: [quote: Quote] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t } = useI18n();
const business = useBusinessStore();
const session = useAdminSessionStore();
const ids = { valid: useId(), to: useId(), subject: useId(), message: useId(), attach: useId() };

const form = reactive({ to: [] as string[], subject: "", message: "", attach: true, validUntil: "" });
const loaded = ref(false);
const loadError = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);

// held is what a field holds, as a refusal of it saw it.
function held(field: string): string {
  switch (field) {
    case "to":
      return JSON.stringify(form.to);
    case "subject":
      return form.subject;
    case "message":
      return form.message;
    case "valid_until":
      return form.validUntil;
    default:
      return "";
  }
}
const FIELDS = new Set(["to", "subject", "message", "valid_until"]);
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
// A refusal of a field the window does not have, such as the editor's, is said under the fields, as is the rest.
const formError = computed(() =>
  standing.value && (!FIELDS.has(standing.value.field) || (standing.value.field === "valid_until" && !props.extend))
    ? standing.value.message
    : "",
);

// The note under the fields: the email's button opens this quote alone, and, while Settings › Customer portal lets a
// quote's link answer it, that whoever it is for can approve it there with a typed name, or decline it, as the drawing
// says. With the link unable to, approving needs a sign-in, which the link offers, so the note says no more. Approving a
// quote bills its customer, so one sent by somebody who may not do that is answered by those who approve quotes for the
// customer alone, wherever else it is sent, which the note says to them.
const note = computed(() => {
  if (!business.portal.approve_from_link) {
    return t("quotes.sending.note");
  }
  const answers = props.who ? t("quotes.sending.noteAnswers", { who: props.who }) : t("quotes.sending.noteAnswersThey");
  return session.can("invoices.send") ? answers : sentences([answers, t("quotes.sending.noteReads")]);
});

// Each time it opens, the window starts again from the email as the template writes it. What comes of an email asked
// for by an opening before this one, which was closed while it was being read, is not this one's.
let opening = 0;
watch(
  open,
  async (now) => {
    const mine = ++opening;
    if (!now) {
      return;
    }
    loaded.value = false;
    loadError.value = "";
    refusal.value = null;
    try {
      const e = await props.load();
      if (mine === opening) {
        Object.assign(form, {
          to: [...e.to],
          subject: e.subject,
          message: e.message,
          attach: e.attach_pdf,
          validUntil: e.valid_until,
        });
        loaded.value = true;
      }
    } catch (e) {
      if (mine === opening) {
        loadError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);

async function submit(): Promise<void> {
  if (busy.value || !loaded.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  const email: Sending = { to: form.to, subject: form.subject, message: form.message, attach_pdf: form.attach };
  if (props.extend) {
    email.valid_until = form.validUntil;
  }
  try {
    handOn("sent", await props.send(email));
  } catch (e) {
    const field = refusedField(e);
    refusal.value = { field, message: whyNot(e), seen: held(field) };
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="extend ? t('quotes.sending.extendTitle', { number }) : t('quotes.sending.title', { number })"
    size="lg"
    @submit="submit"
    @closed="closed"
  >
    <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
    <template v-else-if="loaded">
      <div v-if="extend" class="mb-3">
        <label class="form-label" :for="ids.valid">{{ t("quotes.validUntil") }}</label>
        <input
          :id="ids.valid"
          v-model="form.validUntil"
          type="date"
          class="form-control"
          :class="{ 'is-invalid': fieldError('valid_until') }"
          :min="today"
          required
        />
        <div v-if="fieldError('valid_until')" class="invalid-feedback">{{ fieldError("valid_until") }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.to">{{ t("quotes.sending.to") }}</label>
        <RecipientsField
          :id="ids.to"
          v-model="form.to"
          :label="t('quotes.sending.to')"
          :placeholder="t('quotes.sendToAdd')"
          :invalid="fieldError('to') !== ''"
        />
        <div v-if="fieldError('to')" class="invalid-feedback d-block">{{ fieldError("to") }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.subject">{{ t("quotes.sending.subject") }}</label>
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
        <label class="form-label" :for="ids.message">{{ t("quotes.sending.message") }}</label>
        <textarea
          :id="ids.message"
          v-model="form.message"
          class="form-control"
          :class="{ 'is-invalid': fieldError('message') }"
          rows="6"
        ></textarea>
        <div v-if="fieldError('message')" class="invalid-feedback">{{ fieldError("message") }}</div>
      </div>
      <div class="form-check form-switch">
        <input :id="ids.attach" v-model="form.attach" class="form-check-input" type="checkbox" role="switch" />
        <label class="form-check-label" :for="ids.attach">{{ t("quotes.sending.attach") }}</label>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start mt-3 small mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ note }}</div>
      </div>
      <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("quotes.sending.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="!loaded || busy">
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("quotes.sending.send") }}
      </button>
    </template>
  </BaseModal>
</template>
