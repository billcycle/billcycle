<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import PageHead from "@/components/PageHead.vue";
import { getSettings, type Health } from "@/features/settings/api";
import { useAdminSessionStore } from "@/stores/adminSession";

// A settings section, beside the settings' own sections: the page's head says Settings, the sections are listed down the
// side (across the top, below 1200px), and the section's own head and body are beside them, no wider than its options
// read well at, but for an editor, which takes all the room there is (wide).
//
// Every section the drawing has is listed, in its groups: Business, Billing, Customers and System. Each needs only
// settings.read, which the page itself needs, but Import & export, which only those who may change the server's
// settings see (settings.server): Admins.
//
// A section that reports on something has a dot beside it saying how it stands (health): Payments, while a payment
// provider has its keys, warns while one of their events waits for staff or the catch-up on one cannot ask it for its
// events; Sending mail warns while email has nowhere to go and fails while the mail server does; Staff sign-in, while
// the directory is on, warns while a backup server answers in the first one's place and fails while none does; and
// Server takes the worst of these and its workers. A page that reads the settings itself passes what it read, and
// keeps it current as it saves; on any other the side nav reads it, and says nothing of it if it cannot.
const props = withDefaults(
  defineProps<{ title: string; sub?: string; health?: Record<string, Health> | null; wide?: boolean }>(),
  { sub: "", health: undefined, wide: false },
);
const { t } = useI18n();

const own = ref<Record<string, Health> | null>(null);
onMounted(async () => {
  if (props.health !== undefined) {
    return;
  }
  try {
    own.value = (await getSettings()).health;
  } catch {
    // Only the dots are missing, which the page does not need.
  }
});
const dots = computed(() => (props.health === undefined ? own.value : props.health) ?? {});

// Email templates is the section somebody is in on its list and on the editor of any one of them, which has an address
// of its own under it; Import & export, on its overview and on the steps of an import file and of a CSV file.
const route = useRoute();
const inTemplates = computed(
  () => route.name === "admin-settings-templates" || route.name === "admin-settings-template",
);
const inData = computed(
  () =>
    route.name === "admin-settings-data" ||
    route.name === "admin-settings-data-import" ||
    route.name === "admin-settings-data-csv",
);
const session = useAdminSessionStore();
</script>

<template>
  <PageHead :title="t('settings.title')" />
  <div class="bc-side">
    <nav class="bc-sidenav" :aria-label="t('settings.title')">
      <h2 class="h6">{{ t("settings.groups.business") }}</h2>
      <RouterLink :to="{ name: 'admin-settings-general' }">
        <i class="bi bi-building" aria-hidden="true"></i><span>{{ t("settings.general") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-branding' }">
        <i class="bi bi-palette" aria-hidden="true"></i><span>{{ t("settings.branding") }}</span>
      </RouterLink>
      <h2 class="h6">{{ t("settings.groups.billing") }}</h2>
      <RouterLink :to="{ name: 'admin-settings-invoicing' }">
        <i class="bi bi-receipt" aria-hidden="true"></i><span>{{ t("settings.invoicing") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-taxes' }">
        <i class="bi bi-percent" aria-hidden="true"></i><span>{{ t("settings.taxes") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-payments' }">
        <i class="bi bi-credit-card" aria-hidden="true"></i><span>{{ t("settings.payments") }}</span>
        <span v-if="dots.payments" class="bc-dot" :class="dots.payments"></span>
        <span v-if="dots.payments && dots.payments !== 'ok'" class="visually-hidden">
          {{ t(`settings.health.${dots.payments}`) }}
        </span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-autopay' }">
        <i class="bi bi-arrow-repeat" aria-hidden="true"></i><span>{{ t("settings.autopay") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-late-fees' }">
        <i class="bi bi-hourglass-split" aria-hidden="true"></i><span>{{ t("settings.late_fees") }}</span>
      </RouterLink>
      <h2 class="h6">{{ t("settings.groups.customers") }}</h2>
      <RouterLink :to="{ name: 'admin-settings-custom-fields' }">
        <i class="bi bi-ui-checks" aria-hidden="true"></i><span>{{ t("settings.custom_fields") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-portal' }">
        <i class="bi bi-window" aria-hidden="true"></i><span>{{ t("settings.portal") }}</span>
      </RouterLink>
      <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-settings-templates' }" custom>
        <a :href="href" :aria-current="inTemplates ? 'page' : undefined" @click="navigate">
          <i class="bi bi-envelope-paper" aria-hidden="true"></i><span>{{ t("settings.templates") }}</span>
        </a>
      </RouterLink>
      <h2 class="h6">{{ t("settings.groups.system") }}</h2>
      <RouterLink :to="{ name: 'admin-settings-mail' }">
        <i class="bi bi-send" aria-hidden="true"></i><span>{{ t("settings.mail") }}</span>
        <span v-if="dots.mail" class="bc-dot" :class="dots.mail"></span>
        <span v-if="dots.mail && dots.mail !== 'ok'" class="visually-hidden">{{
          t(`settings.health.${dots.mail}`)
        }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-signin' }">
        <i class="bi bi-shield-lock" aria-hidden="true"></i><span>{{ t("settings.signin") }}</span>
        <span v-if="dots.signin" class="bc-dot" :class="dots.signin"></span>
        <span v-if="dots.signin && dots.signin !== 'ok'" class="visually-hidden">
          {{ t(`settings.health.${dots.signin}`) }}
        </span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-team' }">
        <i class="bi bi-people" aria-hidden="true"></i><span>{{ t("settings.team") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-roles' }">
        <i class="bi bi-person-badge" aria-hidden="true"></i><span>{{ t("settings.roles") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-server' }">
        <i class="bi bi-hdd-stack" aria-hidden="true"></i><span>{{ t("settings.server") }}</span>
        <span v-if="dots.server" class="bc-dot" :class="dots.server"></span>
        <span v-if="dots.server && dots.server !== 'ok'" class="visually-hidden">
          {{ t(`settings.health.${dots.server}`) }}
        </span>
      </RouterLink>
      <RouterLink
        v-if="session.can('settings.server')"
        v-slot="{ href, navigate }"
        :to="{ name: 'admin-settings-data' }"
        custom
      >
        <a :href="href" :aria-current="inData ? 'page' : undefined" @click="navigate">
          <i class="bi bi-database" aria-hidden="true"></i><span>{{ t("settings.data") }}</span>
        </a>
      </RouterLink>
    </nav>
    <div class="bc-side-main" :class="{ wide }">
      <PageHead section :title="title" :sub="sub">
        <template v-if="$slots.sub" #sub><slot name="sub" /></template>
        <template v-if="$slots.actions" #actions><slot name="actions" /></template>
      </PageHead>
      <slot />
    </div>
  </div>
</template>
