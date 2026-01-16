<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { nextTick, ref } from "vue";
import { useI18n } from "vue-i18n";

// A secret setting's control, such as the mail server's password. One saved is sealed on the server and never sent to
// the page, so it shows as dots with Replace, which opens a field to type a new one in; "Keep the saved one" closes it
// again. A field left empty with one saved removes it when saved, which the row's source line says. With none saved,
// it is a field from the start.
//
// The model is null while the saved one is kept, and the text typed otherwise.
const model = defineModel<string | null>({ required: true });
const props = withDefaults(
  defineProps<{
    // A secret is saved.
    set: boolean;
    placeholder?: string;
    invalid?: boolean;
    labelledby?: string;
    describedby?: string;
  }>(),
  { placeholder: "", invalid: false, labelledby: undefined, describedby: undefined },
);
const { t } = useI18n();
const field = ref<HTMLInputElement | null>(null);

async function replace(): Promise<void> {
  model.value = "";
  await nextTick();
  field.value?.focus();
}
</script>

<template>
  <div v-if="model === null" class="input-group">
    <span class="input-group-text"><i class="bi bi-lock-fill" aria-hidden="true"></i></span>
    <input
      class="form-control font-monospace"
      value="••••••••••••"
      readonly
      :aria-label="t('settings.secret.sealed')"
      :aria-describedby="describedby"
    />
    <button type="button" class="btn btn-outline-secondary" @click="replace">{{ t("settings.secret.replace") }}</button>
  </div>
  <div v-else :class="{ 'input-group': props.set, 'has-validation': props.set && invalid }">
    <input
      ref="field"
      v-model="model"
      type="password"
      class="form-control"
      :class="{ 'is-invalid': invalid }"
      :placeholder="placeholder"
      :aria-labelledby="labelledby"
      :aria-describedby="describedby"
      autocomplete="new-password"
      spellcheck="false"
    />
    <button v-if="props.set" type="button" class="btn btn-outline-secondary" @click="model = null">
      {{ t("settings.secret.keep") }}
    </button>
  </div>
</template>
