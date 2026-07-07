<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { type FieldShape, type FieldValues, shownValue } from "@/utils/customFields";

// The business's own fields as a record holds them, read-only, in their order: each name beside what the record holds,
// as the pages say it (shownValue), as drawn on a customer's Details card. A field that holds nothing says "Not set",
// quietly, as the card says a contact nobody gave.
defineProps<{ fields: Pick<FieldShape, "var" | "name" | "kind">[]; values: FieldValues }>();

const empty = (f: Pick<FieldShape, "kind">, v: FieldValues[string] | undefined): boolean =>
  f.kind !== "yes_no" && (v === undefined || v.length === 0);
</script>

<template>
  <dl class="bc-dl">
    <template v-for="f in fields" :key="f.var">
      <dt>{{ f.name }}</dt>
      <dd>
        <span v-if="empty(f, values[f.var])" class="text-body-secondary">{{ shownValue(f, values[f.var]) }}</span>
        <template v-else>{{ shownValue(f, values[f.var]) }}</template>
      </dd>
    </template>
  </dl>
</template>
