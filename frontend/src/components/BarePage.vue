<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BrandLogo from "@/components/BrandLogo.vue";
import LanguageSelect from "@/components/LanguageSelect.vue";
import NoticeBand from "@/components/NoticeBand.vue";
import PoweredBy from "@/components/PoweredBy.vue";
import ThemeMenu from "@/components/ThemeMenu.vue";
import { app } from "@/content/app";
import { useBusinessStore } from "@/stores/business";

// The bare shell: the logo, what the page is about in a card below it, and a foot at the bottom of the window. Signing
// in, setup, a document opened from an email and the system's own pages are drawn in it, so it works whether anybody is
// signed in or not, on the site's page and on admin's.
//
// The logo leads to the front page of whichever page this is. A route's name would tie the shell to one of the two
// routers, so the path is written instead, which each router reads within its own base.
//
// The foot is one line of grey text, as the drawings have it, and which line is the page's to say (foot):
//   contact   the business's name and how to reach it, for somebody stuck at a door; most pages
//   version   which BillCycle this is; setup, which comes before there is a business to name
//   business  the business and which BillCycle it runs, which is what staff are asked when they ask for help; staff's
//             own ways in
// Until the business has a name, every foot says which BillCycle this is. The site's page offers the language to read
// it in after the line (LanguageSelect), and the colour mode follows as a single button (ThemeMenu), since every page
// keeps them within reach.
//
// On the site's page the logo is the business's own once it has one (BrandLogo), and the foot then says it is powered by
// BillCycle; admin's keeps BillCycle's. The site's page shows the portal's notice too while it is in force, across the
// top, or under the bar (NoticeBand), as the portal's frame does: signing in, choosing an account, a document's link and
// the system's own pages all say it. Admin's shows none.
//
// A document opened from an email has a bar across the top instead of the logo over the card (bar): the logo, what the
// page is, the words bar gives, and Sign in, for the customer's account. Only the site's page opens documents, so Sign in
// is the site's own path, as the logo's is.
const props = withDefaults(defineProps<{ foot?: "contact" | "version" | "business"; bar?: string }>(), {
  foot: "contact",
  bar: "",
});

const { t } = useI18n();
const business = useBusinessStore();
onMounted(() => void business.load());

const line = computed(() => {
  const facts = business.facts;
  if (!facts) {
    return "";
  }
  const product = facts.version ? `${app.name} ${facts.version}` : app.name;
  const parts = {
    contact: [facts.name, facts.email, facts.phone],
    version: [],
    business: [facts.name, product],
  }[props.foot];
  return parts.filter(Boolean).join(" · ") || product;
});
// The logo's link is named for whose logo it is.
const brandName = computed(() => (business.own && business.facts?.name) || app.name);
</script>

<template>
  <header v-if="bar" class="bc-ptop">
    <div class="bc-wrap">
      <RouterLink to="/" class="d-inline-flex" :aria-label="brandName"><BrandLogo /></RouterLink>
      <div class="ms-auto d-flex align-items-center gap-2">
        <span class="small text-body-secondary d-none d-md-inline">{{ bar }}</span>
        <RouterLink to="/sign-in" class="btn btn-outline-secondary btn-sm">{{ t("portal.signIn") }}</RouterLink>
      </div>
    </div>
  </header>
  <NoticeBand :text="business.notice" />
  <div class="bc-bare" :class="{ 'under-bar pt-4': bar }">
    <!-- Flex boxes, so that the logo's own box is the link's, with no line of text round it to make it taller. -->
    <header v-if="!bar" class="d-flex">
      <RouterLink to="/" class="d-inline-flex" :aria-label="brandName"><BrandLogo large /></RouterLink>
    </header>
    <main id="main" class="bc-bare-main" tabindex="-1"><slot /></main>
    <footer class="bc-bare-foot">
      <span v-if="line">{{ line }}</span>
      <LanguageSelect quiet />
      <ThemeMenu />
      <PoweredBy v-if="business.own" />
    </footer>
  </div>
</template>
