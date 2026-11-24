<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

import { sitePage } from "@/utils/site";

// The line under staff's way in, as the drawing has it under signing in and Forgot your password, for a customer who
// has come to the wrong door. The customers' sign-in is a page of the site's, beside admin or at another address: a
// plain link, as admin's router reads every path as one of admin's and would never leave it.
const { t } = useI18n();
</script>

<template>
  <I18nT keypath="signIn.customers" tag="p" scope="global" class="small text-body-secondary text-center mt-3 mb-0">
    <template #link>
      <a :href="sitePage('/sign-in')">{{ t("signIn.customersLink") }}</a>
    </template>
  </I18nT>
</template>
