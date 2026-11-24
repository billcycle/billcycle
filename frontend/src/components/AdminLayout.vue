<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Dropdown from "bootstrap/js/dist/dropdown";
import Offcanvas from "bootstrap/js/dist/offcanvas";
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch, type Component } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import AdminRail from "@/components/AdminRail.vue";
import BaseLogo from "@/components/BaseLogo.vue";
import PageView from "@/components/PageView.vue";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import ThemeChoice from "@/components/ThemeChoice.vue";
import { useMakes } from "@/composables/useMakes";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useFailedEventsStore } from "@/stores/failedEvents";
import { useFailingAutopayStore } from "@/stores/failingAutopay";
import { useOverdueStore } from "@/stores/overdue";
import { useWaitingQuotesStore } from "@/stores/waitingQuotes";
import { useTitleStore } from "@/stores/title";
import { letGo } from "@/utils/panels";
import { sitePage } from "@/utils/site";

// Admin's frame (the drawings' layout A): the ink rail down the left, and over the page a bar with where the page is
// and who is signed in. Below 992px the rail folds away, and the menu button in the bar opens it as a panel over the
// page; below 768px the bar keeps only the menu, the icon and the account pill.
//
// The bar's field opens the search box (search, which the router hands the frame, since the box is a feature's and the
// frame sits below the features), and so do ⌘K (Ctrl K off Apple's devices) and /; below 768px an icon button takes the
// field's place. The New menu has what the person's role may make, each with the key that makes it while the menu is
// open, and is not there for a role that may make nothing; Payment is under a rule, as drawn, and the drawing's Quote
// and the rest join it as each is built. The account menu has Your profile, Open the portal (in a tab of its own, as the rail's foot has it) and Sign
// out. The colour mode is in it too, which the drawing leaves out: every page keeps the mode within reach, and this is
// where admin has room for the three choices.
const props = defineProps<{ search?: Component }>();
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

// The search box, for every role that may see what it searches. The bar's field shows the keys that open it as the
// person's keyboard has them, and names them for a screen reader.
const searchable = computed(() => Boolean(props.search) && session.can("customers.read"));
const searching = ref(false);
const apple = /Mac|iPhone|iPad|iPod/.test(navigator.userAgent);
const keys = apple
  ? { words: t("search.keysApple"), aria: "Meta+K" }
  : { words: t("search.keysOther"), aria: "Control+K" };

// ⌘K or Ctrl K opens the box from anywhere, and / from anywhere but a field being typed in, as / is typed there. Neither
// opens it over another window, which has the keyboard until it closes, nor over the rail's panel.
function searchKey(event: KeyboardEvent): void {
  if (!searchable.value || event.defaultPrevented || event.isComposing || event.altKey) {
    return;
  }
  const target = event.target instanceof HTMLElement ? event.target : null;
  const field = Boolean(target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName)));
  const command = event.key.toLowerCase() === "k" && (event.metaKey || event.ctrlKey) && !event.shiftKey;
  const slash = event.key === "/" && !event.metaKey && !event.ctrlKey && !field;
  if ((command || slash) && !document.querySelector(".modal.show:not(.bc-cmdk-modal), .offcanvas.show")) {
    event.preventDefault();
    searching.value = true;
  }
}
onMounted(() => window.addEventListener("keydown", searchKey));
onBeforeUnmount(() => window.removeEventListener("keydown", searchKey));

// What the New menu makes, and the key for each. On a phone the button's word is hidden to leave room in the bar, so
// the button carries the word for a screen reader as well.
const makes = useMakes();
const newButton = useTemplateRef<HTMLButtonElement>("newButton");

// A key pressed while the New menu is open makes what it is next to. The menu is open while its button says it is
// expanded, which Bootstrap keeps up to date.
function newKey(event: KeyboardEvent): void {
  const button = newButton.value;
  if (!button || button.getAttribute("aria-expanded") !== "true" || event.altKey || event.ctrlKey || event.metaKey) {
    return;
  }
  const made = makes.value.find((m) => m.key?.toLowerCase() === event.key.toLowerCase());
  if (made) {
    event.preventDefault();
    Dropdown.getOrCreateInstance(button).hide();
    void router.push(made.to);
  }
}

