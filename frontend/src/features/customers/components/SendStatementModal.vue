<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  customerStatement,
  getStatementEmail,
  sendStatement,
  type SentStatement,
  type StatementEmail,
} from "@/features/customers/api";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import { calendarDay } from "@/utils/dates";

// The window that emails a customer their statement, laid out as the one that sends an invoice is: who it goes to, its
// subject and its message, each as the customer's template writes them until they are changed here, and the day the
// statement starts, the start of last month until another is chosen. It runs to today, and its PDF is always attached,
// as the email is about nothing else: See the PDF opens it as it would go.
//
// The email is asked for each time the window opens, so that it says where the account stands now. What the server
// refuses is said under the field it names until that field is changed, and anything else under the fields. Once sent,
// the window closes, and only then says so (sent), so that a page that moves on when it hears does not take the window
// away half closed.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ slug: string; customer: string }>();
const emit = defineEmits<{ sent: [statement: SentStatement] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t } = useI18n();
const ids = {
  to: useId(),
  toHelp: useId(),
  subject: useId(),
  message: useId(),
  from: useId(),
  fromHelp: useId(),
};

const form = reactive({ to: [] as string[], subject: "", message: "", from: "" });
const email = ref<StatementEmail | null>(null);
const loadError = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);

// held is what a field holds, as a refusal of it saw it.
type Field = keyof typeof form;
const isField = (field: string): field is Field => Object.hasOwn(form, field);
const held = (field: string): string => (isField(field) ? JSON.stringify(form[field]) : "");
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const fieldError = (field: Field): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !isField(standing.value.field) ? standing.value.message : ""));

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
    email.value = null;
    loadError.value = "";
    refusal.value = null;
    try {
      const e = await getStatementEmail(props.slug);
      if (mine === opening) {
        email.value = e;
        Object.assign(form, { to: [...e.to], subject: e.subject, message: e.message, from: e.from });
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
  if (busy.value || !email.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    handOn("sent", await sendStatement(props.slug, { ...form }));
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
    :title="t('customers.statements.title', { name: customer })"
    size="lg"
    @submit="submit"
    @closed="closed"
  >
    <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
    <template v-else-if="email">
      <div class="mb-3">
        <label class="form-label" :for="ids.to">{{ t("customers.statements.to") }}</label>
        <RecipientsField
          :id="ids.to"
          v-model="form.to"
          :label="t('customers.statements.to')"
          :placeholder="t('customers.statements.toAdd')"
          :invalid="fieldError('to') !== ''"
          :describedby="ids.toHelp"
        />
        <div v-if="fieldError('to')" class="invalid-feedback d-block">{{ fieldError("to") }}</div>
        <div :id="ids.toHelp" class="form-text">{{ t("customers.statements.toHelp", { name: customer }) }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.subject">{{ t("customers.statements.subject") }}</label>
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
        <label class="form-label" :for="ids.message">{{ t("customers.statements.message") }}</label>
        <textarea
          :id="ids.message"
          v-model="form.message"
          class="form-control"
          :class="{ 'is-invalid': fieldError('message') }"
          rows="5"
        ></textarea>
        <div v-if="fieldError('message')" class="invalid-feedback">{{ fieldError("message") }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.from">{{ t("customers.statements.from") }}</label>
        <div class="d-flex flex-wrap align-items-center gap-3">
          <input
            :id="ids.from"
            v-model="form.from"
            type="date"
            class="form-control w-auto"
            :class="{ 'is-invalid': fieldError('from') }"
            :max="email.today"
            :aria-describedby="ids.fromHelp"
          />
          <a
            :href="customerStatement(slug, form.from)"
            target="_blank"
            rel="noopener"
            class="d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("customers.statements.see") }}
          </a>
        </div>
        <div v-if="fieldError('from')" class="invalid-feedback d-block">{{ fieldError("from") }}</div>
        <div :id="ids.fromHelp" class="form-text">
          {{ t("customers.statements.fromHelp", { day: calendarDay(email.today) }) }}
        </div>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start small mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("customers.statements.note") }}</div>
      </div>
      <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("customers.statements.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="!email || busy">
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("customers.statements.send") }}
      </button>
    </template>
  </BaseModal>
</template>
