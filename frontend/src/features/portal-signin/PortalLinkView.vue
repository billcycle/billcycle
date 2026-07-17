<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePortalSessionStore } from "@/stores/portalSession";

// The page a sign-in link opens. Its token is after the "#", which a browser never sends to a server, so it is in no log
// on the way; the page sends it to sign in, and then leaves in place of itself, so that the link is not left in the
// history to be opened again: for the page the link opens, such as the subscription a link to turn autopay on was sent
// from, or else the overview. Only a path of the portal's own is gone to. A link asked for on the sign-in page by
// somebody who signs in for several customers leaves for Choose an account instead, as a password does.
//
// A link that no longer works, used or run out, leaves for the sign-in page, which says so, with the address it went to
// when the server says it, and whether it was the invitation, which works for longer, kept in the history entry rather
// than the address bar, for a new link in one click. One that cannot be used for another reason, such as a network that
// has sent too many, says what the server said.
const route = useRoute();
const router = useRouter();
const session = usePortalSessionStore();
const { t } = useI18n();
const problem = ref("");

function expired(email: string, invited = false): Promise<unknown> {
  const state: Record<string, string | boolean> = {};
  if (email) {
    state.email = email;
  }
  if (invited) {
    state.invited = true;
  }
  return router.replace({ name: "portal-signin", query: { link: "expired" }, state });
}

onMounted(async () => {
  const token = route.hash.slice(1);
  if (!token) {
    await expired("");
    return;
  }
  try {
    const { opens, choose } = await session.signInWithLink(token);
    if (choose) {
      await router.replace({ name: "portal-accounts" });
      return;
    }
    await router.replace(/^\/[a-z0-9][a-z0-9/-]*$/i.test(opens) ? opens : { name: "portal-home" });
  } catch (e) {
    if (isRefusal(e, "sign_in_link_expired")) {
      await expired(typeof e.details.email === "string" ? e.details.email : "", e.details.invited === true);
      return;
    }
    problem.value = errorMessage(e);
  }
});
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <template v-if="problem">
          <EntryHead icon="exclamation-octagon" tone="danger" :title="t('portalSignIn.linkProblem')" />
          <p>{{ problem }}</p>
          <RouterLink :to="{ name: 'portal-signin' }" class="btn btn-primary w-100">{{
            t("portalSignIn.back")
          }}</RouterLink>
        </template>
        <div
          v-else
          class="d-flex align-items-center justify-content-center gap-2 py-4 text-body-secondary"
          role="status"
        >
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <span>{{ t("portalSignIn.signingIn") }}</span>
        </div>
      </div>
    </div>
  </BarePage>
</template>