// The rail as a panel, on a phone. It closes when a link in it is followed, which changes the page. The page it opens
// may be the one that finds the session ended, and the sign-in page then takes the frame's place while the panel is
// still closing.
const panel = useTemplateRef<HTMLElement>("panel");
let offcanvas: Offcanvas | null = null;
onMounted(() => {
  offcanvas = new Offcanvas(panel.value!);
});
onBeforeUnmount(() => {
  if (offcanvas) {
    letGo(panel.value!, offcanvas);
    offcanvas = null;
  }
});
watch(
  () => route.fullPath,
  () => offcanvas?.hide(),
);

// How many invoices are overdue, which the rail counts beside Invoices: asked for here, once for both rails, as soon as
// the session says the role may see invoices, which it may say after the frame is drawn. A page that sends or voids an
// invoice asks again.
const overdue = useOverdueStore();
// How many subscriptions autopay is failing for, beside Subscriptions, and how many quotes wait on customers, beside
// Quotes, asked for with it.
const failingAutopay = useFailingAutopayStore();
const waitingQuotes = useWaitingQuotesStore();
watch(
  () => session.can("customers.read"),
  (may) => {
    if (may) {
      void overdue.load();
      void failingAutopay.load();
      void waitingQuotes.load();
    }
  },
  { immediate: true },
);

// How many emails and payment events failed that nobody has dealt with, which the rail counts beside Emails and Payment
// events: asked for in the same way, as soon as the session says the role may read the records.
const failedEmails = useFailedEmailsStore();
const failedEvents = useFailedEventsStore();
watch(
  () => session.can("records.read"),
  (may) => {
    if (may) {
      void failedEmails.load();
      void failedEvents.load();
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
        <template v-if="searchable">
          <button type="button" class="bc-search" :aria-keyshortcuts="keys.aria" @click="searching = true">
            <i class="bi bi-search" aria-hidden="true"></i><span>{{ t("search.bar") }}</span
            ><kbd aria-hidden="true">{{ keys.words }}</kbd>
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm bc-search-ic"
            :aria-label="t('search.label')"
            :aria-keyshortcuts="keys.aria"
            @click="searching = true"
          >
            <i class="bi bi-search" aria-hidden="true"></i>
          </button>
        </template>
        <div v-if="makes.length > 0" class="dropdown" :class="{ 'ms-auto': !searchable }" @keydown="newKey">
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
            <template v-for="(made, i) in makes" :key="made.id">
              <li v-if="made.apart && i > 0"><hr class="dropdown-divider" /></li>
              <li>
                <RouterLink class="dropdown-item d-flex align-items-center gap-2" :to="made.to">
                  <i class="bi" :class="`bi-${made.icon}`" aria-hidden="true"></i
                  ><span class="flex-grow-1">{{ t(`admin.makes.${made.id}`) }}</span
                  ><span v-if="made.key" class="bc-kbd" aria-hidden="true">{{ made.key }}</span>
                </RouterLink>
              </li>
            </template>
          </ul>
        </div>
        <div class="dropdown" :class="{ 'ms-auto': !searchable && makes.length === 0 }">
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
              <a
                class="dropdown-item d-flex align-items-center gap-2"
                :href="sitePage('/')"
                target="_blank"
                rel="noopener"
              >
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
        <PageView />
      </main>
    </div>
  </div>
  <div ref="panel" class="offcanvas offcanvas-start bc-rail-panel" tabindex="-1" :aria-label="t('admin.menu')">
    <AdminRail class="h-100" />
  </div>
  <RecentPasswordModal />
  <component :is="search" v-if="searchable" v-model:open="searching" />
</template>
