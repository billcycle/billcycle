<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { useRecent } from "@/composables/useRecent";
import {
  sendReset,
  setDisabled,
  setRole,
  setTemporaryPassword,
  unlock,
  type Member,
  type WithTemporary,
} from "@/features/team/api";
import { roles, useAdminSessionStore, type Role } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { dayAndTime, timeOfDay } from "@/utils/dates";

// One person on the team: who they are and how they stand, their username and role, and under their name what can be
// done for them. On a phone the username and role fold under the name. What the person signed in may not do is left
// out, and so is anything for themselves but their profile: nobody changes their own role or turns themselves off.
//
// Each change may ask for the password again (useRecent). What the server refuses, such as the last Admin's role, is
// said in a notice, and the role goes back to what it was. Reset password emails a link to choose a new password, to
// somebody turned on with an address to send it to; the notice says where it went. The drawing's two-step column and
// Reset two-step join with two-step sign-in.
const props = defineProps<{ member: Member }>();
const emit = defineEmits<{ changed: [member: Member]; given: [given: WithTemporary] }>();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const withRecent = useRecent();
const { t } = useI18n();
// How long a reset link works, in words, as Settings › Staff sign-in has it: "15 minutes", "an hour".
const lengthWords = useLengthWords("hours", { inSentence: true });

const me = computed(() => props.member.id === session.me?.id);
const first = computed(() => props.member.name.split(/\s+/)[0] ?? "");
const locked = computed(() => !!props.member.locked_until && new Date(props.member.locked_until) > new Date());

// How they stand: a temporary password to use, one to replace, or when they last signed in.
const standing = computed(() => {
  const temporary = props.member.temporary;
  if (temporary) {
    const spent = !!temporary.used_at || (!!temporary.expires_at && new Date(temporary.expires_at) <= new Date());
    return spent ? t("team.needsTemporary") : t("team.hasTemporary");
  }
  return props.member.last_sign_in_at
    ? t("team.lastSignedIn", { when: dayAndTime(props.member.last_sign_in_at) })
    : t("team.notSignedIn");
});

const chosen = ref<Role>(props.member.role);
watch(
  () => props.member.role,
  (role) => (chosen.value = role),
);

const busy = ref(false);
async function act<T>(change: () => Promise<T>, done: (answer: T) => void): Promise<void> {
  busy.value = true;
  try {
    done(await withRecent(change));
  } catch (e) {
    chosen.value = props.member.role;
    toasts.error(errorMessage(e));
  } finally {
    busy.value = false;
  }
}

const changeRole = (): Promise<void> =>
  act(
    () => setRole(props.member.id, chosen.value),
    (m) => emit("changed", m),
  );
const turn = (off: boolean): Promise<void> =>
  act(
    () => setDisabled(props.member.id, off),
    (m) => emit("changed", m),
  );
const lift = (): Promise<void> =>
  act(
    () => unlock(props.member.id),
    (m) => emit("changed", m),
  );
const giveTemporary = (): Promise<void> =>
  act(
    () => setTemporaryPassword(props.member.id),
    (given) => emit("given", given),
  );
const reset = (): Promise<void> =>
  act(
    () => sendReset(props.member.id),
    (sent) => {
      emit("changed", sent.member);
      toasts.success(t("team.resetSent", { email: sent.sent_to, length: lengthWords(`${sent.minutes}m`) }));
    },
  );
</script>

<template>
  <li class="list-group-item py-3">
    <div class="d-flex flex-wrap align-items-center gap-2 gap-md-3">
      <div class="d-flex align-items-start gap-2 flex-grow-1 min-w-0 bc-set-who">
        <StaffAvatar :name="member.name" :accent="me" />
        <div class="min-w-0">
          <div class="fw-semibold">
            {{ member.name }}
            <span v-if="me" class="small text-body-secondary fw-normal">{{ t("team.you") }}</span>
          </div>
          <div class="small text-body-secondary text-truncate">{{ member.email }}</div>
          <div class="small text-body-secondary">
            <i class="bi bi-key" aria-hidden="true"></i> {{ t("team.localAccount") }} ·
            <span class="text-nowrap">{{ standing }}</span>
          </div>
          <div v-if="locked || member.disabled" class="bc-chips mt-1">
            <BaseChip v-if="locked" tone="warning" icon="lock">{{
              t("team.lockedUntil", { time: timeOfDay(member.locked_until!) })
            }}</BaseChip>
            <BaseChip v-if="member.disabled" icon="slash-circle">{{ t("team.turnedOff") }}</BaseChip>
          </div>
          <div
            class="d-flex flex-wrap column-gap-3 row-gap-1 mt-1"
            role="group"
            :aria-label="t('team.forWhom', { name: first })"
          >
            <RouterLink v-if="me" :to="{ name: 'admin-profile' }" class="btn btn-link btn-sm p-0">{{
              t("team.actions.profile")
            }}</RouterLink>
            <template v-else>
              <button
                v-if="session.can('staff.reset_passwords') && member.email && !member.disabled"
                type="button"
                class="btn btn-link btn-sm p-0"
                :disabled="busy"
                @click="reset"
              >
                {{ t("team.actions.reset") }}
              </button>
              <button
                v-if="session.can('staff.reset_passwords')"
                type="button"
                class="btn btn-link btn-sm p-0"
                :disabled="busy"
                @click="giveTemporary"
              >
                {{ t("team.actions.temporary") }}
              </button>
              <button
                v-if="locked && session.can('settings.team')"
                type="button"
                class="btn btn-link btn-sm p-0"
                :disabled="busy"
                @click="lift"
              >
                {{ t("team.actions.unlock") }}
              </button>
              <template v-if="session.can('settings.team')">
                <button
                  v-if="member.disabled"
                  type="button"
                  class="btn btn-link btn-sm p-0"
                  :disabled="busy"
                  @click="turn(false)"
                >
                  {{ t("team.actions.turnOn") }}
                </button>
                <button
                  v-else
                  type="button"
                  class="btn btn-link btn-sm p-0 link-danger"
                  :disabled="busy"
                  @click="turn(true)"
                >
                  {{ t("team.actions.turnOff") }}
                </button>
              </template>
            </template>
          </div>
        </div>
      </div>
      <div class="bc-set-user">
        <!-- A non-breaking space, which Vue keeps: it drops an ordinary one at the end of an element. -->
        <span class="d-md-none small text-body-secondary">{{ t("team.username") }}&nbsp;</span>
        <span class="font-monospace">{{ member.username }}</span>
      </div>
      <div class="bc-set-role">
        <select
          v-model="chosen"
          class="form-select form-select-sm"
          :aria-label="t('team.roleFor', { name: member.name })"
          :disabled="me || busy || !session.can('settings.team')"
          @change="changeRole"
        >
          <option
            v-for="r in roles"
            :key="r"
            :value="r"
            :disabled="r === 'admin' && member.role !== 'admin' && !session.can('staff.make_admins')"
          >
            {{ t(`roles.${r}`) }}
          </option>
        </select>
      </div>
    </div>
  </li>
</template>
