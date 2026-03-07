<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Dropdown from "bootstrap/js/dist/dropdown";
import Offcanvas from "bootstrap/js/dist/offcanvas";
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, RouterView, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import AdminRail from "@/components/AdminRail.vue";
import BaseLogo from "@/components/BaseLogo.vue";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import ThemeChoice from "@/components/ThemeChoice.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import { useTitleStore } from "@/stores/title";

// Admin's frame (the drawings' layout A): the ink rail down the left, and over the page a bar with where the page is
// and who is signed in. Below 992px the rail folds away, and the menu button in the bar opens it as a panel over the
// page; below 768px the bar keeps only the menu, the icon and the account pill.
//
// The bar's New menu has what the person's role may make, each with the key that makes it while the menu is open, and is
// not there for a role that may make nothing; the drawing's Quote, Payment and the rest join it as each is built. The
// search joins when there is something to search. The account menu has Your profile, Open the portal (in a tab of its
// own, as the rail's foot has it) and Sign out. The colour mode is in it too, which the drawing leaves out: every page
// keeps the mode within reach, and this is where admin has room for the three choices.
const session = useAdminSessionStore();
const titles = useTitleStore();
const route = useRoute();
const router = useRouter();
const { t } = useI18n();

// The places above the page, its route's then its own (usePageTrail), then the page itself: what the page has given the
// bar to say (usePageCrumb), or else what it says of itself (usePageTitle), or else its route's title.
const crumbs = computed<{ words: string; to: RouteLocationRaw | null }[]>(() => [
  ...(route.meta.crumbs ?? []).map((c) => ({ words: t(c.title), to: { name: c.name } })),
  ...titles.trail,
  { words: titles.crumb || titles.own || (route.meta.title ? t(route.meta.title) : ""), to: null },
]);

// What the New menu makes, and the key for each. On a phone the button's word is hidden to leave room in the bar, so
// the button carries the word for a screen reader as well.
const makes = computed(() => [
  ...(session.can("documents.write")
    ? [{ words: t("admin.newInvoice"), icon: "receipt", to: { name: "admin-invoice-new" }, key: "I" }]
    : []),
  ...(session.can("customers.edit")
    ? [{ words: t("admin.newCustomer"), icon: "person-plus", to: { name: "admin-customer-new" }, key: "C" }]
    : []),
]);
const newButton = useTemplateRef<HTMLButtonElement>("newButton");

// A key pressed while the New menu is open makes what it is next to. The menu is open while its button says it is
// expanded, which Bootstrap keeps up to date.
function newKey(event: KeyboardEvent): void {
  const button = newButton.value;
  if (!button || button.getAttribute("aria-expanded") !== "true" || event.altKey || event.ctrlKey || event.metaKey) {
    return;
  }
  const made = makes.value.find((m) => m.key.toLowerCase() === event.key.toLowerCase());
  if (made) {
    event.preventDefault();
    Dropdown.getOrCreateInstance(button).hide();
    void router.push(made.to);
  }
}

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

// How many invoices are overdue, which the rail counts beside Invoices: asked for here, once for both rails, as soon as
// the session says the role may see invoices, which it may say after the frame is drawn. A page that sends or voids an
// invoice asks again.
const overdue = useOverdueStore();
watch(
  () => session.can("customers.read"),
  (may) => {
    if (may) {
      void overdue.load();
    }
  },
  { immediate: true },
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
              <RouterLink v-if="crumb.to && i < crumbs.length - 1" :to="crumb.to">{{ crumb.words }}</RouterLink>
              <template v-else>{{ crumb.words }}</template>
            </li>
          </ol>
        </nav>
        <div v-if="makes.length > 0" class="dropdown ms-auto" @keydown="newKey">
          <button
            ref="newButton"
            type="button"
            class="btn btn-primary btn-sm d-inline-flex align-items-center gap-1"
            data-bs-toggle="dropdown"
            aria-expanded="false"
            :aria-label="t('admin.new')"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i><span class="bc-new-label">{{ t("admin.new") }}</span
            ><i class="bi bi-chevron-down small" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end bc-new-menu">
            <li>
              <h6 class="dropdown-header">{{ t("admin.create") }}</h6>
            </li>
            <li v-for="made in makes" :key="made.key">
              <RouterLink class="dropdown-item d-flex align-items-center gap-2" :to="made.to">
                <i class="bi" :class="`bi-${made.icon}`" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ made.words }}</span
                ><span class="bc-kbd" aria-hidden="true">{{ made.key }}</span>
              </RouterLink>
            </li>
          </ul>
        </div>
        <div class="dropdown" :class="{ 'ms-auto': makes.length === 0 }">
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
            <li>
              <a class="dropdown-item d-flex align-items-center gap-2" href="/" target="_blank" rel="noopener">
                <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("admin.openPortal") }}</span
                ><span class="visually-hidden">{{ t("admin.newTab") }}</span>
              </a>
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
