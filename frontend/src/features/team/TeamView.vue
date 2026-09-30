<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { groupName } from "@/features/settings/composables/useDirectoryWords";
import { getRoles, getTeam, type Member, type WithTemporary } from "@/features/team/api";
import AddPersonModal from "@/features/team/components/AddPersonModal.vue";
import TeamMember from "@/features/team/components/TeamMember.vue";
import TemporaryPasswordModal from "@/features/team/components/TemporaryPasswordModal.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// Who can sign in to admin, with what username and role. Every role that may see settings sees the team; only an Admin
// changes it (Add a person, a role, turning somebody off or on, unlocking), and only an Admin sets a temporary password,
// which is shown once.
//
// Under the team, From the directory says how people join from the directory: the groups mapped on Staff sign-in and
// the role each gives. While the directory is off, it is there only for those who signed in with it, to say that they
// cannot sign in until it is on again. Add a person offers the directory only while it is on.
const session = useAdminSessionStore();
const { t } = useI18n();

const team = useLoad(() => getTeam());
const joining = useLoad(() => getRoles());
onMounted(() => {
  void team.load();
  void joining.load();
});
const people = computed(() => team.data.value ?? []);
const directoryOn = computed(() => joining.data.value?.directory.on ?? false);
const groups = computed(() => joining.data.value?.directory.groups ?? []);
const fromDirectory = computed(
  () => !!joining.data.value && (directoryOn.value || people.value.some((m) => m.source === "directory")),
);

const adding = ref(false);
const showing = ref(false);
const given = ref<WithTemporary | null>(null);
const added = ref(false);

function show(answer: WithTemporary, isNew: boolean): void {
  given.value = answer;
  added.value = isNew;
  showing.value = true;
}

// A change to somebody leaves them where they are in the list, though the server lists people by role: a row that moved
// as its role was chosen would take the focus with it. The next read puts them in their place.
function changed(member: Member): void {
  team.data.value = people.value.map((m) => (m.id === member.id ? member : m));
}

// Somebody added is put in their place by reading the list again, in the server's order. They are shown at the end until
// the answer comes.
function onAdded(answer: WithTemporary): void {
  team.data.value = [...people.value, answer.member];
  void team.load();
  show(answer, true);
}

function onGiven(answer: WithTemporary): void {
  changed(answer.member);
  show(answer, false);
}
</script>

<template>
  <SettingsPage :title="t('settings.team')" :sub="t('team.sub')">
    <template v-if="session.can('settings.team')" #actions>
      <button type="button" class="btn btn-primary d-inline-flex align-items-center gap-2" @click="adding = true">
        <i class="bi bi-person-plus" aria-hidden="true"></i>{{ t("team.add") }}
      </button>
    </template>
    <div v-if="team.error.value" class="alert alert-danger" role="alert">{{ team.error.value }}</div>
    <SettingsSection v-if="team.data.value" :title="t('team.people', people.length)" :sub="t('team.about')">
      <ul class="list-group list-group-flush">
        <li
          class="list-group-item py-2 d-none d-md-flex align-items-center gap-3 small text-body-secondary fw-semibold"
          aria-hidden="true"
        >
          <div class="flex-grow-1 bc-set-who">{{ t("team.person") }}</div>
          <div class="bc-set-user">{{ t("team.username") }}</div>
          <div class="bc-set-role">{{ t("team.role") }}</div>
        </li>
        <TeamMember v-for="m in people" :key="m.id" :member="m" @changed="changed" @given="onGiven" />
      </ul>
    </SettingsSection>
    <SettingsSection v-if="team.data.value && fromDirectory" :title="t('team.directory.title')">
      <SettingRow :title="t('team.directory.joining')">
        <template #help>
          <I18nT :keypath="directoryOn ? 'team.directory.joiningHelp' : 'team.directory.offHelp'" scope="global">
            <template #signin>
              <RouterLink :to="{ name: 'admin-settings-signin' }">{{ t("team.signin") }}</RouterLink>
            </template>
          </I18nT>
        </template>
        <div v-if="!directoryOn" class="small text-body-secondary">{{ t("team.directory.off") }}</div>
        <div v-else-if="groups.length" class="small">
          <div v-for="g in groups" :key="g.dn">
            <I18nT keypath="team.directory.gives" scope="global">
              <template #group>{{ groupName(g.dn) }}</template>
              <template #role>
                <b>{{ t(`roles.${g.role}`) }}</b>
              </template>
            </I18nT>
          </div>
        </div>
        <div v-else class="small text-body-secondary">{{ t("team.directory.noGroups") }}</div>
        <template #source>
          <span>{{ t("team.directory.source") }}</span>
        </template>
      </SettingRow>
    </SettingsSection>
  </SettingsPage>
  <AddPersonModal v-model:open="adding" :directory="directoryOn" @added="onAdded" />
  <TemporaryPasswordModal v-model:open="showing" :given="given" :added="added" />
</template>
