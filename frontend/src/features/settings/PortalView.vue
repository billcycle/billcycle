<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, type WritableComputedRef } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import NoticeBand from "@/components/NoticeBand.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { getPortalFacts, type Revoked, type Setting, type Value } from "@/features/settings/api";
import RevokeLinksModal from "@/features/settings/components/RevokeLinksModal.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, shortDay } from "@/utils/dates";
import { todayIn } from "@/utils/zones";

// Settings › Customer portal: what customers can do for themselves, signed in to the portal, how they sign in, how long
// the links in emails last and what they may do, and a notice for them. Admins and Billing change it (settings.billing,
// whose words name the portal); the other roles that may see settings see it.
//
// Each switch of what customers can do is a setting of its own, on at first start; staff can always do each for them,
// as the section says. Whoever is told of a cancellation is one row with the switch that lets customers cancel, as
// drawn: the address is blank until somebody types one, which is the billing email under General, shown where it would
// be typed.
//
// The three lengths are offered as the server offers them, in words ("15 minutes", "1 year"), and ask for the password
// again before they are saved, either way, as the server has it.
//
// The notice's first and last day are days on the calendar, where the business is: blank shows it now, and until it is
// taken down. While it has words, the band under them shows it as customers will see it, as drawn. Saving a notice
// says, beside the count of changes, when customers will see it.
//
// Beside the settings, the page says what customers have done, read apart from them (getPortalFacts): how far into the
// portal the customers on the lists have come, counted per customer from its people, and the subscription a customer
// cancelled last, under the switch that lets them. Whoever may read the settings may read the customers too, so each
// is a link.
//
// Revoke every link is no setting: it stops every link sent so far at once, in a window that asks why
// (RevokeLinksModal), and its row says when it was last done, and by whom. It asks for the password, as the lengths
// do, and is for those who may change the section.
//
// The bar counts rows, as the person changed them: the cancel switch and the address staff are told at are one change,
// and so are the notice's two days.
const CANCEL = ["cancel", "tell_staff_at"];
const SHOW = ["notice_from", "notice_until"];
// The settings with a row here; a refusal that names another, or none, is said above the bar.
const ROWS = [
  "pay",
  "approve",
  "save_methods",
  "autopay",
  "company_details",
  "people",
  ...CANCEL,
  "invite",
  "link_for",
  "passwords",
  "stay_for",
  "links_for",
  "approve_from_link",
  "pay_from_link",
  "notice",
  ...SHOW,
];

const { t } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const lengthWords = useLengthWords();
const form = useSettingsForm("portal");
const { values, settings, refused } = form;
const ids = {
  pay: useId(),
  approve: useId(),
  saveMethods: useId(),
  autopay: useId(),
  company: useId(),
  people: useId(),
  cancel: useId(),
  tellStaffAt: useId(),
  invite: useId(),
  passwords: useId(),
  approveFromLink: useId(),
  payFromLink: useId(),
  from: useId(),
  until: useId(),
};
const facts = useLoad(() => getPortalFacts());
onMounted(() => {
  void form.load();
  void facts.load();
});
const lastCancelled = computed(() => facts.data.value?.last_cancelled ?? null);

const revoking = ref(false);
// The customers the window says every link stops for: those on the lists, as counted under Who has signed in.
const customerCount = computed(() => {
  const c = facts.data.value?.customers;
  return c ? c.signed_in + c.invited + c.never : 0;
});
// When every link was last revoked: here, since the page was opened, or as the page's facts have it. Until they are
// read, that it was never done is not known, and not said.
const revokedHere = ref<Revoked | null>(null);
const lastRevoked = computed(() => revokedHere.value ?? facts.data.value?.last_revoked ?? null);
function revoked(r: Revoked): void {
  revokedHere.value = r;
  toasts.success(t("portalSettings.revoked", { n: r.links + r.sign_in_links }, r.links + r.sign_in_links));
}

