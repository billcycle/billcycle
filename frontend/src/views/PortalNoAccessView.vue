<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { Translation, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { sentences } from "@/utils/lists";

// What somebody signed in to the portal sees at a page their role at the customer does not open, at the address they
// asked for (router/portalGuards.ts), drawn in the bare shell as every system page is: who is signed in, and for which
// customer; what their sign-in lets them do, and what it does not, which is what the page they asked for needs; and who
// decides that, the customer's contact, with the business's address. The words for what a role allows and what it
// does not are the server's own refusal's (services/portal/roles.go). The page asked for is the one its address leads
// to, as the address stays.
//
// The ways on are the invoices, which every role that signs in sees, and signing out, for somebody at a shared computer
// who meant to be somebody else. Staff viewing the portal as somebody stop viewing instead, and go back to admin, as
// Sign out does in the portal's frame.
const session = usePortalSessionStore();
const business = useBusinessStore();
const route = useRoute();
const router = usePageRouter();
const { t } = useI18n();

const me = computed(() => session.me);
const who = computed(() => me.value?.person.name || me.value?.person.email || "");

// What the page asked for needs, from the page its address leads to.
const needs = computed(() => router.resolve(route.fullPath).matched.find((r) => r.meta.can)?.meta.can);

// The last line: who decides, and how to ask them or the business.
const ask = computed(() => {
  const contact = me.value?.contact;
  const email = business.facts?.email ?? "";
  if (!contact) {
    return email ? t("portalNoAccess.write", { email }) : "";
  }
  const name = contact.name || contact.email;
  const first = contact.first_name || name;
  return sentences([
    t("portalNoAccess.decides", { name }),
    email ? t("portalNoAccess.askOrWrite", { first, email }) : t("portalNoAccess.ask", { first }),
  ]);
});

async function signOut(): Promise<void> {
  const viewing = me.value?.viewing;
  if (viewing) {
    await session.stopViewing().catch(() => undefined);
    await router.leaveFor(viewing.back);
    return;
  }
  await session.signOut().catch(() => undefined);
  await router.replace({ name: "portal-signin" });
}
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <EntryHead icon="shield-lock" tone="danger" :title="t('noAccess.title')" />
        <Translation v-if="me" keypath="portalNoAccess.signedInAs" tag="p" scope="global">
          <template #name>
            <b>{{ who }}</b>
          </template>
          <template #customer>{{ me.customer.name }}</template>
          <template #allows>{{ t(`portalNoAccess.allows.${me.role}`) }}</template>
          <template #refused>{{ needs ? t(`portalNoAccess.refused.${needs}`) : "" }}</template>
        </Translation>
        <p v-if="ask" class="mb-4">{{ ask }}</p>
        <div class="d-grid gap-2">
          <RouterLink :to="{ name: 'portal-invoices' }" class="btn btn-primary">{{
            t("portalNoAccess.toInvoices")
          }}</RouterLink>
          <button type="button" class="btn btn-outline-secondary" @click="signOut">{{ t("portal.signOut") }}</button>
        </div>
      </div>
    </div>
  </BarePage>
</template>
