<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import {
  addCustomField,
  editCustomField,
  removeCustomField,
  type CustomField,
  type FieldForm,
} from "@/features/custom-fields/api";
import { useTemplateWords } from "@/features/email-templates/composables/useTemplateWords";
import { KINDS, RECORDS, listed, varName, type FieldKind, type FieldOn } from "@/utils/customFields";

// Add a field, and Edit of one, which is the same window: the record it is on and its type, its name, the choices of a
// list (one a line), where it shows beyond admin, whether the customer may change it in the portal, and whether it is
// required. Edit keeps the record, the type and the variable the field was added with, so that what records hold stays
// of its type and a template naming it goes on working: those two selects are fixed, and the variable is the field's.
//
// Required can depend on the customer: with it on, and a yes-or-no field on customers to depend on, a select says
// Always, or When that field is yes. A yes-or-no field is always answered, so it is never required.
//
// A project has no PDF, no page in the portal and no email, so a field on projects asks nothing of where it shows: it is
// staff's alone, as the server keeps it.
//
// Edit also removes the field, once asked again, saying how many records hold something in it. Each change answers with
// the whole list, which the page is told once the window has gone (saved). A field an email template writes stays in
// emails until the template no longer writes it: the refusal names the template, as Settings › Email templates does.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ field: CustomField | null; fields: CustomField[] }>();
const emit = defineEmits<{ saved: [fields: CustomField[], said: string] }>();
const { t } = useI18n();
const templates = useTemplateWords();
const ids = {
  on: useId(),
  kind: useId(),
  name: useId(),
  choices: useId(),
  choicesHelp: useId(),
  pdf: useId(),
  portal: useId(),
  emails: useId(),
  edits: useId(),
  required: useId(),
};
const nameField = useTemplateRef<HTMLInputElement>("nameField");

const form = reactive({
  on: "customer" as FieldOn,
  kind: "text" as FieldKind,
  name: "",
  choices: "",
  onPdf: false,
  inPortal: false,
  inEmails: false,
  customerEdits: false,
  required: false,
  requiredWhen: "",
});
const busy = ref(false);
const removing = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");
// The fields the window says a refusal of under themselves; any other is said above them.
const PLACED = ["on", "kind", "name", "choices", "required_when"];

watch(open, (now) => {
  if (!now) {
    return;
  }
  const f = props.field;
  Object.assign(form, {
    on: f?.on ?? "customer",
    kind: f?.kind ?? "text",
    name: f?.name ?? "",
    choices: f?.choices.join("\n") ?? "",
    onPdf: f?.on_pdf ?? false,
    inPortal: f?.in_portal ?? false,
    inEmails: f?.in_emails ?? false,
    customerEdits: f?.customer_edits ?? false,
    required: f?.required ?? false,
    requiredWhen: f?.required_when ?? "",
  });
  Object.assign(error, { field: "", message: "" });
  removing.value = false;
});

const title = computed(() =>
  props.field ? t("customFields.editField", { name: props.field.name }) : t("customFields.add"),
);
const onCustomers = computed(() => form.on === "customer");
const onProjects = computed(() => form.on === "project");
// The yes-or-no fields on customers Required can depend on: every one but the field itself.
const conditions = computed(() =>
  props.fields.filter((f) => f.on === "customer" && f.kind === "yes_no" && f.id !== props.field?.id),
);
const variable = computed(() => {
  const name = props.field ? props.field.var : varName(form.name);
  return `{{${form.on}.${name || "…"}}}`;
});

// What the change answered, kept until the window has gone.
let answer: { fields: CustomField[]; said: string } | null = null;

async function send(change: () => Promise<CustomField[]>, said: string): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    answer = { fields: await change(), said };
    if (open.value) {
      open.value = false;
    } else {
      // Closed before the answer came: the change was made all the same, and the page shows it now.
      closed();
    }
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: written(e) || errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

// written says which email template a refusal to remove the field, or to take it out of emails, was over: the server
// names the template by its email's kind, and the language of the version that writes the field.
function written(e: unknown): string {
  if (!isRefusal(e, "in_use") || typeof e.details.template !== "string") {
    return "";
  }
  return t(e.details.field === "in_emails" ? "customFields.writtenInEmails" : "customFields.writtenRemove", {
    template: templates.name(e.details.template),
    language: templates.language(String(e.details.language)),
    variable: `{{${String(e.details.var)}}}`,
    name: props.field?.name ?? "",
  });
}

function save(): void {
  const f = props.field;
  if (busy.value) {
    return;
  }
  if (removing.value && f) {
    void send(() => removeCustomField(f.id), t("customFields.removed", { name: f.name }));
    return;
  }
  const required = form.required && form.kind !== "yes_no";
  const sent: FieldForm = {
    on: form.on,
    kind: form.kind,
    name: form.name.trim(),
    choices: listed(form.kind) ? form.choices.split("\n") : [],
    on_pdf: !onProjects.value && form.onPdf,
    in_portal: !onProjects.value && form.inPortal,
    in_emails: !onProjects.value && form.inEmails,
    customer_edits: onCustomers.value && form.inPortal && form.customerEdits,
    required,
    required_when: required ? form.requiredWhen : "",
  };
  if (f) {
    void send(() => editCustomField(f.id, sent), t("customFields.saved", { name: sent.name }));
    return;
  }
  void send(() => addCustomField(sent), t("customFields.added", { name: sent.name }));
}

