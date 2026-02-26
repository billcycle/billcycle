<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

// The line under staff's way in, as the drawing has it under signing in and Forgot your password, for a customer who
// has come to the wrong door. Admin is served under /admin, on the site's own address, so the customers' sign-in is
// /sign-in beside it: a plain link, as admin's router reads every path within /admin and would never leave it.
const { t } = useI18n();
</script>

<template>
  <I18nT keypath="signIn.customers" tag="p" scope="global" class="small text-body-secondary text-center mt-3 mb-0">
    <template #link>
      <a href="/sign-in">{{ t("signIn.customersLink") }}</a>
    </template>
  </I18nT>
</template>
