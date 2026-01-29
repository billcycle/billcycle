<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

// One of a few ways, as radios down the row, each with a line of help under it when it has one: how tax is charged,
// and how prices are given. The row's title names the group and its help describes it (labelledby, describedby).
const model = defineModel<string>({ required: true });
defineProps<{
  options: { value: string; label: string; help?: string }[];
  labelledby?: string;
  describedby?: string;
}>();
const name = useId();
</script>

<template>
  <div class="d-grid gap-2" role="radiogroup" :aria-labelledby="labelledby" :aria-describedby="describedby">
    <div v-for="o in options" :key="o.value" class="form-check">
      <input
        :id="`${name}-${o.value}`"
        v-model="model"
        class="form-check-input"
        type="radio"
        :name="name"
        :value="o.value"
        :aria-describedby="o.help ? `${name}-${o.value}-help` : undefined"
      />
      <label class="form-check-label" :for="`${name}-${o.value}`">{{ o.label }}</label>
      <div v-if="o.help" :id="`${name}-${o.value}-help`" class="form-text mt-0">{{ o.help }}</div>
    </div>
  </div>
</template>
