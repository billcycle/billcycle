<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

// Who a customer's invoices go to: each address a chip that can be taken off, with room after them to type another.
// An address goes in as a chip when Enter, a comma, a semicolon or a space ends it, when the field is left, or when
// several are pasted at once; Backspace in the empty box takes the last one off. Whether each is an address is the
// server's to say, under the field, as it says of the email. label names the chips together for a screen reader, as
// the field's own label does where it is: who a customer's invoices go to on their form, and who this one goes to on an
// invoice.
const addresses = defineModel<string[]>({ required: true });
defineProps<{ id: string; placeholder: string; invalid: boolean; describedby?: string; label?: string }>();
const { t } = useI18n();
const typed = ref("");
const box = useTemplateRef<HTMLInputElement>("box");

// add puts each address in text in as a chip, once, whatever its case.
function add(text: string): void {
  const next = [...addresses.value];
  for (const one of text.split(/[\s,;]+/)) {
    if (one !== "" && !next.some((a) => a.toLowerCase() === one.toLowerCase())) {
      next.push(one);
    }
  }
  if (next.length !== addresses.value.length) {
    addresses.value = next;
  }
  typed.value = "";
}

function takeOff(at: number): void {
  addresses.value = addresses.value.filter((_, i) => i !== at);
  box.value?.focus();
}

function keydown(event: KeyboardEvent): void {
  if (event.key === "Enter" || event.key === "," || event.key === ";" || event.key === " ") {
    // Enter ends the address rather than sending the form, which a click on Save does.
    if (typed.value.trim() !== "" || event.key !== "Enter") {
      event.preventDefault();
      add(typed.value);
    }
  } else if (event.key === "Backspace" && typed.value === "" && addresses.value.length > 0) {
    addresses.value = addresses.value.slice(0, -1);
  }
}

function paste(event: ClipboardEvent): void {
  const text = event.clipboardData?.getData("text") ?? "";
  if (/[\s,;]/.test(text.trim())) {
    event.preventDefault();
    add(`${typed.value} ${text}`);
  }
}
</script>

<template>
  <div
    class="form-control d-flex flex-wrap align-items-center gap-1 bc-admin-to"
    :class="{ 'is-invalid': invalid }"
    role="group"
    :aria-label="label || t('customers.sendToLabel')"
    @click.self="box?.focus()"
  >
    <span
      v-for="(a, i) in addresses"
      :key="a"
      class="badge rounded-pill bg-secondary-subtle text-secondary-emphasis border border-secondary-subtle fw-semibold d-inline-flex align-items-center gap-1 mw-100"
    >
      <span class="text-truncate">{{ a }}</span>
      <button
        type="button"
        class="btn-close"
        :aria-label="t('customers.takeOff', { address: a })"
        @click="takeOff(i)"
      ></button>
    </span>
    <input
      :id="id"
      ref="box"
      v-model="typed"
      class="bc-admin-to-add"
      type="email"
      autocomplete="off"
      :placeholder="placeholder"
      :aria-label="t('customers.sendToAdd')"
      :aria-describedby="describedby"
      @keydown="keydown"
      @paste="paste"
      @blur="add(typed)"
    />
  </div>
</template>
