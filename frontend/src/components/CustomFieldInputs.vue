<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";
import { useI18n } from "vue-i18n";

import { type FieldShape, type FieldValue, type FieldValues, requiredFor } from "@/utils/customFields";

// The business's own fields on a form, one input each, in their order, each in a column of the form's row (col): text
// and a number typed, text up to the 500 characters the server keeps and a number on the keypad that has a decimal
// point; a date picked; yes or no, and one of a list, chosen; several of a list ticked. Under each is what it is for, in
// words (help, by variable) or as the page writes it (the help slot, given the field), or the server's refusal of it,
// which names it as fields.<var>.
//
// A field required of the record, always or while the customer's yes-or-no field says yes (theirs), is marked as the
// form's other required fields are. Text, a number, a date or several of a list that is not says "(optional)", as
// drawn; a choice and yes or no are not marked, as each always shows an answer: "Not set" until one is chosen, and no
// until yes. A choice the record holds that the list no longer offers stays among the choices, as the server keeps it,
// until it is changed.
const props = withDefaults(
  defineProps<{
    fields: FieldShape[];
    modelValue: FieldValues;
    theirs?: FieldValues;
    error?: { field: string; message: string };
    help?: Record<string, string>;
    col?: string;
  }>(),
  { theirs: () => ({}), error: () => ({ field: "", message: "" }), help: () => ({}), col: "col-md-6" },
);
const emit = defineEmits<{ "update:modelValue": [values: FieldValues] }>();
const slots = defineSlots<{ help?(props: { field: FieldShape }): unknown }>();
const { t } = useI18n();
const id = useId();

const idOf = (f: FieldShape): string => `${id}-${f.var}`;
const helpOf = (f: FieldShape): string => props.help[f.var] ?? "";
const errorOf = (f: FieldShape): string => (props.error.field === `fields.${f.var}` ? props.error.message : "");
// helped says whether there is anything under a field but a refusal, which takes its place.
const helped = (f: FieldShape): boolean => !errorOf(f) && (slots.help !== undefined || helpOf(f) !== "");
const optional = (f: FieldShape): boolean => f.kind !== "yes_no" && f.kind !== "one_of";

function text(f: FieldShape): string {
  const v = props.modelValue[f.var];
  return typeof v === "string" ? v : "";
}

function picked(f: FieldShape): string[] {
  const v = props.modelValue[f.var];
  return Array.isArray(v) ? v : [];
}

// The choices offered: the list's, then any the record holds that it no longer has.
function choices(f: FieldShape): string[] {
  const held = f.kind === "several_of" ? picked(f) : text(f) ? [text(f)] : [];
  return [...f.choices, ...held.filter((c) => !f.choices.includes(c))];
}

function set(f: FieldShape, value: FieldValue): void {
  emit("update:modelValue", { ...props.modelValue, [f.var]: value });
}

function typed(f: FieldShape, e: Event): void {
  set(f, (e.target as HTMLInputElement | HTMLSelectElement).value);
}

function tick(f: FieldShape, choice: string, e: Event): void {
  const others = picked(f).filter((c) => c !== choice);
  set(f, (e.target as HTMLInputElement).checked ? [...others, choice] : others);
}
</script>

<template>
  <div v-for="f in fields" :key="f.var" :class="col" :data-field="f.var">
    <component
      :is="f.kind === 'several_of' ? 'div' : 'label'"
      :id="`${idOf(f)}-label`"
      class="form-label"
      :for="f.kind === 'several_of' ? undefined : idOf(f)"
    >
      {{ f.name }}
      <span v-if="requiredFor(f, theirs)" class="text-danger" aria-hidden="true">*</span>
      <span v-else-if="optional(f)" class="text-body-secondary fw-normal">{{ t("customFields.optional") }}</span>
    </component>
    <select
      v-if="f.kind === 'yes_no'"
      :id="idOf(f)"
      class="form-select"
      :class="{ 'is-invalid': errorOf(f) }"
      :value="text(f) === 'yes' ? 'yes' : 'no'"
      :aria-describedby="helped(f) ? `${idOf(f)}-help` : undefined"
      @change="typed(f, $event)"
    >
      <option value="no">{{ t("customFields.no") }}</option>
      <option value="yes">{{ t("customFields.yes") }}</option>
    </select>
    <select
      v-else-if="f.kind === 'one_of'"
      :id="idOf(f)"
      class="form-select"
      :class="{ 'is-invalid': errorOf(f) }"
      :value="text(f)"
      :required="requiredFor(f, theirs)"
      :aria-describedby="helped(f) ? `${idOf(f)}-help` : undefined"
      @change="typed(f, $event)"
    >
      <option value="">{{ t("customFields.notSet") }}</option>
      <option v-for="c in choices(f)" :key="c" :value="c">{{ c }}</option>
    </select>
    <div
      v-else-if="f.kind === 'several_of'"
      :id="idOf(f)"
      role="group"
      :aria-labelledby="`${idOf(f)}-label`"
      :aria-describedby="helped(f) ? `${idOf(f)}-help` : undefined"
    >
      <div v-for="(c, i) in choices(f)" :key="c" class="form-check form-check-inline">
        <input
          :id="`${idOf(f)}-${i}`"
          class="form-check-input"
          :class="{ 'is-invalid': errorOf(f) }"
          type="checkbox"
          :checked="picked(f).includes(c)"
          @change="tick(f, c, $event)"
        />
        <label class="form-check-label" :for="`${idOf(f)}-${i}`">{{ c }}</label>
      </div>
    </div>
    <input
      v-else
      :id="idOf(f)"
      class="form-control"
      :class="{ 'is-invalid': errorOf(f) }"
      :type="f.kind === 'date' ? 'date' : 'text'"
      :inputmode="f.kind === 'number' ? 'decimal' : undefined"
      :maxlength="f.kind === 'text' ? 500 : undefined"
      :value="text(f)"
      :required="requiredFor(f, theirs)"
      :aria-describedby="helped(f) ? `${idOf(f)}-help` : undefined"
      autocomplete="off"
      @input="typed(f, $event)"
    />
    <div v-if="errorOf(f)" class="invalid-feedback d-block">{{ errorOf(f) }}</div>
    <div v-else-if="helped(f)" :id="`${idOf(f)}-help`" class="form-text">
      <slot name="help" :field="f">{{ helpOf(f) }}</slot>
    </div>
  </div>
</template>
