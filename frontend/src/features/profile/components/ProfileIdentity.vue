<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { groupName } from "@/features/settings/composables/useDirectoryWords";
import type { Staff } from "@/stores/adminSession";

// Who you are signed in as: your name, the username you sign in with, your email, your role, and how you sign in. A
// directory account's role comes from its group, which the card names.
defineProps<{ me: Staff }>();
const { t } = useI18n();
</script>

<template>
  <div class="card">
    <div class="card-body">
      <div class="d-flex flex-wrap align-items-center gap-3">
        <StaffAvatar :name="me.name" accent size="xl" />
        <div class="min-w-0">
          <h2 class="h4 mb-1">{{ me.name }}</h2>
          <div class="text-body-secondary mb-2 text-break">
            <span class="bc-mono">{{ me.username }}</span> · {{ me.email }}
          </div>
          <div class="bc-chips">
            <BaseChip tone="primary" icon="person-badge">{{ t(`roles.${me.role}`) }}</BaseChip>
            <BaseChip v-if="me.source === 'directory'" icon="diagram-3">{{ t("profile.directoryAccount") }}</BaseChip>
            <BaseChip v-else icon="key">{{ t("profile.localAccount") }}</BaseChip>
          </div>
        </div>
      </div>
      <p v-if="me.source === 'directory' && me.directory_group" class="small text-body-secondary mt-3 mb-0">
        {{ t("profile.roleFromGroup", { group: groupName(me.directory_group) }) }}
      </p>
    </div>
  </div>
</template>
