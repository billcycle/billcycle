<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import { usePortalLengths } from "@/composables/usePortalLengths";
import type { PortalDevice } from "@/features/portal-security/api";
import { useSecurityWords } from "@/features/portal-security/composables/useSecurityWords";

// Where the contact is signed in, as the drawing lists it: this device first, marked, with when it signed in; then each
// other, the latest used first, with when it was last used and Sign out. Where each is, is the address it signed in
// from, as there is no knowing the town. Sign out everywhere else waits until there is somewhere else.
const props = defineProps<{ sessions: PortalDevice[]; busy: boolean }>();
const emit = defineEmits<{ end: [device: PortalDevice]; endOthers: [] }>();
const { t } = useI18n();
const lengths = usePortalLengths();
const { moment, deviceName, deviceIcon } = useSecurityWords();

const listed = computed(() => [...props.sessions].sort((a, b) => Number(b.current) - Number(a.current)));
const others = computed(() => props.sessions.some((s) => !s.current));
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portalSecurity.where") }}</h2>
        <p class="bc-sub">{{ t("portalSecurity.whereSub", { length: lengths.stayFor.value }) }}</p>
      </div>
      <div class="bc-acts">
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm"
          :disabled="busy || !others"
          @click="emit('endOthers')"
        >
          {{ t("portalSecurity.signOutOthers") }}
        </button>
      </div>
    </div>
    <div class="card-body">
      <ul class="list-group list-group-flush">
        <li v-for="s in listed" :key="s.id" class="list-group-item d-flex align-items-center gap-3 px-0">
          <i class="bi fs-2 text-body-secondary flex-none" :class="deviceIcon(s)" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <div class="fw-semibold">
              {{ deviceName(s) }}
              <BaseChip v-if="s.current" tone="success">{{ t("portalSecurity.thisDevice") }}</BaseChip>
            </div>
            <div class="small text-body-secondary">
              {{
                s.current
                  ? t("portalSecurity.signedIn", { place: s.ip_address, when: moment(s.created_at) })
                  : t("portalSecurity.lastUsed", { place: s.ip_address, when: moment(s.last_seen_at) })
              }}
            </div>
          </div>
          <button
            v-if="!s.current"
            type="button"
            class="btn btn-outline-secondary btn-sm text-nowrap flex-none"
            :disabled="busy"
            :aria-label="t('portalSecurity.signOutOf', { device: deviceName(s) })"
            @click="emit('end', s)"
          >
            {{ t("portalSecurity.signOut") }}
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>
