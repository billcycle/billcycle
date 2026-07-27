<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePortalLengths } from "@/composables/usePortalLengths";
import { getReceiptLink, receiptLinkPDF, type Stopped } from "@/features/links/api";
import { localDay, longDay } from "@/utils/dates";
import { replaceWith } from "@/utils/leave";

// What View receipt in a receipt's email opens, at /r/{token}, without signing in: the receipt as its PDF, in the
// browser's own viewer, which takes this page's place, so that Back leads to wherever the email was. While it goes on,
// the page says which receipt it is opening, with a link to it, should the browser not go on by itself.
//
// A link that has run out (links last 90 days) is the expired page, as an invoice's is: which receipt it opened and
// when it stopped, and Sign in, to the account. A receipt's link is not sent again: nothing draws one, and the receipt
// is one sign-in away. A link that opens nothing is the not-found page, at the address asked for.
const { t } = useI18n();
const lengths = usePortalLengths();
const route = useRoute();
const router = useRouter();

const token = computed(() => String(route.params.token ?? ""));
const number = ref("");
const stopped = ref<Stopped | null>(null);
const loadError = ref("");

// stoppedOf is what a link that has run out said of itself, read for the types it should be.
function stoppedOf(e: ApiError): Stopped {
  const text = (v: unknown): string => (typeof v === "string" ? v : "");
  return { number: text(e.details.number), stopped_at: text(e.details.stopped_at), sent_to: text(e.details.sent_to) };
}

watch(
  token,
  async (now) => {
    if (!now) {
      return;
    }
    number.value = "";
    stopped.value = null;
    loadError.value = "";
    try {
      const found = await getReceiptLink(now);
      if (token.value === now) {
        number.value = found.number;
        replaceWith(receiptLinkPDF(now));
      }
    } catch (e) {
      if (token.value !== now) {
        return;
      }
      if (isRefusal(e, "link_expired")) {
        stopped.value = stoppedOf(e);
      } else if (isRefusal(e, "not_found")) {
        await router.replace({
          name: "not-found",
          params: { pathMatch: route.path.slice(1).split("/") },
          query: route.query,
          hash: route.hash,
        });
      } else {
        loadError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);

usePageTitle(() =>
  number.value ? t("links.receipt.title", { number: number.value }) : stopped.value ? t("links.expired") : "",
);
</script>

<template>
  <BarePage>
    <div v-if="number" class="card bc-bare-card">
      <div class="card-body">
        <EntryHead icon="receipt" tone="primary" :title="t('links.receipt.opening', { number })" />
        <div class="d-grid">
          <a :href="receiptLinkPDF(token)" class="btn btn-primary">{{ t("links.receipt.open") }}</a>
        </div>
      </div>
    </div>

    <div v-else-if="stopped" class="card bc-bare-card">
      <div class="card-body">
        <EntryHead icon="link-45deg" tone="warning" :title="t('links.expired')" />
        <I18nT keypath="links.receipt.stopped" tag="p" scope="global">
          <template #number
            ><b class="text-nowrap">{{ stopped.number }}</b></template
          >
          <template #date>{{ stopped.stopped_at ? longDay(localDay(stopped.stopped_at)) : "" }}</template>
          <template #length>{{ lengths.linksFor.value }}</template>
        </I18nT>
        <p class="mb-4">{{ t("links.receipt.still") }}</p>
        <div class="d-grid">
          <RouterLink :to="{ name: 'portal-signin' }" class="btn btn-primary">{{
            t("links.receipt.signIn")
          }}</RouterLink>
        </div>
      </div>
    </div>

    <div v-else-if="loadError" class="card bc-bare-card">
      <div class="card-body">
        <div class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
      </div>
    </div>
  </BarePage>
</template>
