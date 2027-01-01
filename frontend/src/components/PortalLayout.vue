<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import BrandLogo from "@/components/BrandLogo.vue";
import LanguageSelect from "@/components/LanguageSelect.vue";
import NoticeBand from "@/components/NoticeBand.vue";
import PageView from "@/components/PageView.vue";
import PortalAccountCard from "@/components/PortalAccountCard.vue";
import PortalSwitcher from "@/components/PortalSwitcher.vue";
import PoweredBy from "@/components/PoweredBy.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import ThemeChoice from "@/components/ThemeChoice.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";
import { leaveFor } from "@/utils/leave";

// The portal's frame (the drawings' layout B): a bar with the logo, whose billing this is and who is signed in; down
// the left the account card and the places in the account; the page beside them; and a foot with how to reach the
// business, the language and the colour mode. Below 992px it is one column: the card, the places as a row that scrolls,
// then the page. The logo is the business's own once it has one (BrandLogo), and the foot then says it is powered by
// BillCycle.
//
// The places are those built: Overview, Invoices with how many there are to pay, which is the place an invoice's own
// page is in, Quotes with how many wait for the customer, which a quote's own page is in, Subscriptions, which a
// subscription's own page is in, and Payments; then under a rule the account's own, Payment methods, Company details,
// People, Signing in and Emails, which the account menu has too, between who is signed in and Sign out, as the drawing's
// open menu has them. Each is there for a person whose role at the customer opens it (services/portal/roles.go), as the
// drawing's bookkeeper, who pays invoices, has no Quotes, Payment methods, Company details or People.
//
// Under the bar, across the window, the portal's notice while Settings › Customer portal has one in force (NoticeBand),
// as the drawing's band is.
//
// Somebody who signs in for several customers, as a bookkeeper does, switches between them from the account card's head
// (PortalSwitcher). A switch opens the other in this session: the frame then asks afresh for everything it shows, and
// the page under it is drawn anew for the customer now open, as nothing said of the last one is theirs.
//
// Staff viewing the portal as one of the customer's people sees it (View as customer, in admin) see the drawing's amber
// strip over the bar, saying so, with Stop viewing, which ends the view and goes back to the customer in admin; Sign
// out does the same while they look, and so does the view running out its hour. Each page that changes something keeps
// its controls off while they look, as the server refuses the change.
const session = usePortalSessionStore();
const account = usePortalAccountStore();
const quotes = usePortalQuotesStore();
const business = useBusinessStore();
const route = useRoute();
const router = useRouter();
const { t } = useI18n();

// Where the customer stands, and autopay, which the card shows beside every page, are asked once for the frame, as is
// how many quotes wait, which the nav counts; the business's facts are for the foot. The stores ask each only of a
// person whose role there sees it.
function fill(): void {
  void account.load();
  void account.loadAutopay();
  void quotes.load();
}
onMounted(() => {
  fill();
  void business.load();
});

// The switcher is offered from two customers, and never to staff viewing the portal, whose view is of one.
const switching = computed(() => !!session.me && session.me.accounts > 1 && !session.me.viewing);

// A switch to another customer forgets what was said of the last one, and asks again for the one now open.
watch(
  () => session.me?.customer.slug,
  (now, before) => {
    if (now && before && now !== before) {
      account.forget();
      quotes.forget();
      fill();
    }
  },
);

// How many invoices there are to pay, beside Invoices, while there are any.
const toPay = computed(() => account.overview?.open.length ?? 0);
const onInvoices = computed(() => ["portal-invoices", "portal-invoice", "portal-pay"].includes(String(route.name)));
const onQuotes = computed(() => ["portal-quotes", "portal-quote"].includes(String(route.name)));
const onSubscriptions = computed(() => ["portal-subscriptions", "portal-subscription"].includes(String(route.name)));

// Who the bar names: the contact, or their address when the customer names no contact.
const who = computed(() => session.me?.person.name || session.me?.person.email || "");

const foot = computed(() => {
  const facts = business.facts;
  return facts ? [facts.name, facts.email, facts.phone].filter(Boolean).join(" · ") : "";
});

