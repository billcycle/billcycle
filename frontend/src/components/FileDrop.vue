<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

// A file to upload, chosen from the computer or dropped: a dashed box, as the drawing has the logo's ("Drop your logo
// here, or choose a file"), with what it takes on the line below, or, with button given, a button that opens the
// chooser ("Replace", "Add an icon"), which takes a file dropped on it too. What is chosen is handed on (choose): what
// is done with it, drawn as a PNG, uploaded, shown, is the page's. A box drawn with other words, as setup's logo and an
// approval's proof are, says them in its slot, with open to open the chooser.
//
// The file input stays in the page, out of sight, so that the chooser is the browser's own and a test can set a file
// in it. A class given, as the proof's shorter box has py-2, is the box's or the button's, not the input's.
defineOptions({ inheritAttrs: false });
const props = withDefaults(
  defineProps<{
    // What the chooser offers: types and extensions, as the input's accept has them.
    accept: string;
    // The box's words, "your logo" in "Drop your logo here, or choose a file", and the line under them.
    what?: string;
    hint?: string;
    // A button's words and icon, in place of the box.
    button?: string;
    icon?: string;
    busy?: boolean;
    disabled?: boolean;
    // The row's title and help, which name and describe the input.
    labelledby?: string;
    describedby?: string;
  }>(),
  {
    what: "",
    hint: "",
    button: "",
    icon: "",
    busy: false,
    disabled: false,
    labelledby: undefined,
    describedby: undefined,
  },
);
const emit = defineEmits<{ choose: [file: File] }>();
const { t } = useI18n();
const input = useTemplateRef<HTMLInputElement>("input");
const over = ref(false);

function open(): void {
  if (!props.disabled && !props.busy) {
    input.value?.click();
  }
}
function chosen(): void {
  const file = input.value?.files?.[0];
  if (file) {
    emit("choose", file);
  }
  // Emptied, so that the same file chosen again, after it was refused, is chosen again.
  if (input.value) {
    input.value.value = "";
  }
}
function dropped(e: DragEvent): void {
  over.value = false;
  const file = e.dataTransfer?.files[0];
  if (file && !props.disabled && !props.busy) {
    emit("choose", file);
  }
}
</script>

<template>
  <button
    v-if="button"
    v-bind="$attrs"
    type="button"
    class="btn btn-outline-secondary btn-sm"
    :class="{ 'd-inline-flex align-items-center gap-2': busy || icon }"
    :disabled="disabled || busy"
    @click="open"
    @dragover.prevent
    @drop.prevent="dropped"
  >
    <span v-if="busy" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
    <i v-else-if="icon" :class="`bi bi-${icon}`" aria-hidden="true"></i>
    {{ button }}
  </button>
  <div
    v-else
    v-bind="$attrs"
    class="bc-upload"
    :class="{ over, disabled: disabled || busy }"
    @dragover.prevent="over = true"
    @dragleave="over = false"
    @drop.prevent="dropped"
  >
    <template v-if="busy">
      <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>
      <span role="status">{{ t("files.uploading") }}</span>
    </template>
    <slot v-else :open="open" :disabled="disabled">
      <i class="bi bi-cloud-arrow-up fs-4" aria-hidden="true"></i>
      <span>
        {{ t("files.drop", { what }) }}
        <button type="button" class="btn btn-link p-0 align-baseline" :disabled="disabled" @click="open">
          {{ t("files.choose") }}
        </button>
      </span>
    </slot>
    <span v-if="hint">{{ hint }}</span>
  </div>
  <input
    ref="input"
    type="file"
    class="d-none"
    :accept="accept"
    :disabled="disabled"
    :aria-labelledby="labelledby"
    :aria-describedby="describedby"
    @change="chosen"
  />
</template>
