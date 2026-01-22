<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";
import Offcanvas from "bootstrap/js/dist/offcanvas";
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router";

import AdminRail from "@/components/AdminRail.vue";
import BaseLogo from "@/components/BaseLogo.vue";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import ThemeChoice from "@/components/ThemeChoice.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";

// Admin's frame (the drawings' layout A): the ink rail down the left, and over the page a bar with where the page is
// and who is signed in. Below 992px the rail folds away, and the menu button in the bar opens it as a panel over the
// page; below 768px the bar keeps only the menu, the icon and the account pill.
//
// The bar's search and New menu join when there is something to search and to make. The account menu has Your profile
// and Sign out; Open the portal joins it with the portal. The colour mode is in it too, which the drawing leaves out:
// every page keeps the mode within reach, and this is where admin has room for the three choices.
const session = useAdminSessionStore();
const titles = useTitleStore();
const route = useRoute();
const router = useRouter();
const { t } = useI18n();

// The places above the page, then the page itself: what the page has given the bar to say (usePageCrumb), or else what
// it says of itself (usePageTitle), or else its route's title.
const crumbs = computed(() => [
  ...(route.meta.crumbs ?? []).map((c) => ({ words: t(c.title), name: c.name })),
  { words: titles.crumb || titles.own || (route.meta.title ? t(route.meta.title) : ""), name: "" },
]);

// The rail as a panel, on a phone. It closes when a link in it is followed, which changes the page.
const panel = useTemplateRef<HTMLElement>("panel");
let offcanvas: Offcanvas | null = null;
onMounted(() => {
  offcanvas = new Offcanvas(panel.value!);
});
onBeforeUnmount(() => {
  offcanvas?.dispose();
  offcanvas = null;
});
watch(
  () => route.fullPath,
  () => offcanvas?.hide(),
);

// Nobody signed in any more, because they signed out or because the server ended the session, leaves for the sign-in
// page. A session the server ended comes back to this page after signing in again; one signed out of starts afresh.
watch(
  () => session.me,
  (me) => {
    if (!me) {
      void router.replace({ name: "admin-sign-in", query: session.ended ? { next: route.fullPath } : {} });
    }
  },
);

// Signing out forgets the session even when the server cannot be told, and the watch above leaves the page.
function signOut(): void {
  void session.signOut().catch(() => undefined);
}
</script>

<template>
  <div v-if="session.me" class="bc-admin">
    <AdminRail class="bc-admin-rail" />
    <div class="bc-main">
      <header class="bc-top">
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm bc-menu-btn"
          :aria-label="t('admin.menu')"
          @click="offcanvas?.show()"
        >
          <i class="bi bi-list" aria-hidden="true"></i>
        </button>
        <RouterLink to="/" class="bc-top-logo" :aria-label="t('admin.home')"><BaseLogo variant="icon" /></RouterLink>
        <nav :aria-label="t('admin.breadcrumb')">
          <ol class="breadcrumb">
            <li
              v-for="(crumb, i) in crumbs"
              :key="i"
              class="breadcrumb-item"
              :class="{ active: i === crumbs.length - 1 }"
              :aria-current="i === crumbs.length - 1 ? 'page' : undefined"
            >
              <RouterLink v-if="crumb.name && i < crumbs.length - 1" :to="{ name: crumb.name }">{{
                crumb.words
              }}</RouterLink>
              <template v-else>{{ crumb.words }}</template>
            </li>
          </ol>
        </nav>
        <div class="dropdown ms-auto">
          <button type="button" class="bc-acct" data-bs-toggle="dropdown" aria-expanded="false">
            <StaffAvatar :name="session.me.name" accent />
            <b>{{ session.me.name }}</b>
            <i class="bi bi-chevron-down" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end bc-acct-menu">
            <li>
              <h6 class="dropdown-header">
                <b class="d-block text-body">{{ session.me.name }}</b>
                {{ session.me.email }} · {{ t(`roles.${session.me.role}`) }}
              </h6>
            </li>
            <li><hr class="dropdown-divider" /></li>
            <li>
              <RouterLink class="dropdown-item d-flex align-items-center gap-2" :to="{ name: 'admin-profile' }">
                <i class="bi bi-person" aria-hidden="true"></i><span class="flex-grow-1">{{ t("admin.profile") }}</span>
              </RouterLink>
            </li>
            <li class="d-flex align-items-center gap-3 px-3 py-1">
              <span class="flex-grow-1 small text-body-secondary">{{ t("theme.label") }}</span><ThemeChoice />
            </li>
            <li><hr class="dropdown-divider" /></li>
            <li>
              <button type="button" class="dropdown-item d-flex align-items-center gap-2" @click="signOut">
                <i class="bi bi-box-arrow-right" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("admin.signOut") }}</span>
              </button>
            </li>
          </ul>
        </div>
      </header>
      <main id="main" class="bc-content" tabindex="-1">
        <RouterView />
      </main>
    </div>
  </div>
  <div ref="panel" class="offcanvas offcanvas-start bc-rail-panel" tabindex="-1" :aria-label="t('admin.menu')">
    <AdminRail class="h-100" />
  </div>
  <RecentPasswordModal />
</template>
