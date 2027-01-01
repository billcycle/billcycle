<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import AppToasts from "@/components/AppToasts.vue";
import PageView from "@/components/PageView.vue";
import { useTabTitle } from "@/composables/useTabTitle";

// The frame round every page: the skip link, the page, and the notices. Each page brings its own shell (the admin rail,
// the portal's account card, or the bare page for sign-in and setup), and each shell marks its own main region
// (<main id="main">), which the skip link leads to: the rail and the bar are not the page's content, so they are not in
// it.
const { t } = useI18n();
useTabTitle();
</script>

<template>
  <!-- The first thing a keyboard reaches, so that nothing has to be tabbed through to get to the page. -->
  <a class="visually-hidden-focusable" href="#main">{{ t("app.skipToContent") }}</a>
  <PageView />
  <AppToasts />
</template>
