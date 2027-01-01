<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import BaseLogo from "@/components/BaseLogo.vue";

// Powered by BillCycle, at the foot of what carries a business's own logo: the portal, the bare pages and the sheet of a
// document. It leads to the project's page on GitHub, as it does in emails and PDFs (services/brand, ProjectURL), in a
// tab of its own, so that a customer keeps the page they were on.
//
// The page an emailed link opens has the link in its address, which must never go along to another site. The server says
// so for every page (Referrer-Policy), but a proxy in front of it may say otherwise, so the link says it for itself.
const PROJECT = "https://github.com/billcycle/billcycle";

const { t } = useI18n();
</script>

<template>
  <!-- A flex box, so that the link's box is the logo's own, with no line of text round it to make it taller. -->
  <a
    :href="PROJECT"
    class="d-inline-flex"
    target="_blank"
    rel="noopener noreferrer"
    :aria-label="t('app.poweredByLink')"
  >
    <BaseLogo variant="powered-by" :title="t('app.poweredBy')" />
  </a>
</template>
