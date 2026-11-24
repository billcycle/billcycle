<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";

import { errorMessage } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePortalSessionStore } from "@/stores/portalSession";
import { safeNext } from "@/utils/links";

// The page View as customer sends staff to where admin has an address of its own. No cookie of admin's reaches the
// portal from there, so admin gives the browser a ticket, and this page opens the view with it: once, within a minute.
// The ticket is after the "#", which a browser never sends to a server, so it is in no log on the way; and the page
// leaves in place of itself, so that the history keeps no ticket, for the page of the portal the view was started for
// (?to=). Only a path of the site's own is gone to.
//
// A view that cannot be opened says what the server said: to go back to admin and start it again. The page does not say
// where admin is, as anybody can open it. It is not drawn: it is drawn as the page a sign-in link opens is.
const route = useRoute();
const router = usePageRouter();
const session = usePortalSessionStore();
const { t } = useI18n();
const problem = ref("");

onMounted(async () => {
  try {
    await session.openView(route.hash.slice(1));
  } catch (e) {
    problem.value = errorMessage(e);
    return;
  }
  await router.replace(safeNext(route.query.to));
});
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <template v-if="problem">
          <EntryHead icon="exclamation-octagon" tone="danger" :title="t('staffView.problem')" />
          <p class="mb-0">{{ problem }}</p>
        </template>
        <div
          v-else
          class="d-flex align-items-center justify-content-center gap-2 py-4 text-body-secondary"
          role="status"
        >
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <span>{{ t("staffView.opening") }}</span>
        </div>
      </div>
    </div>
  </BarePage>
</template>
