<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import type { Customer } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";

// A list of customers: each one's tile and name, with who to deal with there and where they are under it. Each row opens
// the customer's page; its name is the link to it, for the keyboard. The balance, the portal and the subscription join
// as the invoices, the portal and the subscriptions do. A list with none in it says why (empty).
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
        </tr>
        <tr v-if="customers.length === 0">
          <td class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
