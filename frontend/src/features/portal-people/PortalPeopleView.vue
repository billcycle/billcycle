<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useLoad } from "@/composables/useLoad";
import type { MemberRole } from "@/features/customers/api";
import { usePersonWords } from "@/features/customers/composables/usePersonWords";
import { getPeople, type PortalPerson } from "@/features/portal-people/api";
import PortalPersonModal from "@/features/portal-people/components/PortalPersonModal.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { dayAndTime } from "@/utils/dates";
import { upperFirst } from "@/utils/words";
import { sentences } from "@/utils/lists";

// Who can sign in for the customer, and what each gets by email, as the drawing's portal-people has it, for its account
// owners. Each person is their initials, their name, the person signed in "(you)", and under it their address; what
// they can do, the account owners' in the accent colour, under the name on a phone; what they get by email; and when
// they last signed in, "Not yet" for somebody who has not, or "Can't sign in" for somebody who gets copies alone.
//
// Somebody who signs in for other customers of the business with the same sign-in, as a bookkeeper does, has their
// firm's line under their address, and the foot of the list says so of them, and that the customer sees only its own
// account and they see here only what their role allows, as drawn: the server says only that there are others, as a
// customer learns nothing of the business's other customers. The person signed in is left out of the foot, as it would
// tell them of themselves. Of somebody an owner added, the server says none of it until they come: the list has them by
// the name the owner typed.
//
// Add someone opens the drawing's window, and everybody's Edit the same window, which changes or removes them, but the
// person signed in, as drawn, whose own emails are on Emails and whose role is another owner's to change, and the
// contact, whom the customer's form at the business names. Under the list, what each role can do. Staff viewing the
// portal as the owner sees it find the buttons off, as the server would refuse the change. While Settings › Customer
// portal has adding and removing people turned off, the list is there to read, with no Add someone and no Edit, and a
// line under it says whom to write to instead.
const { t } = useI18n();
const session = usePortalSessionStore();
const business = useBusinessStore();
const { named, first, gets } = usePersonWords();
const viewing = computed(() => session.me?.viewing != null);
const customer = computed(() => session.me?.customer.name ?? "");

const load = useLoad(async () => (await getPeople()).items);
onMounted(() => void load.load());
const people = computed(() => load.data.value);

// The roles as "What each can do" lists them, the drawing's order: the account owner's first.
const ROLES: MemberRole[] = ["owner", "pays", "quotes", "email"];
const tone = (p: PortalPerson) => (p.role === "owner" ? "primary" : "secondary");
const lastIn = (p: PortalPerson): string => upperFirst(dayAndTime(p.visited_at!));

// The firm's line, under the address of somebody who signs in for other customers too.
const oneSignIn = (p: PortalPerson): string =>
  p.firm ? t("portalPeople.oneSignIn", { firm: p.firm }) : t("portalPeople.oneSignInAlone");

// The foot's lines: each person but the one signed in who signs in for other customers too, as the drawing's
// bookkeeper does.
const elsewhere = computed(() => (people.value ?? []).filter((p) => p.elsewhere && !p.you));
function also(p: PortalPerson): string {
  const name = business.facts?.name ?? "";
  const key = p.elsewhere === "pays" ? "alsoPays" : "alsoSigns";
  const one = name
    ? t(`portalPeople.${key}`, { name: named(p), business: name })
    : t(`portalPeople.${key}NoName`, { name: named(p) });
  const role = t(`people.can.${p.role}.title`);
  return sentences([one, t("portalPeople.seesOnly", { customer: customer.value, first: first(p), role })]);
}

// ---- Add someone and Edit
const editing = ref(false);
const chosen = ref<PortalPerson | null>(null);
function edit(p: PortalPerson | null): void {
  chosen.value = p;
  editing.value = true;
}
</script>

<template>
  <PageHead :title="t('portalPeople.title')" :sub="t('portalPeople.sub')" />
  <div v-if="load.error.value && !people" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <div v-if="people" class="vstack gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalPeople.count", { n: people.length, customer }, people.length) }}</h2>
        </div>
        <div v-if="business.portal.people" class="bc-acts">
          <button
            type="button"
            class="btn btn-primary btn-sm d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="edit(null)"
          >
            <i class="bi bi-person-plus" aria-hidden="true"></i>{{ t("portalPeople.add") }}
          </button>
        </div>
      </div>
      <div class="table-responsive">
        <table class="table table-hover align-middle mb-0">
          <thead>
            <tr>
              <th scope="col">{{ t("portalPeople.person") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("portalPeople.can") }}</th>
              <th scope="col" class="d-none d-lg-table-cell">{{ t("portalPeople.gets") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("portalPeople.lastSignedIn") }}</th>
              <th scope="col">
                <span class="visually-hidden">{{ t("portalPeople.edit") }}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in people" :key="p.id" :data-test="`person-${p.id}`">
              <td>
                <div class="d-flex align-items-center gap-2">
                  <StaffAvatar :name="named(p)" />
                  <div class="min-w-0">
                    <span class="fw-semibold">{{ named(p) }}</span><template v-if="p.you"
                      >{{ " " }}<span class="text-body-secondary">{{ t("portalPeople.you") }}</span></template
                    >
                    <span v-if="p.name" class="bc-cell-sub text-break">{{ p.email }}</span>
                    <span v-if="p.elsewhere" class="bc-cell-sub" data-test="one-sign-in">{{ oneSignIn(p) }}</span>
                    <span class="d-block d-md-none mt-1"
                      ><BaseChip :tone="tone(p)">{{ t(`people.can.${p.role}.title`) }}</BaseChip></span
                    >
                  </div>
                </div>
              </td>
              <td class="d-none d-md-table-cell">
                <BaseChip :tone="tone(p)">{{ t(`people.can.${p.role}.title`) }}</BaseChip>
              </td>
              <td class="d-none d-lg-table-cell">{{ gets(p) }}</td>
              <td class="d-none d-md-table-cell">
                <span v-if="p.visited_at" class="text-nowrap">{{ lastIn(p) }}</span>
                <span v-else class="text-body-secondary">{{
                  p.signs_in ? t("portalPeople.notYet") : t("portalPeople.cannot")
                }}</span>
              </td>
              <td>
                <div v-if="!p.you && !p.contact && business.portal.people" class="text-end">
                  <button type="button" class="btn btn-outline-secondary btn-sm" :disabled="viewing" @click="edit(p)">
                    {{ t("portalPeople.edit") }}<span class="visually-hidden">{{ " " + named(p) }}</span>
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!business.portal.people" class="card-footer bg-transparent">
        <PortalTurnedOff what="people" />
      </div>
      <div v-if="elsewhere.length > 0" class="card-footer bg-transparent vstack gap-2">
        <p
          v-for="p in elsewhere"
          :key="p.id"
          class="small text-body-secondary d-flex gap-2 mb-0"
          :data-test="`also-${p.id}`"
        >
          <i class="bi bi-people flex-none mt-1" aria-hidden="true"></i><span>{{ also(p) }}</span>
        </p>
      </div>
    </div>
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalPeople.roles") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <dl class="bc-dl">
          <template v-for="r in ROLES" :key="r">
            <dt>{{ t(`people.can.${r}.title`) }}</dt>
            <dd>{{ t(`people.can.${r}.about`) }}</dd>
          </template>
        </dl>
      </div>
    </div>
  </div>
  <PortalPersonModal v-model:open="editing" :person="chosen" @saved="load.load()" @removed="load.load()" />
</template>
