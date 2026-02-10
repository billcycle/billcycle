<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { getHome } from "@/features/home/api";
import HomeSetup from "@/features/home/components/HomeSetup.vue";
import { useSetup } from "@/features/home/composables/useSetup";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// Admin's home, where signing in lands. Until anything has been billed it is the first day's page: what is left to set
// up, for whoever may set it up; the four figures, at nothing, in the business's currency; and a card for the chart
// and one for what needs somebody, each saying how it fills.
//
// The Billed card's New invoice is for the roles that write invoices; the drawing's import beside it joins with
// importing. The figures, the chart, Needs attention and the next runs join with the records they are counted from;
// and the greeting by name with the first of them.
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const home = useLoad(getHome);
onMounted(home.load);
const setup = useSetup(home.data);

// The heading, which admin's bar ends with too, as the drawing's does; the tab says Home, as the route does.
const heading = computed(() => t("home.welcome"));
usePageCrumb(heading);

// Under the heading, the business's name, and while setup is left to do, that it takes a few minutes.
const sub = computed(() => {
  const name = home.data.value?.business_name ?? "";
  if (!setup.shown.value) {
    return name;
  }
  return name ? t("home.subSetup", { name }) : t("home.subSetupNoName");
});
const tiles = computed(() => {
  const nothing = money(0, home.data.value?.currency ?? "USD", locale.value);
  return [
    { label: t("home.outstanding"), sub: t("home.noInvoices") },
    { label: t("home.overdue"), sub: t("home.nothingOverdue") },
    { label: t("home.collected"), sub: t("home.noPayments") },
    { label: t("home.recurring"), sub: t("home.noSubscriptions") },
  ].map((tile) => ({ ...tile, value: nothing }));
});
</script>

<template>
  <PageHead :title="heading" :sub="sub" />
  <div v-if="home.error.value" class="alert alert-danger" role="alert">{{ home.error.value }}</div>
  <template v-if="home.data.value">
    <HomeSetup v-if="setup.shown.value" class="mb-4" :steps="setup.steps.value" :done="setup.done.value" />
    <div class="bc-kpis">
      <KpiTile v-for="tile in tiles" :key="tile.label" :label="tile.label" :value="tile.value" :sub="tile.sub" />
    </div>
    <div class="row g-4 mt-0">
      <div class="col-lg-7">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("home.billed") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <EmptyState :title="t('home.noInvoices')" :level="3">
              {{ t("home.billedEmpty") }}
              <template v-if="session.can('documents.write')" #actions>
                <RouterLink
                  :to="{ name: 'admin-invoice-new' }"
                  class="btn btn-primary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("home.newInvoice") }}
                </RouterLink>
              </template>
            </EmptyState>
          </div>
        </div>
      </div>
      <div class="col-lg-5">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("home.attention") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <EmptyState :title="t('home.attentionNone')" :level="3">{{ t("home.attentionEmpty") }}</EmptyState>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
