<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import ThemeChoice from "@/components/ThemeChoice.vue";
import { app } from "@/content/app";

// The front page until there are pages to send people to: the customer's account once they can sign in, and setup on a
// server that has none. Admin's front page is this one too until staff can sign in (router/adminRoutes.ts). It says
// what the product is and offers the colour mode, which every page keeps within reach.
const { t } = useI18n();
</script>

<template>
  <main id="main" class="container py-5" tabindex="-1">
    <h1 class="h3">{{ app.name }}</h1>
    <p class="text-body-secondary">{{ t("app.tagline") }}</p>
    <div class="d-flex align-items-center gap-2">
      <span>{{ t("theme.label") }}</span>
      <ThemeChoice />
    </div>
  </main>
</template>
