<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Dropdown from "bootstrap/js/dist/dropdown";
import { onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import { errorMessage } from "@/api/http";
import OrgTile from "@/components/OrgTile.vue";
import { useAccountLine } from "@/composables/useAccountLine";
import { usePortalSessionStore, type PortalCustomer } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

// The account card's head for somebody who signs in for several customers, as a bookkeeper does (the drawing's layout
// B): the customer open, with Switch account under its name, which opens a menu across the card of every customer they
// sign in for, each with where it stands and a check on the one open. Choosing another opens it in this session and
// goes to its overview, which the frame then fills for it; choosing the one open goes to its overview, as the drawing's
// does. Where each stands is asked again every time the menu opens, as paying one changes it.
const props = defineProps<{ customer: PortalCustomer }>();
const session = usePortalSessionStore();
const toasts = useToastsStore();
const router = useRouter();
const line = useAccountLine();
const { t } = useI18n();

const toggle = useTemplateRef<HTMLButtonElement>("toggle");
const busy = ref(false);

// A list that could not be asked for keeps the one there is: the menu still opens what it lists.
function refresh(): void {
  void session.loadAccounts().catch(() => undefined);
}
onMounted(() => {
  refresh();
  toggle.value?.addEventListener("show.bs.dropdown", refresh);
});
onBeforeUnmount(() => toggle.value?.removeEventListener("show.bs.dropdown", refresh));

async function choose(slug: string): Promise<void> {
  if (toggle.value) {
    Dropdown.getOrCreateInstance(toggle.value).hide();
  }
  busy.value = true;
  try {
    if (slug !== props.customer.slug) {
      await session.switchTo(slug);
    }
    await router.push({ name: "portal-home" });
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="dropdown mb-3">
    <button
      ref="toggle"
      type="button"
      class="btn w-100 d-flex align-items-center gap-2 text-start p-0 border-0"
      data-bs-toggle="dropdown"
      aria-expanded="false"
      aria-haspopup="menu"
      :disabled="busy"
    >
      <OrgTile :name="customer.name" />
      <span class="min-w-0 flex-grow-1">
        <span class="d-block fw-semibold text-truncate">{{ customer.name }}</span>
        <span class="d-block small text-body-secondary">{{ t("portal.switchAccount") }}</span>
      </span>
      <i class="bi bi-chevron-expand text-body-secondary flex-none" aria-hidden="true"></i>
    </button>
    <ul class="dropdown-menu w-100">
      <li v-for="a in session.accounts ?? []" :key="a.slug">
        <button
          type="button"
          class="dropdown-item d-flex align-items-center gap-2 py-2"
          :aria-current="a.open ? 'true' : undefined"
          @click="choose(a.slug)"
        >
          <OrgTile :name="a.name" />
          <span class="flex-grow-1 min-w-0 text-wrap">
            <span class="d-block fw-semibold">{{ a.name }}</span>
            <span class="d-block small text-body-secondary">{{ line(a) }}</span>
          </span>
          <i v-if="a.open" class="bi bi-check-lg text-primary flex-none" aria-hidden="true"></i>
        </button>
      </li>
    </ul>
  </div>
</template>
