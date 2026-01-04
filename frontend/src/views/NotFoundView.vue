<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

// What anyone sees at an address that leads nowhere. Nothing from the address is named back, because an address can
// be made to say anything. The drawing's second way on, signing in, joins it when there is a sign-in page.
const { t } = useI18n();
</script>

<template>
  <div class="container py-5">
    <h1 class="h3">{{ t("notFound.title") }}</h1>
    <p class="text-body-secondary">{{ t("notFound.body") }}</p>
    <RouterLink to="/" class="btn btn-primary">{{ t("notFound.toAccount") }}</RouterLink>
  </div>
</template>
