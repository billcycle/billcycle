<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Customer } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { shortDay } from "@/utils/dates";

// A list of customers: each one's tile and name, with who to deal with there and where they are under it, and how far
// their contact has come into the portal, as the drawing marks it: a green dot and when they last visited, Invited with
// the day under it, or Never signed in, muted; that column is left out below the widest screens, as drawn. Each row
// opens the customer's page; its name is the link to it, for the keyboard. The balance and the subscription join as
// the home page and the subscriptions do. A list with none in it says why (empty).
defineProps<{ customers: Customer[]; empty: string }>();
const { t } = useI18n();
const { place } = useCustomerWords();
const router = useRouter();

const opening = (c: Customer): RouteLocationRaw => ({ name: "admin-customer", params: { slug: c.slug } });
const under = (c: Customer): string => [c.contact, place(c)].filter(Boolean).join(" · ");

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(c: Customer, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(c));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("customers.customer") }}</th>
          <th scope="col" class="d-none d-xl-table-cell">{{ t("customers.portal.column") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in customers" :key="c.slug" @click="open(c, $event)">
          <td>
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="c.name" />
              <span class="min-w-0">
                <RouterLink :to="opening(c)" class="fw-semibold text-reset text-decoration-none">{{
                  c.name
                }}</RouterLink>
                <span v-if="under(c)" class="bc-cell-sub">{{ under(c) }}</span>
              </span>
            </span>
          </td>
          <td class="d-none d-xl-table-cell">
            <span
              v-if="c.portal.standing === 'visited' && c.portal.at"
              class="d-inline-flex align-items-center gap-2 text-nowrap"
            >
              <span class="bc-dot ok" aria-hidden="true"></span
              >{{ t("customers.portal.listVisited", { day: shortDay(c.portal.at) }) }}
            </span>
            <template v-else-if="c.portal.standing === 'invited' && c.portal.at">
              <StatusBadge tone="accent">{{ t("customers.portal.listInvited") }}</StatusBadge>
              <span class="bc-cell-sub">{{ shortDay(c.portal.at) }}</span>
            </template>
            <span v-else class="text-body-secondary">{{ t("customers.portal.never") }}</span>
          </td>
        </tr>
        <tr v-if="customers.length === 0">
          <td colspan="2" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