const canChange = computed(() => session.can("settings.billing"));

// switchOf is a switch's setting as its checkbox holds it.
function switchOf(name: string): WritableComputedRef<boolean> {
  return computed({
    get: () => values[name] === true,
    set: (on: boolean) => (values[name] = on),
  });
}
// textOf is a setting of text as its box or select holds it.
function textOf(name: string): WritableComputedRef<string> {
  return computed({
    get: () => String(values[name] ?? ""),
    set: (v: string) => (values[name] = v),
  });
}
const pay = switchOf("pay");
const approve = switchOf("approve");
const saveMethods = switchOf("save_methods");
const autopay = switchOf("autopay");
const company = switchOf("company_details");
const people = switchOf("people");
const cancel = switchOf("cancel");
const tellStaffAt = textOf("tell_staff_at");
const invite = switchOf("invite");
const linkFor = textOf("link_for");
const passwords = switchOf("passwords");
const stayFor = textOf("stay_for");
const linksFor = textOf("links_for");
const approveFromLink = switchOf("approve_from_link");
const payFromLink = switchOf("pay_from_link");
const notice = textOf("notice");
const from = textOf("notice_from");
const until = textOf("notice_until");
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];

// The address staff are told at, blank for the billing email under General.
const billingEmail = computed(() => String(form.other("general", "billing_email")?.value ?? ""));

const onOff = (v: Value | null | undefined): string => (v === true ? t("portalSettings.on") : t("portalSettings.off"));
function cancelSaid(on: Value | null | undefined, address: Value | null | undefined): string {
  const said = onOff(on);
  return address ? t("portalSettings.toldAt", { on: said, address: String(address) }) : said;
}
const lengthSaid = (v: Value | null | undefined): string => lengthWords(String(v ?? ""));
function shownSaid(first: Value | null | undefined, last: Value | null | undefined): string {
  return t("portalSettings.shown", {
    from: first ? t("portalSettings.shownFrom", { day: calendarDay(String(first)) }) : t("portalSettings.shownNow"),
    until: last ? calendarDay(String(last)) : t("portalSettings.takenDown"),
  });
}

// rowOf is what a row shows of its settings: where their values came from, whether one is changed and not saved, and
// what the server refused in them. A row of more than one setting is changed when any is, and set by whoever last
// changed one of them; said puts the row's settings in words, as saved and, unless byDefault says otherwise, as by
// default.
function rowOf(
  names: string[],
  said: (value: (name: string) => Value | null | undefined) => string,
  byDefault: string | null = null,
) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const first = settings.value[names[0] ?? ""];
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: first ? { ...first, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: names.some((n) => form.isDirty(n)),
    was: said((n) => settings.value[n]?.value),
    byDefault: byDefault ?? said((n) => settings.value[n]?.default),
    error: names.includes(refused.setting) ? refused.message : "",
  };
}
const switchRow = (name: string) => computed(() => rowOf([name], (v) => onOff(v(name))));
const lengthRow = (name: string) => computed(() => rowOf([name], (v) => lengthSaid(v(name))));
const payRow = switchRow("pay");
const approveRow = switchRow("approve");
const saveMethodsRow = switchRow("save_methods");
const autopayRow = switchRow("autopay");
const companyRow = switchRow("company_details");
const peopleRow = switchRow("people");
const cancelRow = computed(() => rowOf(CANCEL, (v) => cancelSaid(v("cancel"), v("tell_staff_at"))));
const inviteRow = switchRow("invite");
const linkForRow = lengthRow("link_for");
const passwordsRow = switchRow("passwords");
const stayForRow = lengthRow("stay_for");
const linksForRow = lengthRow("links_for");
const approveFromLinkRow = switchRow("approve_from_link");
const payFromLinkRow = switchRow("pay_from_link");
// The notice is said as it was saved, or as none; and by default, none.
const noticeRow = computed(() =>
  rowOf(["notice"], (v) => String(v("notice") ?? "") || t("portalSettings.noticeWas"), t("portalSettings.noticeNone")),
);
const showRow = computed(() => rowOf(SHOW, (v) => shownSaid(v("notice_from"), v("notice_until"))));
const resetAll = (names: string[]): void => names.forEach((n) => form.reset(n));

