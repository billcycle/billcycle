<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseLogo from "@/components/BaseLogo.vue";
import ThemeChoice from "@/components/ThemeChoice.vue";
import { app } from "@/content/app";

// The bare shell: the logo, what the page is about in a card below it, and a foot at the bottom of the window. Signing
// in, setup, a document opened from an email and the system's own pages are drawn in it, so it works whether anybody is
// signed in or not, on the site's page and on admin's.
//
// The logo leads to the front page of whichever page this is. A route's name would tie the shell to one of the two
// routers, so the path is written instead, which each router reads within its own base.
//
// The foot keeps the colour choice within reach, as every page does. The drawing's foot is the business's name and how
// to reach it, which join the choice once setup has asked for them.
const { t } = useI18n();
</script>

<template>
  <div class="bc-bare">
    <!-- A flex box, so that the logo's own box is the link's, with no line of text round it to make it taller. -->
    <RouterLink to="/" class="d-inline-flex" :aria-label="app.name"><BaseLogo class="lg" /></RouterLink>
    <main id="main" class="bc-bare-main" tabindex="-1"><slot /></main>
    <footer class="bc-bare-foot">
      <span class="d-inline-flex align-items-center gap-2">{{ t("theme.label") }} <ThemeChoice /></span>
    </footer>
  </div>
</template>
