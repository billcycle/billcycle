<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import BaseChip from "@/components/BaseChip.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useLoad } from "@/composables/useLoad";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { groupName } from "@/features/settings/composables/useDirectoryWords";
import { getRoles, getTeam } from "@/features/team/api";
import { roles, type Permission, type Role } from "@/stores/adminSession";

// What each of the four roles can do, and who holds each. The roles are fixed, and so is what each may do: the server
// sends both (services/staff/roles.go), so this page cannot say other than what the server holds to.
//
// While the directory is on, each group mapped on Staff sign-in stands beside the role it gives, a chip each.
const { t } = useI18n();

const granted = useLoad(() => getRoles());
const team = useLoad(() => getTeam());
onMounted(() => {
  void granted.load();
  void team.load();
});

const holders = (role: Role) => (team.data.value ?? []).filter((m) => m.role === role);
const grants = (role: Role): Permission[] => granted.data.value?.roles.find((r) => r.role === role)?.permissions ?? [];
const groupsGiving = (role: Role): string[] => {
  const d = granted.data.value?.directory;
  return d?.on ? d.groups.filter((g) => g.role === role).map((g) => groupName(g.dn)) : [];
};

// Seeing settings is read-only for a role that may change none of them.
const settingsChanges = computed(
  () =>
    granted.data.value?.areas.find((a) => a.area === "settings")?.permissions.filter((p) => p !== "settings.read") ??
    [],
);
function cell(role: Role, permission: Permission): "yes" | "no" | "readOnly" {
  const has = grants(role);
  if (!has.includes(permission)) {
    return "no";
  }
  return permission === "settings.read" && !settingsChanges.value.some((p) => has.includes(p)) ? "readOnly" : "yes";
}
</script>

<template>
  <SettingsPage :title="t('settings.roles')" :sub="t('rolesPage.sub')">
    <template #actions>
      <RouterLink
        :to="{ name: 'admin-settings-team' }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-people" aria-hidden="true"></i>{{ t("rolesPage.team") }}
      </RouterLink>
    </template>
    <div v-if="granted.error.value || team.error.value" class="alert alert-danger" role="alert">
      {{ granted.error.value || team.error.value }}
    </div>
    <SettingsSection :title="t('rolesPage.fourRoles')" :sub="t('rolesPage.fourRolesAbout')">
      <ul class="list-group list-group-flush">
        <li v-for="role in roles" :key="role" class="list-group-item py-3">
          <div class="fw-semibold">{{ t(`roles.${role}`) }}</div>
          <div class="small text-body-secondary">{{ t(`rolesPage.about.${role}`) }}</div>
          <div v-if="team.data.value" class="d-flex flex-wrap align-items-center gap-2 mt-2">
            <span v-for="m in holders(role)" :key="m.id" class="d-inline-flex align-items-center gap-1 small">
              <StaffAvatar :name="m.name" />{{ m.name }}
            </span>
            <span v-if="holders(role).length === 0" class="small text-body-secondary">{{ t("rolesPage.noOne") }}</span>
            <BaseChip v-for="g in groupsGiving(role)" :key="g" icon="diagram-3">{{
              t("rolesPage.group", { group: g })
            }}</BaseChip>
          </div>
        </li>
      </ul>
    </SettingsSection>
    <SettingsSection v-if="granted.data.value" :title="t('rolesPage.whatEachCanDo')">
      <div class="table-responsive">
        <table class="table bc-matrix bc-set-matrix align-middle mb-0">
          <thead>
            <tr>
              <th scope="col">{{ t("rolesPage.what") }}</th>
              <th v-for="role in roles" :key="role" scope="col">{{ t(`roles.${role}`) }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="area in granted.data.value.areas" :key="area.area">
              <tr>
                <th scope="rowgroup" :colspan="roles.length + 1" class="bg-body-tertiary small">
                  {{ t(`areas.${area.area}`) }}
                </th>
              </tr>
              <tr v-for="permission in area.permissions" :key="permission">
                <td>{{ t(`permissions.${permission}`) }}</td>
                <td v-for="role in roles" :key="role">
                  <template v-if="cell(role, permission) === 'yes'">
                    <i class="bi bi-check-lg text-success" aria-hidden="true"></i
                    ><span class="visually-hidden">{{ t("rolesPage.yes") }}</span>
                  </template>
                  <span v-else-if="cell(role, permission) === 'readOnly'" class="small text-body-secondary">{{
                    t("rolesPage.readOnly")
                  }}</span>
                  <template v-else>
                    <span class="text-body-secondary" aria-hidden="true">—</span
                    ><span class="visually-hidden">{{ t("rolesPage.no") }}</span>
                  </template>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </SettingsSection>
  </SettingsPage>
</template>
