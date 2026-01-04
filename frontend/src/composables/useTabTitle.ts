// SPDX-License-Identifier: Apache-2.0
import { computed, watchEffect } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";

import { app } from "@/content/app";
import { useTitleStore } from "@/stores/title";

// useTabTitle keeps the title of the tab, from the root of the application: which page this is and then the product's
// name ("Invoices · BillCycle"), taken from what the page has said of itself (usePageTitle) or else from its route. A
// page that says neither is the name alone.
export function useTabTitle(): void {
  const route = useRoute();
  const titles = useTitleStore();
  const { t } = useI18n();
  const title = computed(() => {
    const page = titles.own || (route.meta.title ? t(route.meta.title) : "");
    return page ? `${page} · ${app.name}` : app.name;
  });
  watchEffect(() => {
    document.title = title.value;
  });
}
