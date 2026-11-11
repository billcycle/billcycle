<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Translation, useI18n } from "vue-i18n";
import { useRoute } from "vue-router";

import { errorMessage } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import OrgTile from "@/components/OrgTile.vue";
import { useAccountLine } from "@/composables/useAccountLine";
import { usePageRouter } from "@/composables/usePageRouter";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { safeNext } from "@/utils/links";

// Choose an account: what somebody who signs in for several customers, as a bookkeeper does, sees after signing in from
// the sign-in page, drawn in the bare shell as signing in is. It says who is signed in, with their firm; lists the
// customers they sign in for, each with where it stands; and says that each customer added them on its own. Choosing
// one opens it in this session and goes on to where signing in was going (?next=), or to its overview. Not you? signs
// out, for somebody at a shared computer who meant to be somebody else.
//
// The drawing says they switch later "from the menu by your name", which is where the bar's layout keeps the switcher.
// The portal's frame keeps it on the account card, as the drawing's other layout does, so the page says that instead.
// Somebody whose role at one of them does not pay, as Approves quotes does not, is told they sign in for these
// customers, rather than that they pay for them.
const session = usePortalSessionStore();
const business = useBusinessStore();
const route = useRoute();
const router = usePageRouter();
const line = useAccountLine();
const { t } = useI18n();

const me = computed(() => session.me);
// Who the page names: the person, or their address when they are known by it alone.
const who = computed(() => me.value?.person.name || me.value?.person.email || "");

const lead = computed(() => {
  const pays = (session.accounts ?? []).every((a) => a.role === "owner" || a.role === "pays");
  const name = business.facts?.name ?? "";
  if (pays) {
    return name ? t("portalSignIn.youPayFor", { business: name }) : t("portalSignIn.youPayForNoName");
  }
  return name ? t("portalSignIn.youSignInFor", { business: name }) : t("portalSignIn.youSignInForNoName");
});

const problem = ref("");
const busy = ref(false);

onMounted(async () => {
  try {
    await session.loadAccounts();
  } catch (e) {
    problem.value = errorMessage(e);
  }
});

// choose opens the customer whose address name is slug, unless it is the one open already, and goes on.
async function choose(slug: string, open: boolean): Promise<void> {
  busy.value = true;
  problem.value = "";
  try {
    if (!open) {
      await session.switchTo(slug);
    }
    await router.replace(safeNext(route.query.next));
  } catch (e) {
    problem.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}

// Signing out forgets the session even when the server cannot be told, and goes to sign-in.
async function signOut(): Promise<void> {
  await session.signOut().catch(() => undefined);
  await router.replace({ name: "portal-signin" });
}
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <h1 class="h2 mb-1">{{ t("portalSignIn.chooseTitle") }}</h1>
        <p v-if="me" class="text-body-secondary mb-3">
          <Translation
            :keypath="me.person.firm ? 'portalSignIn.signedInAsOf' : 'portalSignIn.signedInAs'"
            scope="global"
          >
            <template #name>
              <b>{{ who }}</b>
            </template>
            <template #firm>{{ me.person.firm }}</template>
          </Translation>
          {{ lead }} {{ t("portalSignIn.switchLater") }}
        </p>
        <div v-if="problem" class="alert alert-danger" role="alert">{{ problem }}</div>
        <div v-if="session.accounts" class="list-group mb-3">
          <button
            v-for="a in session.accounts"
            :key="a.slug"
            type="button"
            class="list-group-item list-group-item-action d-flex align-items-center gap-3 py-3"
            :disabled="busy"
            @click="choose(a.slug, a.open)"
          >
            <OrgTile :name="a.name" />
            <span class="flex-grow-1 min-w-0">
              <span class="d-block fw-semibold text-truncate">{{ a.name }}</span>
              <span class="d-block small text-body-secondary">{{ line(a) }}</span>
            </span>
            <i class="bi bi-chevron-right text-body-secondary flex-none" aria-hidden="true"></i>
          </button>
        </div>
        <!-- Until the server has said, the list keeps a row's room, so that the card does not jump when it comes. -->
        <div v-else-if="!problem" class="list-group mb-3 placeholder-glow" aria-hidden="true">
          <div class="list-group-item py-3"><span class="placeholder col-7"></span></div>
        </div>
        <p class="small text-body-secondary d-flex gap-2 mb-0">
          <i class="bi bi-shield-check flex-none mt-1" aria-hidden="true"></i
          ><span>{{ t("portalSignIn.eachOwn") }}</span>
        </p>
        <Translation
          keypath="portalSignIn.notYou"
          tag="p"
          class="small text-body-secondary text-center mt-3 mb-0"
          scope="global"
        >
          <template #signOut>
            <button type="button" class="btn btn-link btn-sm p-0 border-0 align-baseline" @click="signOut">
              {{ t("portal.signOut") }}
            </button>
          </template>
        </Translation>
      </div>
    </div>
  </BarePage>
</template>