function closed(): void {
  if (answer) {
    emit("saved", answer.fields, answer.said);
    answer = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save" @shown="nameField?.focus()" @closed="closed">
    <div v-if="error.message && !PLACED.includes(error.field)" class="alert alert-danger" role="alert">
      {{ error.message }}
    </div>
    <div v-if="removing && field" class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("customFields.removeAsk", { name: field.name }) }}</b>
        {{
          field.values > 0
            ? t("customFields.removeHeld", { n: field.values }, field.values)
            : t("customFields.removeEmpty")
        }}
      </div>
    </div>
    <template v-else>
      <div class="row g-3">
        <div class="col-sm-6">
          <label class="form-label" :for="ids.on">{{ t("customFields.onLabel") }}</label>
          <select
            :id="ids.on"
            v-model="form.on"
            class="form-select"
            :class="{ 'is-invalid': fieldError('on') }"
            :disabled="!!field"
          >
            <option v-for="r in RECORDS" :key="r" :value="r">{{ t(`customFields.records.${r}`) }}</option>
          </select>
          <div v-if="fieldError('on')" class="invalid-feedback">{{ fieldError("on") }}</div>
        </div>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.kind">{{ t("customFields.type") }}</label>
          <select
            :id="ids.kind"
            v-model="form.kind"
            class="form-select"
            :class="{ 'is-invalid': fieldError('kind') }"
            :disabled="!!field"
          >
            <option v-for="k in KINDS" :key="k" :value="k">{{ t(`customFields.kinds.${k}`) }}</option>
          </select>
          <div v-if="fieldError('kind')" class="invalid-feedback">{{ fieldError("kind") }}</div>
        </div>
        <div class="col-12">
          <label class="form-label" :for="ids.name">{{ t("customFields.name") }}</label>
          <input
            :id="ids.name"
            ref="nameField"
            v-model="form.name"
            class="form-control"
            :class="{ 'is-invalid': fieldError('name') }"
            maxlength="100"
            autocomplete="off"
            required
          />
          <div v-if="fieldError('name')" class="invalid-feedback">{{ fieldError("name") }}</div>
        </div>
        <div v-if="listed(form.kind)" class="col-12">
          <label class="form-label" :for="ids.choices">{{ t("customFields.choices") }}</label>
          <textarea
            :id="ids.choices"
            v-model="form.choices"
            class="form-control"
            :class="{ 'is-invalid': fieldError('choices') }"
            rows="3"
            :aria-describedby="ids.choicesHelp"
          ></textarea>
          <div :id="ids.choicesHelp" class="form-text">{{ t("customFields.choicesHelp") }}</div>
          <div v-if="fieldError('choices')" class="invalid-feedback d-block">{{ fieldError("choices") }}</div>
        </div>
        <fieldset v-if="!onProjects" class="col-12">
          <legend class="form-label fs-6">{{ t("customFields.showsLabel") }}</legend>
          <div class="d-grid gap-1">
            <div class="form-check">
              <input :id="ids.pdf" v-model="form.onPdf" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.pdf">{{ t("customFields.onPdf") }}</label>
            </div>
            <div class="form-check">
              <input :id="ids.portal" v-model="form.inPortal" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.portal">{{ t("customFields.inPortal") }}</label>
            </div>
            <div class="form-check">
              <input :id="ids.emails" v-model="form.inEmails" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.emails">{{ t("customFields.inEmailsCheck") }}</label>
            </div>
          </div>
        </fieldset>
        <div v-if="onCustomers || form.kind !== 'yes_no'" class="col-12 d-grid gap-1">
          <div v-if="onCustomers" class="form-check form-switch">
            <input
              :id="ids.edits"
              v-model="form.customerEdits"
              class="form-check-input"
              type="checkbox"
              role="switch"
              :disabled="!form.inPortal"
            />
            <label class="form-check-label" :for="ids.edits">{{ t("customFields.customerEdits") }}</label>
          </div>
          <template v-if="form.kind !== 'yes_no'">
            <div class="form-check form-switch">
              <input
                :id="ids.required"
                v-model="form.required"
                class="form-check-input"
                type="checkbox"
                role="switch"
              />
              <label class="form-check-label" :for="ids.required">{{ t("customFields.requiredSwitch") }}</label>
            </div>
            <template v-if="form.required && conditions.length > 0">
              <select
                v-model="form.requiredWhen"
                class="form-select"
                :class="{ 'is-invalid': fieldError('required_when') }"
                :aria-label="t('customFields.requiredWhich')"
              >
                <option value="">{{ t("customFields.always") }}</option>
                <option v-for="c in conditions" :key="c.id" :value="c.var">
                  {{ t("customFields.whenYes", { name: c.name }) }}
                </option>
              </select>
              <div v-if="fieldError('required_when')" class="invalid-feedback d-block">
                {{ fieldError("required_when") }}
              </div>
            </template>
          </template>
        </div>
      </div>
      <p class="small text-body-secondary mt-3 mb-0">
        {{ t("customFields.inTemplates") }} <code>{{ variable }}</code>
      </p>
    </template>
    <template #footer>
      <template v-if="removing">
        <button type="button" class="btn btn-outline-secondary" :disabled="busy" @click="removing = false">
          {{ t("customFields.keep") }}
        </button>
        <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("customFields.removeSubmit") }}</button>
      </template>
      <template v-else>
        <button
          v-if="field"
          type="button"
          class="btn btn-outline-danger me-auto"
          :disabled="busy"
          @click="removing = true"
        >
          {{ t("customFields.remove") }}
        </button>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="busy">
          {{ field ? t("customFields.save") : t("customFields.addSubmit") }}
        </button>
      </template>
    </template>
  </BaseModal>
</template>
