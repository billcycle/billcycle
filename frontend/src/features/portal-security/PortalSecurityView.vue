<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  endOtherSessions,
  endSession,
  getSigningIn,
  removePassword,
  type PortalDevice,
  type SigningIn,
} from "@/features/portal-security/api";
import { usePortalLengths } from "@/composables/usePortalLengths";
import PortalDevices from "@/features/portal-security/components/PortalDevices.vue";
import PortalPasswordForm from "@/features/portal-security/components/PortalPasswordForm.vue";
import { useSecurityWords } from "@/features/portal-security/composables/useSecurityWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";

// How the customer's contact signs in, as the drawing's portal-security has it. How you sign in: the link emailed, which
// always works, and a password beside it, added with the form that ticks off its rules, changed with the same form, and
// taken away with Remove, the link working on. Where you're signed in: the devices, each signed out of with Sign out, or
// every one but this with Sign out everywhere else.
//
// Each change answers with the page as it then stands. One that fails is said in a notice, and the page is read again,
// as what it showed may be out of date: a device signed out of elsewhere, a password taken away in another tab.
//
// A device stays signed in "on a device you marked as your own", as the drawing says, for as long as Settings › Customer
// portal keeps one: marked with the sign-in page's "Keep me signed in on this device". Any other is signed in until its
// browser closes, which the line leaves unsaid, as the drawing does.
//
// Staff viewing the portal as the contact sees it find every control off, as the server would refuse the change; the
// devices are the contact's own, without staff's view among them.
//
// While Settings › Customer portal takes no passwords, the password's row says so, and that one chosen before is kept
// for when they are taken again, with nothing to add, change or remove (not drawn).
const { t } = useI18n();
const lengths = usePortalLengths();
const { moment } = useSecurityWords();
const toasts = usePageToasts();
const session = usePortalSessionStore();
const viewing = computed(() => session.me?.viewing != null);
const passwords = computed(() => useBusinessStore().portal.passwords);

const load = useLoad(() => getSigningIn());
onMounted(load.load);
const page = computed(() => load.data.value);

// setting is whether the password's form is open; busy, whether a change is being made.
const setting = ref(false);
const busy = ref(false);

const passwordLine = computed(() => {
  if (!passwords.value) {
    return page.value?.password ? t("portalSecurity.passwordOffKept") : t("portalSecurity.passwordOff");
  }
  if (!page.value?.password) {
    return t("portalSecurity.passwordNone");
  }
  return page.value.password_at
    ? t("portalSecurity.passwordSet", { when: moment(page.value.password_at) })
    : t("portalSecurity.passwordKept");
});

function saved(s: SigningIn): void {
  load.data.value = s;
  setting.value = false;
  toasts.success(t("portalSecurity.saved"));
}

async function change(make: () => Promise<SigningIn>, done = ""): Promise<void> {
  busy.value = true;
  try {
    load.data.value = await make();
    if (done) {
      toasts.success(done);
    }
  } catch (e) {
    toasts.error(errorMessage(e));
    await load.load();
  } finally {
    busy.value = false;
  }
}

const remove = () => change(removePassword, t("portalSecurity.removed"));
const end = (d: PortalDevice) => change(() => endSession(d.id));
const endOthers = () => change(endOtherSessions);
</script>

<template>
  <PageHead :title="t('portalSecurity.title')" :sub="t('portalSecurity.sub')" />
  <div v-if="load.error.value && !page" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <fieldset v-if="page" class="vstack gap-4" :disabled="viewing">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalSecurity.how") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <div class="d-flex align-items-start gap-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-envelope"></i></span>
          <div class="flex-grow-1 min-w-0 d-flex flex-wrap align-items-start justify-content-between gap-2">
            <div class="min-w-0">
              <div class="fw-semibold">{{ t("portalSecurity.link") }}</div>
              <div class="small text-body-secondary">
                {{ t("portalSecurity.linkSub", { email: page.email, length: lengths.linkFor.value }) }}
              </div>
            </div>
            <BaseChip tone="success">{{ t("portalSecurity.on") }}</BaseChip>
          </div>
        </div>
        <hr />
        <div class="d-flex align-items-start gap-3" data-testid="password">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-key"></i></span>
          <div class="flex-grow-1 min-w-0 d-flex flex-wrap align-items-start justify-content-between gap-2">
            <PortalPasswordForm
              v-if="setting && passwords"
              :email="page.email"
              :changing="page.password"
              @saved="saved"
              @cancel="setting = false"
            />
            <template v-else>
              <div class="min-w-0">
                <div class="fw-semibold">{{ t("portalSecurity.password") }}</div>
                <div class="small text-body-secondary">{{ passwordLine }}</div>
              </div>
              <template v-if="passwords">
                <div v-if="page.password" class="d-flex gap-2">
                  <button
                    type="button"
                    class="btn btn-outline-secondary btn-sm"
                    :disabled="busy"
                    @click="setting = true"
                  >
                    {{ t("portalSecurity.change") }}
                  </button>
                  <button type="button" class="btn btn-outline-secondary btn-sm" :disabled="busy" @click="remove">
                    {{ t("portalSecurity.remove") }}
                  </button>
                </div>
                <button
                  v-else
                  type="button"
                  class="btn btn-outline-secondary btn-sm"
                  :disabled="busy"
                  @click="setting = true"
                >
                  {{ t("portalSecurity.add") }}
                </button>
              </template>
            </template>
          </div>
        </div>
      </div>
    </div>
    <PortalDevices :sessions="page.sessions" :busy="busy" @end="end" @end-others="endOthers" />
  </fieldset>
</template>