// What saving the notice does, beside the count of changes: when customers will see it, where the business is, or
// that it is taken down. Changes to anything else need no word.
const today = computed(() => todayIn(String(form.other("general", "time_zone")?.value ?? "UTC")));
const why = computed(() => {
  if (![...SHOW, "notice"].some((n) => form.isDirty(n))) {
    return "";
  }
  if (!notice.value.trim()) {
    return settings.value.notice?.value ? t("portalSettings.takenDownAtOnce") : "";
  }
  return from.value > today.value
    ? t("portalSettings.shownOn", { day: calendarDay(from.value) })
    : t("portalSettings.shownAtOnce");
});

const changes = computed(
  () => new Set(form.dirty.value.map((n) => (CANCEL.includes(n) ? "cancel" : SHOW.includes(n) ? "show" : n))).size,
);
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0) {
    return;
  }
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.portal')" :sub="t('portalSettings.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('portalSettings.can')" :sub="t('portalSettings.canSub')">
          <SettingRow v-bind="payRow" :title="t('portalSettings.pay')" @reset="form.reset('pay')">
            <template #help>
              <I18nT keypath="portalSettings.payHelp" scope="global">
                <template #payments>
                  <RouterLink :to="{ name: 'admin-settings-payments' }">{{ t("portalSettings.payments") }}</RouterLink>
                </template>
              </I18nT>
            </template>
            <template #default="c">
              <div class="form-check form-switch">
                <input
                  :id="ids.pay"
                  v-model="pay"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.pay">{{ t("portalSettings.paySwitch") }}</label>
              </div>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="approveRow"
            :title="t('portalSettings.approve')"
            :help="t('portalSettings.approveHelp')"
            @reset="form.reset('approve')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.approve"
                v-model="approve"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.approve">{{ t("portalSettings.approveSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="saveMethodsRow"
            :title="t('portalSettings.saveMethods')"
            :help="t('portalSettings.saveMethodsHelp')"
            @reset="form.reset('save_methods')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.saveMethods"
                v-model="saveMethods"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.saveMethods">{{ t("portalSettings.saveMethodsSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow v-bind="autopayRow" :title="t('portalSettings.autopay')" @reset="form.reset('autopay')">
            <template #help>
              <I18nT keypath="portalSettings.autopayHelp" scope="global">
                <template #autopay>
                  <RouterLink :to="{ name: 'admin-settings-autopay' }">{{
                    t("portalSettings.autopayLink")
                  }}</RouterLink>
                </template>
              </I18nT>
            </template>
            <template #default="c">
              <div class="form-check form-switch">
                <input
                  :id="ids.autopay"
                  v-model="autopay"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="c.describedby"
                />
                <label class="form-check-label" :for="ids.autopay">{{ t("portalSettings.autopaySwitch") }}</label>
              </div>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="companyRow"
            :title="t('portalSettings.company')"
            :help="t('portalSettings.companyHelp')"
            @reset="form.reset('company_details')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.company"
                v-model="company"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.company">{{ t("portalSettings.companySwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="peopleRow"
            :title="t('portalSettings.people')"
            :help="t('portalSettings.peopleHelp')"
            @reset="form.reset('people')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.people"
                v-model="people"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.people">{{ t("portalSettings.peopleSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="cancelRow"
            :title="t('portalSettings.cancel')"
            :help="t('portalSettings.cancelHelp')"
            @reset="resetAll(CANCEL)"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.cancel"
                v-model="cancel"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.cancel">{{ t("portalSettings.cancelSwitch") }}</label>
            </div>
            <div class="mt-2 bc-portal-field">
              <div class="mb-2">
                <label class="form-label" :for="ids.tellStaffAt">{{ t("portalSettings.tellStaffAt") }}</label>
                <input
                  :id="ids.tellStaffAt"
                  v-model="tellStaffAt"
                  class="form-control"
                  :class="{ 'is-invalid': refused.setting === 'tell_staff_at' }"
                  type="email"
                  autocomplete="off"
                  :placeholder="billingEmail"
                  :aria-describedby="c.describedby"
                />
              </div>
            </div>
            <div v-if="lastCancelled" class="small text-body-secondary" data-test="last-cancelled">
              <I18nT
                :keypath="lastCancelled.ended ? 'portalSettings.lastCancelledEnded' : 'portalSettings.lastCancelled'"
                scope="global"
              >
                <template #customer>
                  <RouterLink
                    :to="{ name: 'admin-customer', params: { slug: lastCancelled.customer.slug } }"
                    class="fw-semibold link-body-emphasis"
                    >{{ lastCancelled.customer.name }}</RouterLink
                  >
                </template>
                <template #day>{{ shortDay(lastCancelled.at) }}</template>
                <template #ends>{{ calendarDay(lastCancelled.ends_on) }}</template>
              </I18nT>
              ·
              <RouterLink :to="{ name: 'admin-subscription', params: { id: lastCancelled.id } }">{{
                t("portalSettings.seeIt")
              }}</RouterLink>
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('portalSettings.signIn')">
          <SettingRow :title="t('portalSettings.whoSignedIn')" data-test="who-signed-in">
            <div v-if="facts.error.value" class="text-danger">{{ facts.error.value }}</div>
            <template v-else-if="facts.data.value">
              <div>
                <I18nT keypath="portalSettings.signedIn" :plural="facts.data.value.customers.signed_in" scope="global">
                  <template #n>
                    <b>{{ facts.data.value.customers.signed_in }}</b>
                  </template>
                </I18nT>
                ·
                <I18nT keypath="portalSettings.invitedCount" scope="global">
                  <template #n>
                    <b>{{ facts.data.value.customers.invited }}</b>
                  </template>
                </I18nT>
                ·
                <I18nT keypath="portalSettings.neverCount" scope="global">
                  <template #n>
                    <b>{{ facts.data.value.customers.never }}</b>
                  </template>
                </I18nT>
              </div>
              <div class="small mt-1">
                <RouterLink :to="{ name: 'admin-customers' }">{{ t("portalSettings.seeCustomers") }}</RouterLink>
              </div>
            </template>
            <template #source>
              <span>{{ t("portalSettings.countedFrom") }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="inviteRow"
            :title="t('portalSettings.invite')"
            :help="t('portalSettings.inviteHelp')"
            @reset="form.reset('invite')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.invite"
                v-model="invite"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.invite">{{ t("portalSettings.inviteSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="linkForRow"
            :title="t('portalSettings.linkFor')"
            :help="t('portalSettings.linkForHelp')"
            :recent="settings.link_for?.recent"
            @reset="form.reset('link_for')"
          >
            <div class="bc-portal-select">
              <select
                v-model="linkFor"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('portalSettings.linkFor')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('link_for')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="passwordsRow"
            :title="t('portalSettings.passwords')"
            :help="t('portalSettings.passwordsHelp')"
            @reset="form.reset('passwords')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.passwords"
                v-model="passwords"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.passwords">{{ t("portalSettings.passwordsSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="stayForRow"
            :title="t('portalSettings.stayFor')"
            :help="t('portalSettings.stayForHelp')"
            :recent="settings.stay_for?.recent"
            @reset="form.reset('stay_for')"
          >
            <div class="bc-portal-select">
              <select
                v-model="stayFor"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('portalSettings.stayFor')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('stay_for')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('portalSettings.links')" :sub="t('portalSettings.linksSub')">
          <SettingRow
            v-slot="c"
            v-bind="linksForRow"
            :title="t('portalSettings.linksFor')"
            :help="t('portalSettings.linksForHelp')"
            :recent="settings.links_for?.recent"
            @reset="form.reset('links_for')"
          >
            <div class="bc-portal-select">
              <select
                v-model="linksFor"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('portalSettings.linksFor')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('links_for')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="approveFromLinkRow"
            :title="t('portalSettings.approveFromLink')"
            :help="t('portalSettings.approveFromLinkHelp')"
            @reset="form.reset('approve_from_link')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.approveFromLink"
                v-model="approveFromLink"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.approveFromLink">{{
                t("portalSettings.approveFromLinkSwitch")
              }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="payFromLinkRow"
            :title="t('portalSettings.payFromLink')"
            :help="t('portalSettings.payFromLinkHelp')"
            @reset="form.reset('pay_from_link')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.payFromLink"
                v-model="payFromLink"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.payFromLink">{{ t("portalSettings.payFromLinkSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow :title="t('portalSettings.revoke')" :help="t('portalSettings.revokeHelp')" recent>
            <button
              type="button"
              class="btn btn-outline-danger d-inline-flex align-items-center gap-2"
              data-test="revoke"
              @click="revoking = true"
            >
              <i class="bi bi-link-45deg" aria-hidden="true"></i>{{ t("portalSettings.revoke") }}
            </button>
            <template #source>
              <span v-if="lastRevoked">{{
                t("portalSettings.lastDone", { day: shortDay(lastRevoked.at), who: lastRevoked.by })
              }}</span>
              <span v-else-if="facts.data.value">{{ t("portalSettings.lastDoneNever") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('portalSettings.notices')" :sub="t('portalSettings.noticesSub')">
          <SettingRow
            v-slot="c"
            v-bind="noticeRow"
            :title="t('portalSettings.notice')"
            resettable
            @reset="form.reset('notice')"
          >
            <textarea
              v-model="notice"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              rows="3"
              maxlength="300"
              :placeholder="t('portalSettings.noNotice')"
              :aria-label="t('portalSettings.notice')"
              :aria-describedby="c.describedby"
            ></textarea>
          </SettingRow>
          <SettingRow v-slot="c" v-bind="showRow" :title="t('portalSettings.show')" resettable @reset="resetAll(SHOW)">
            <div class="row g-2">
              <div class="col-6">
                <label class="form-label" :for="ids.from">{{ t("portalSettings.from") }}</label>
                <input
                  :id="ids.from"
                  v-model="from"
                  class="form-control"
                  :class="{ 'is-invalid': refused.setting === 'notice_from' }"
                  type="date"
                  :aria-describedby="c.describedby"
                />
              </div>
              <div class="col-6">
                <label class="form-label" :for="ids.until">{{ t("portalSettings.until") }}</label>
                <input
                  :id="ids.until"
                  v-model="until"
                  class="form-control"
                  :class="{ 'is-invalid': refused.setting === 'notice_until' }"
                  type="date"
                  :aria-describedby="c.describedby"
                />
              </div>
            </div>
          </SettingRow>
          <div v-if="notice.trim()" class="bc-set-pad pb-3" data-test="notice-preview">
            <div class="small text-body-secondary mb-2">{{ t("portalSettings.asSeen") }}</div>
            <div class="border rounded-3 overflow-hidden"><NoticeBand :text="notice.trim()" preview /></div>
          </div>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="changes"
            :why="why"
            :busy="form.busy.value"
            :read-only="!canChange"
            @discard="form.discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
    <RevokeLinksModal v-model:open="revoking" :customers="customerCount" @revoked="revoked" />
  </SettingsPage>
</template>

<style scoped>
.bc-portal-select {
  max-width: 14rem;
}
.bc-portal-field {
  max-width: 20rem;
}
</style>
