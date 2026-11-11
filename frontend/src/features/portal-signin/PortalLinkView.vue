<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Translation, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { checkLink, type LinkCheck } from "@/features/portal-signin/api";
import { wasAsked } from "@/features/portal-signin/asked";
import { usePortalSessionStore } from "@/stores/portalSession";

// The page a sign-in link opens. Its token is after the "#", which a browser never sends to a server, so it is in no log
// on the way; the page sends it to sign in, and then leaves in place of itself, so that the link is not left in the
// history to be opened again: for the page the link opens, such as the subscription a link to turn autopay on was sent
// from, or else the overview. Only a path of the portal's own is gone to. A link asked for on the sign-in page by
// somebody who signs in for several customers leaves for Choose an account instead, as a password does.
//
// A link can be passed on, and signing in with one takes the place of whoever was signed in, so the page signs in by
// itself only when it is plain whose link it is: this browser is signed in as its person already, or nobody is and the
// link was asked for here (asked.ts). Otherwise it first asks whom the link is for, which uses nothing up, and says it:
// who it signs in, the address it was sent to and the customer it opens, over Sign in. While somebody else is signed
// in, or staff view the portal as one of its people, it says that too, and offers to stay as things are. An invitation
// and a link staff sent, which nobody asked for, always wait for the press where nobody is signed in, so that a mail
// filter that opens the links in an email uses none of them up. The card is not drawn: it is drawn as Check your email
// is.
//
// A link that no longer works, used or run out, leaves for the sign-in page, which says so, with the address it went to
// when the server says it, and whether it was the invitation, which works for longer, kept in the history entry rather
// than the address bar, for a new link in one click. One that cannot be used for another reason, such as a network that
// has sent too many, says what the server said.
const route = useRoute();
const router = usePageRouter();
const session = usePortalSessionStore();
const { t } = useI18n();
const token = route.hash.slice(1);
const problem = ref("");
// link is whom the link is for, once the page says it and waits for a press.
const link = ref<LinkCheck | null>(null);
const signingIn = ref(false);

// Who is signed in here meanwhile, or whom staff view the portal as: by name and address, as two people can have one
// name, and by the address alone when they are known by nothing else.
const other = computed(() => {
  const me = session.me;
  if (!me) {
    return null;
  }
  const { name, email } = me.person;
  return { name: name || email, who: name ? `${name}, ${email}` : email, viewed: me.viewing !== null };
});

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

// refused leaves for the sign-in page with a link that no longer works, and says anything else here.
async function refused(e: unknown): Promise<void> {
  if (isRefusal(e, "sign_in_link_expired")) {
    await expired(typeof e.details.email === "string" ? e.details.email : "", e.details.invited === true);
    return;
  }
  problem.value = errorMessage(e);
}

async function signIn(): Promise<void> {
  signingIn.value = true;
  try {
    const { opens, choose } = await session.signInWithLink(token);
    if (choose) {
      await router.replace({ name: "portal-accounts" });
      return;
    }
    await router.replace(/^\/[a-z0-9][a-z0-9/-]*$/i.test(opens) ? opens : { name: "portal-home" });
  } catch (e) {
    await refused(e);
  }
}

// stay leaves the link unused, for the account that is open.
function stay(): void {
  void router.replace({ name: "portal-home" });
}

onMounted(async () => {
  if (!token) {
    await expired("");
    return;
  }
  try {
    const [found, me] = await Promise.all([checkLink(token), session.whoami()]);
    const askedHere = found.asked && wasAsked(found.email);
    if (found.signed_in || (askedHere && !me)) {
      await signIn();
      return;
    }
    link.value = found;
  } catch (e) {
    await refused(e);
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
        <template v-else-if="link && !signingIn">
          <EntryHead
            icon="box-arrow-in-right"
            tone="primary"
            :title="link.name ? t('portalSignIn.signInAs', { name: link.name }) : t('portalSignIn.title')"
          />
          <Translation
            :keypath="link.choose ? 'portalSignIn.linkChooses' : 'portalSignIn.linkOpens'"
            tag="p"
            scope="global"
          >
            <template #email>
              <b class="text-break">{{ link.email }}</b>
            </template>
            <template #customer>
              <b>{{ link.customer }}</b>
            </template>
          </Translation>
          <div v-if="other" class="alert alert-warning d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0 text-break">
              <b>{{ t(other.viewed ? "portalSignIn.viewingNow" : "portalSignIn.signedInNow", { who: other.who }) }}</b>
              {{ t("portalSignIn.linkEndsThat") }}
            </div>
          </div>
          <p v-else class="small text-body-secondary">{{ t("portalSignIn.linkNotYou") }}</p>
          <div class="d-grid gap-2">
            <button type="button" class="btn btn-primary" @click="signIn">{{ t("portalSignIn.submit") }}</button>
            <button v-if="other" type="button" class="btn btn-link text-break" @click="stay">
              {{ t("portalSignIn.stayAs", { name: other.name }) }}
            </button>
          </div>
        </template>
        <div
          v-else
          class="d-flex align-items-center justify-content-center gap-2 py-4 text-body-secondary"
          role="status"
        >
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <span>{{ t(signingIn ? "portalSignIn.signingIn" : "portalSignIn.openingLink") }}</span>
        </div>
      </div>
    </div>
  </BarePage>
</template>