// Nobody signed in any more, because they signed out or because the server ended the session, leaves for the sign-in
// page, and what was said of the account is forgotten. A session the server ended comes back to this page after
// signing in again; one signed out of starts afresh. A view the server ended goes back to admin, where staff came from.
watch(
  () => session.me,
  (me, before) => {
    if (!me) {
      account.forget();
      quotes.forget();
      if (before?.viewing) {
        leaveFor(before.viewing.back);
        return;
      }
      const back = session.ended && route.fullPath !== "/";
      void router.replace({ name: "portal-signin", query: back ? { next: route.fullPath } : {} });
    }
  },
);

// Stopping a view goes back to admin even when the server cannot be told: the view's cookie lasts its hour at most.
const stopping = ref(false);
async function stopViewing(back: string): Promise<void> {
  stopping.value = true;
  await session.stopViewing().catch(() => undefined);
  leaveFor(back);
}

// Signing out forgets the session even when the server cannot be told, and the watch above leaves the page. Staff
// viewing the portal stop viewing.
function signOut(): void {
  const viewing = session.me?.viewing;
  if (viewing) {
    void stopViewing(viewing.back);
    return;
  }
  void session.signOut().catch(() => undefined);
}
</script>

<template>
  <div v-if="session.me" class="bc-portal bc-b">
    <div v-if="session.me.viewing" class="bc-imp" role="status">
      <i class="bi bi-eye" aria-hidden="true"></i>
      <span
        ><b>{{ t("portal.viewing.title", { customer: session.me.customer.name }) }}</b>
        {{ t("portal.viewing.rest", { who }) }}</span
      >
      <button type="button" class="btn btn-sm" :disabled="stopping" @click="stopViewing(session.me.viewing.back)">
        {{ t("portal.viewing.stop") }}
      </button>
    </div>
    <header class="bc-pbar">
      <div class="bc-wrap">
        <RouterLink :to="{ name: 'portal-home' }" class="bc-logo" :aria-label="t('portal.home')">
          <BrandLogo />
        </RouterLink>
        <span class="small text-body-secondary d-none d-md-inline">
          {{ t("portal.billingFor", { name: session.me.customer.name }) }}
        </span>
        <div class="dropdown ms-auto">
          <button type="button" class="bc-acct" data-bs-toggle="dropdown" aria-expanded="false" aria-haspopup="menu">
            <StaffAvatar :name="who" accent />
            <b>{{ who }}</b>
            <i class="bi bi-chevron-down" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end bc-acct-menu">
            <li>
              <h6 class="dropdown-header">
                <b class="d-block text-body">{{ who }}</b>
                {{ session.me.customer.name }}
              </h6>
            </li>
            <li><hr class="dropdown-divider" /></li>
            <li v-if="session.can('methods')">
              <RouterLink :to="{ name: 'portal-methods' }" class="dropdown-item d-flex align-items-center gap-2">
                <i class="bi bi-credit-card" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("portal.methods") }}</span>
              </RouterLink>
            </li>
            <li v-if="session.can('account')">
              <RouterLink :to="{ name: 'portal-account' }" class="dropdown-item d-flex align-items-center gap-2">
                <i class="bi bi-building" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("portal.account") }}</span>
              </RouterLink>
            </li>
            <li v-if="session.can('account')">
              <RouterLink :to="{ name: 'portal-people' }" class="dropdown-item d-flex align-items-center gap-2">
                <i class="bi bi-people" aria-hidden="true"></i><span class="flex-grow-1">{{ t("portal.people") }}</span>
              </RouterLink>
            </li>
            <li>
              <RouterLink :to="{ name: 'portal-security' }" class="dropdown-item d-flex align-items-center gap-2">
                <i class="bi bi-shield-lock" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("portal.security") }}</span>
              </RouterLink>
            </li>
            <li>
              <RouterLink :to="{ name: 'portal-emails' }" class="dropdown-item d-flex align-items-center gap-2">
                <i class="bi bi-envelope" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("portal.emails") }}</span>
              </RouterLink>
            </li>
            <li><hr class="dropdown-divider" /></li>
            <li>
              <button type="button" class="dropdown-item d-flex align-items-center gap-2" @click="signOut">
                <i class="bi bi-box-arrow-right" aria-hidden="true"></i
                ><span class="flex-grow-1">{{ t("portal.signOut") }}</span>
              </button>
            </li>
          </ul>
        </div>
      </div>
    </header>
    <NoticeBand :text="business.notice" />
    <div class="bc-pgrid">
      <aside class="bc-pside">
        <PortalAccountCard
          :customer="session.me.customer"
          :overview="account.overview"
          :payable="account.payable"
          :autopay="account.autopay"
          :billing="account.billing"
          :manage="session.can('methods') && business.portal.autopay"
        >
          <template v-if="switching" #head>
            <PortalSwitcher :customer="session.me.customer" />
          </template>
        </PortalAccountCard>
        <nav class="bc-snav" :aria-label="t('portal.nav')">
          <RouterLink :to="{ name: 'portal-home' }">
            <i class="bi bi-house" aria-hidden="true"></i><span>{{ t("portal.overview") }}</span>
          </RouterLink>
          <RouterLink :to="{ name: 'portal-invoices' }" :aria-current="onInvoices ? 'page' : undefined">
            <i class="bi bi-receipt" aria-hidden="true"></i><span>{{ t("portal.invoices") }}</span>
            <span v-if="toPay > 0" class="badge rounded-pill text-bg-primary"
              ><span aria-hidden="true">{{ toPay }}</span
              ><span class="visually-hidden">{{ t("portal.toPay", { n: toPay }) }}</span></span
            >
          </RouterLink>
          <RouterLink
            v-if="session.can('quotes')"
            :to="{ name: 'portal-quotes' }"
            :aria-current="onQuotes ? 'page' : undefined"
          >
            <i class="bi bi-file-earmark-text" aria-hidden="true"></i><span>{{ t("portal.quotes") }}</span>
            <span v-if="quotes.count > 0" class="badge rounded-pill text-bg-primary"
              ><span aria-hidden="true">{{ quotes.count }}</span
              ><span class="visually-hidden">{{ t("portal.quotesWaiting", { n: quotes.count }) }}</span></span
            >
          </RouterLink>
          <RouterLink
            v-if="session.can('subscriptions')"
            :to="{ name: 'portal-subscriptions' }"
            :aria-current="onSubscriptions ? 'page' : undefined"
          >
            <i class="bi bi-arrow-repeat" aria-hidden="true"></i><span>{{ t("portal.subscriptions") }}</span>
          </RouterLink>
          <RouterLink v-if="session.can('payments')" :to="{ name: 'portal-payments' }">
            <i class="bi bi-clock-history" aria-hidden="true"></i><span>{{ t("portal.payments") }}</span>
          </RouterLink>
          <hr />
          <RouterLink v-if="session.can('methods')" :to="{ name: 'portal-methods' }">
            <i class="bi bi-credit-card" aria-hidden="true"></i><span>{{ t("portal.methods") }}</span>
          </RouterLink>
          <RouterLink v-if="session.can('account')" :to="{ name: 'portal-account' }">
            <i class="bi bi-building" aria-hidden="true"></i><span>{{ t("portal.account") }}</span>
          </RouterLink>
          <RouterLink v-if="session.can('account')" :to="{ name: 'portal-people' }">
            <i class="bi bi-people" aria-hidden="true"></i><span>{{ t("portal.people") }}</span>
          </RouterLink>
          <RouterLink :to="{ name: 'portal-security' }">
            <i class="bi bi-shield-lock" aria-hidden="true"></i><span>{{ t("portal.security") }}</span>
          </RouterLink>
          <RouterLink :to="{ name: 'portal-emails' }">
            <i class="bi bi-envelope" aria-hidden="true"></i><span>{{ t("portal.emails") }}</span>
          </RouterLink>
        </nav>
      </aside>
      <main id="main" class="min-w-0" tabindex="-1">
        <PageView :of="session.me.customer.slug" />
      </main>
    </div>
    <footer class="bc-pfoot">
      <div class="bc-wrap">
        <span>{{ foot }}</span>
        <span class="d-inline-flex flex-wrap align-items-center gap-3">
          <LanguageSelect />
          <span class="d-inline-flex align-items-center gap-2">{{ t("theme.label") }} <ThemeChoice /></span>
        </span>
        <PoweredBy v-if="business.own" />
      </div>
    </footer>
  </div>
</template>
