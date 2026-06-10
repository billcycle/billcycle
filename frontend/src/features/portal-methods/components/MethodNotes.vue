<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// Good to know, under the saved methods, as the drawing has it: where card and bank details go, that a method is saved
// here or when autopay is turned on, and paying saves none, that autopay uses one at a time, that a bank account is
// checked once and then has no fee (while bank accounts can be saved, bank), and what removing one does. The drawing's
// note on PayPal waits for it.
defineProps<{ business: string; bank: boolean }>();
const { t } = useI18n();
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portalMethods.goodToKnow") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <ul class="list-unstyled d-grid gap-3 mb-0 small">
        <li class="d-flex gap-2">
          <i class="bi bi-lock-fill flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{
            business ? t("portalMethods.notes.secure", { business }) : t("portalMethods.notes.secureNoName")
          }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-plus-circle flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.where") }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-arrow-repeat flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.autopay") }}</span>
        </li>
        <li v-if="bank" class="d-flex gap-2">
          <i class="bi bi-bank flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.bank") }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-x-circle flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.remove") }}</span>
        </li>
      </ul>
    </div>
  </div>
</template>
