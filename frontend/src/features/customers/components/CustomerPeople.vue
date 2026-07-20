<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useAction } from "@/composables/useAction";
import { useDayList } from "@/composables/useDayList";
import { sendPersonLink, type Customer, type Person } from "@/features/customers/api";
import PersonModal from "@/features/customers/components/PersonModal.vue";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { useToastsStore } from "@/stores/toasts";
import { shortDay } from "@/utils/dates";

// The customer's People tab, as drawn (admin-customer:people): who signs in to the portal for them, and what each gets
// by email, the contact first. Each person is their initials, their name, and under it their address and what they are
// there ("Outside bookkeeper, Cole Bookkeeping"); what they can do, the account owners' in the accent colour, under the
// name on a phone; what they get by email; and their last visit, "Not yet" for somebody who has not come, or "Can't
// sign in" for somebody who gets copies alone. Somebody who signs in for other customers with the same sign-in, as a
// bookkeeper does, has them named under the rest ("Also pays for Bluebird Bakery and Ember & Oak Bistro, with the same
// sign-in"), with What Jamie sees, which views the portal as them, for the roles that may view it.
//
// The contact's row has Send a sign-in link, its icon alone on a phone, as drawn; everybody else's has Edit, the window
// Add a person opens, which changes or removes them, and sends a sign-in link to somebody who can sign in. The contact
// is changed on the customer's form, which names them. A role that may not change the customer, or an archived
// customer, has the list alone. What changed is said once it is done (changed), for the page to read it again.
const props = defineProps<{ customer: Customer; people: Person[]; canEdit: boolean; canViewAs: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const { t } = useI18n();
const toasts = useToastsStore();
const list = useDayList();
const viewing = useViewAsCustomer();

const open = computed(() => !props.customer.archived_at);
const changes = computed(() => props.canEdit && open.value);

const named = (p: Person): string => p.name || p.email;
const first = (p: Person): string => (p.name || p.email).replace(/^\S+\.\s+/, "").split(/\s+/)[0]!;
// What they are there, after their address: their title, at their firm.
function about(p: Person): string {
  if (p.title && p.firm) {
    return t("customers.people.titleAtFirm", { title: p.title, firm: p.firm });
  }
  return p.title || p.firm;
}
// What they get by email, as one list that starts with a capital, as drawn.
function gets(p: Person): string {
  const on = (["invoices", "receipts", "quotes", "reminders"] as const).filter((g) => p[g]);
  const said = list(on.map((g) => t(`customers.people.emails.${g}`)));
  return said ? said.charAt(0).toUpperCase() + said.slice(1) : t("customers.people.getsNothing");
}
// The other customers they sign in for: "Also pays for …" when they pay at each, else "Also signs in for …".
function also(p: Person): string {
  const names = list(p.also.map((a) => a.name));
  const pays = p.also.every((a) => a.role === "owner" || a.role === "pays");
  return t(pays ? "customers.people.alsoPays" : "customers.people.alsoSigns", { names });
}
const tone = (p: Person) => (p.role === "owner" ? "primary" : "secondary");

// ---- Add a person and Edit
const editing = ref(false);
const chosen = ref<Person | null>(null);
function edit(p: Person | null): void {
  chosen.value = p;
  editing.value = true;
}

const linking = useAction(async (p: Person) => {
  await sendPersonLink(props.customer.slug, p.id);
  toasts.success(t("customers.portal.sent", { email: p.email }));
  emit("changed");
});
async function link(p: Person): Promise<void> {
  if (!(await linking.run(p))) {
    toasts.error(linking.error.value);
  }
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.people.title") }}</h2>
        <p class="bc-sub">{{ t("customers.people.sub", { name: customer.name }) }}</p>
      </div>
      <div v-if="changes" class="bc-acts">
        <button
          type="button"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          @click="edit(null)"
        >
          <i class="bi bi-person-plus" aria-hidden="true"></i>{{ t("customers.people.add") }}
        </button>
      </div>
    </div>
    <div class="table-responsive">
      <table class="table align-middle mb-0">
        <thead>
          <tr>
            <th scope="col">{{ t("customers.people.person") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("customers.people.can") }}</th>
            <th scope="col" class="d-none d-lg-table-cell">{{ t("customers.people.gets") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("customers.people.lastVisit") }}</th>
            <th scope="col"></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in people" :key="p.id" :data-test="`person-${p.id}`">
            <td>
              <span class="d-flex align-items-start gap-2">
                <StaffAvatar :name="named(p)" />
                <span class="min-w-0">
                  <span class="fw-semibold">{{ named(p) }}</span>
                  <span v-if="p.name || about(p)" class="bc-cell-sub"
                    ><span v-if="p.name" class="text-break">{{ p.email }}</span
                    >{{ p.name && about(p) ? " · " : "" }}{{ about(p) }}</span
                  >
                  <span v-if="p.also.length > 0" class="d-block small mt-1" data-test="also"
                    ><i class="bi bi-arrow-left-right text-body-secondary me-1" aria-hidden="true"></i>{{ also(p)
                    }}<template v-if="canViewAs && open && p.signs_in"
                      >{{ " · "
                      }}<button
                        type="button"
                        class="btn btn-link p-0 align-baseline bc-small-link"
                        :disabled="viewing.busy.value"
                        @click="viewing.open(customer.slug, '/', p.id)"
                      >
                        {{ t("customers.people.sees", { name: first(p) }) }}
                      </button></template
                    ></span
                  >
                  <span class="d-block d-md-none mt-1"
                    ><BaseChip :tone="tone(p)">{{ t(`people.can.${p.role}.title`) }}</BaseChip></span
                  >
                </span>
              </span>
            </td>
            <td class="d-none d-md-table-cell">
              <BaseChip :tone="tone(p)">{{ t(`people.can.${p.role}.title`) }}</BaseChip>
            </td>
            <td class="d-none d-lg-table-cell">{{ gets(p) }}</td>
            <td class="d-none d-md-table-cell">
              <span v-if="p.visited_at" class="bc-num">{{ shortDay(p.visited_at) }}</span>
              <span v-else class="text-nowrap"
                ><span class="text-body-secondary">{{
                  p.signs_in ? t("customers.people.notYet") : t("customers.people.cannot")
                }}</span></span
              >
            </td>
            <td>
              <div v-if="changes" class="text-end text-nowrap">
                <template v-if="p.contact">
                  <span class="d-none d-md-inline"
                    ><button
                      type="button"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                      :disabled="linking.busy.value"
                      @click="link(p)"
                    >
                      <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("customers.people.sendLink") }}
                    </button></span
                  ><span class="d-md-none"
                    ><button
                      type="button"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                      :title="t('customers.people.sendLink')"
                      :aria-label="t('customers.people.sendLink')"
                      :disabled="linking.busy.value"
                      @click="link(p)"
                    >
                      <i class="bi bi-envelope" aria-hidden="true"></i></button
                  ></span>
                </template>
                <button v-else type="button" class="btn btn-sm btn-outline-secondary" @click="edit(p)">
                  {{ t("customers.people.edit") }}<span class="visually-hidden">{{ " " + named(p) }}</span>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <PersonModal
      v-if="changes"
      v-model:open="editing"
      :slug="customer.slug"
      :customer="customer.name"
      :person="chosen"
      @saved="emit('changed')"
      @removed="emit('changed')"
    />
  </div>
</template>
