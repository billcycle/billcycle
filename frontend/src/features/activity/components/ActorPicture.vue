<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseLogo from "@/components/BaseLogo.vue";
import OrgTile from "@/components/OrgTile.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import type { Entry } from "@/features/activity/api";

// Who acted, as a picture beside their name, each drawn 28px as the drawing has them: BillCycle by its icon, a customer
// by their tile, and a member of staff by their initials. The name beside it says who it is, so none is read out.
defineProps<{ entry: Pick<Entry, "actor_kind" | "actor_name"> }>();
</script>

<template>
  <span v-if="entry.actor_kind === 'system'" class="bc-work-sys" aria-hidden="true"><BaseLogo variant="icon" /></span>
  <OrgTile v-else-if="entry.actor_kind === 'customer'" :name="entry.actor_name" class="bc-work-org" />
  <StaffAvatar v-else :name="entry.actor_name" />
</template>
