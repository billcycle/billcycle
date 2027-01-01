<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, watch, type WritableComputedRef } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import type { Setting, SignInFacts, Value } from "@/features/settings/api";
import DirectoryTest, { type TestRefusal } from "@/features/settings/components/DirectoryTest.vue";
import SecretField from "@/features/settings/components/SecretField.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { groupName, useDirectoryWords } from "@/features/settings/composables/useDirectoryWords";
import type { SettingsForm } from "@/features/settings/composables/useSettingsForm";
import { roles, type Role } from "@/stores/adminSession";
import { shortDay } from "@/utils/dates";
import { inRow } from "@/utils/lists";

// Settings › Staff sign-in's Directory section: Active Directory, or another LDAP directory, that staff sign in with,
// their directory groups giving their role. Turned off it is one row, the switch; turned on, its settings follow, as
// drawn: the servers, the certificate of an authority of the business's own, the bind account that looks people up,
// where they are looked for, and the groups that give each role. Every setting asks for the password typed lately,
// which the section says once, beside its title.
//
// The servers are one setting of a line for each, a server and a backup, typed in a box each. The groups are one
// setting of a "role: DN" line for each, edited as a table: a group's name is its DN's first value, and a group added
// here is typed as its DN. A refusal that names a line of either is shown at its box, or its group.
//
// The certificate is the authority's, in PEM, chosen as a file and read here, in the browser; the bind password is a
// secret, sealed on the server once saved, as the mail server's is. Once saved the certificate goes by whom it is for
// and when it stops working, and each group by who signed in with the role it gives, which the page reads apart
// (facts), as its Two-step section says from them how many have set two-step sign-in up.
//
// Test with my account, at the foot, tries the settings as typed. What a server answered it is said at the setting it
// points to, and holds the page's Save (blocked) while the settings stay as tested.
const props = defineProps<{ form: SettingsForm; facts: SignInFacts | null }>();
const blocked = defineModel<boolean>("blocked", { default: false });
const { t } = useI18n();
const { values, settings, refused } = props.form;
const ids = { use: useId(), certificate: useId() };
const DIRECTORY = [
  "directory",
  "directory_servers",
  "directory_ca",
  "bind_dn",
  "bind_password",
  "base_dn",
  "user_filter",
  "directory_groups",
];

const text = (name: string): string => String(values[name] ?? "");
const linesOf = (v: Value | null | undefined): string[] =>
  String(v ?? "")
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");

const on = computed({
  get: () => values.directory === true,
  set: (v: boolean) => (values.directory = v),
});

// The last Test, by the settings it tried: what it refused in them stands while they are what is typed.
const typed = computed(() => JSON.stringify(DIRECTORY.map((n) => values[n] ?? null)));
const lastTest = ref<{ typed: string; refusal: TestRefusal | null } | null>(null);
const testRefused = computed(() => (lastTest.value?.typed === typed.value ? lastTest.value.refusal : null));
const tested = (refusal: TestRefusal | null, at: string): void => {
  lastTest.value = { typed: at, refusal };
};
watch(
  () => on.value && !!testRefused.value?.blocks,
  (b) => (blocked.value = b),
  { immediate: true },
);
// errorAt is what to say under a setting: what the server refused in it at the last save, or in the last Test.
function errorAt(names: string[]): string {
  if (names.includes(refused.setting)) {
    return refused.message;
  }
  const r = testRefused.value;
  return r && names.includes(r.setting) ? r.message : "";
}
const refusedAt = (name: string): boolean => refused.setting === name || testRefused.value?.setting === name;

// rowOf is what a row shows of its settings, as the page's rows do: where their values came from, whether one is
// changed and not saved, and what the server refused in them.
type Get = (name: string) => Value | null | undefined;
function rowOf(names: string[], said: (v: Get) => string) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const first = settings.value[names[0] ?? ""];
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: first ? { ...first, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: names.some((n) => props.form.isDirty(n)),
    was: said((n) => settings.value[n]?.value),
    byDefault: said((n) => settings.value[n]?.default),
    error: errorAt(names),
  };
}
const orNone = (v: Value | null | undefined): string => String(v ?? "").trim() || t("signinSettings.directory.none");

// The servers: a box for the server, and one for a backup once there is one or it is asked for. Each box holds what
// is typed; the setting is the boxes that hold something, a line each.
const boxes = ref<string[]>(["", ""]);
const backupShown = ref(false);
const typedServers = (): string =>
  boxes.value
    .map((b) => b.trim())
    .filter((b) => b !== "")
    .join("\n");
watch(
  () => values.directory_servers,
  (v) => {
    if (typedServers() !== linesOf(v).join("\n")) {
      const [server = "", backup = ""] = linesOf(v);
      boxes.value = [server, backup];
      backupShown.value = backup !== "";
    }
  },
  { immediate: true },
);
function serverBox(i: number): WritableComputedRef<string> {
  return computed({
    get: () => boxes.value[i] ?? "",
    set: (s: string) => {
      boxes.value = boxes.value.map((b, at) => (at === i ? s : b));
      values.directory_servers = typedServers();
    },
  });
}
const server = serverBox(0);
const backup = serverBox(1);
const backupField = ref<HTMLInputElement | null>(null);
async function addBackup(): Promise<void> {
  backupShown.value = true;
  await nextTick();
  backupField.value?.focus();
}
// serverRefused says whether the server, or the last Test, refused the box at i: the line it named, counted among the
// boxes that hold something, or the first box for the servers as a whole.
function serverRefused(i: number): boolean {
  const r = refused.setting === "directory_servers" ? refused : testRefused.value;
  if (r?.setting !== "directory_servers") {
    return false;
  }
  const held = boxes.value.flatMap((b, at) => (b.trim() !== "" ? [at] : []));
  return r.line > 0 ? held[r.line - 1] === i : i === 0;
}
const { serversSaid } = useDirectoryWords();

// The certificate: chosen as a file, read here, and sent as its text. Until it is saved it goes by the file's name.
const chosenFile = ref("");
const certificateField = ref<HTMLInputElement | null>(null);
async function readCertificate(e: Event): Promise<void> {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (file) {
    values.directory_ca = await file.text();
    chosenFile.value = file.name;
  }
}
const hasCertificate = computed(() => text("directory_ca").trim() !== "");
const certificateName = computed(() => {
  if (!hasCertificate.value) {
    return t("signinSettings.directory.publicOnly");
  }
  if (props.form.isDirty("directory_ca")) {
    return chosenFile.value || t("signinSettings.directory.ownCertificate");
  }
  return savedCertificate.value || t("signinSettings.directory.ownCertificate");
});
// The saved certificate by whom it is for and when it stops working; a bundle by its first, and the soonest to stop.
const savedCertificate = computed(() => {
  const [first, ...others] = props.facts?.certificates ?? [];
  if (!first) {
    return "";
  }
  const date = shortDay([first, ...others].map((c) => c.expires_at).sort()[0] ?? first.expires_at);
  return others.length
    ? t("signinSettings.directory.certificatesSaid", { subject: first.subject, n: others.length, date })
    : t("signinSettings.directory.certificateSaid", { subject: first.subject, date });
});
const certificateSaid = (v: Value | null | undefined): string =>
  String(v ?? "").trim()
    ? t("signinSettings.directory.ownCertificateWas")
    : t("signinSettings.directory.publicAuthorities");

// The bind password: null while the sealed one is kept, the text typed otherwise.
const bindPassword = computed({
  get: () => (typeof values.bind_password === "string" ? values.bind_password : null),
  set: (typed: string | null) => (values.bind_password = typed),
});
// The bind password goes only to the servers, the certificate and the bind account it was typed for: changing one of
// them while the directory is on asks for it again, which the row says before the server does.
const passwordAgain = computed(
  () =>
    on.value &&
    bindPassword.value === null &&
    ["directory_servers", "directory_ca", "bind_dn"].some((n) => props.form.isDirty(n)),
);
// Under the sealed one, who saved it and when, as under any secret kept sealed, until it is to be typed again.
const sealedSaid = computed(() => {
  const s = settings.value.bind_password;
  if (!s?.set || bindPassword.value !== null || passwordAgain.value) {
    return "";
  }
  return s.changed
    ? t("signinSettings.directory.sealedBy", { who: s.changed.by, when: shortDay(s.changed.at) })
    : t("signinSettings.directory.sealed");
});
const bindDN = computed({
  get: () => text("bind_dn"),
  set: (v: string) => (values.bind_dn = v),
});
const baseDN = computed({
  get: () => text("base_dn"),
  set: (v: string) => (values.base_dn = v),
});
const userFilter = computed({
  get: () => text("user_filter"),
  set: (v: string) => (values.user_filter = v),
});

// The groups, a row each, kept in step with the setting: a row is changed here and written to it at once, and the
// setting changed otherwise (read, discarded, saved) fills the rows afresh. A row added here is typed as its DN, and
// counts once it holds one.
interface GroupRow {
  key: number;
  role: string;
  dn: string;
  typed: boolean;
}
let keys = 0;
const groupRows = ref<GroupRow[]>([]);
function readGroups(v: Value | null | undefined): GroupRow[] {
  return linesOf(v).map((line) => {
    const colon = line.indexOf(":");
    const role = colon < 0 ? "" : line.slice(0, colon).trim().toLowerCase();
    return { key: keys++, role, dn: colon < 0 ? line : line.slice(colon + 1).trim(), typed: false };
  });
}
const groupLine = (r: GroupRow): string => (r.role ? `${r.role}: ${r.dn.trim()}` : r.dn.trim());
const counted = (rows: GroupRow[]): GroupRow[] => rows.filter((r) => r.dn.trim() !== "");
const groupsText = (rows: GroupRow[]): string => counted(rows).map(groupLine).join("\n");
watch(
  () => values.directory_groups,
  (v) => {
    if (groupsText(groupRows.value) !== groupsText(readGroups(v))) {
      groupRows.value = readGroups(v);
    }
  },
  { immediate: true },
);
function changeGroups(change: (rows: GroupRow[]) => GroupRow[]): void {
  groupRows.value = change(groupRows.value);
  values.directory_groups = groupsText(groupRows.value);
}
const setRole = (key: number, role: string): void =>
  changeGroups((rows) => rows.map((r) => (r.key === key ? { ...r, role } : r)));
const setDN = (key: number, dn: string): void =>
  changeGroups((rows) => rows.map((r) => (r.key === key ? { ...r, dn } : r)));
const removeGroup = (key: number): void => changeGroups((rows) => rows.filter((r) => r.key !== key));
const groupsTable = ref<HTMLElement | null>(null);
async function addGroup(): Promise<void> {
  const key = keys++;
  changeGroups((rows) => [...rows, { key, role: "viewer", dn: "", typed: true }]);
  await nextTick();
  groupsTable.value?.querySelector<HTMLInputElement>(`input[data-group="${key}"]`)?.focus();
}
const isRole = (role: string): boolean => roles.includes(role as Role);
// signedIn are those who signed in with the role a group gives, by name.
const signedIn = (r: GroupRow): string => inRow(props.facts?.signed_in[r.dn.trim()] ?? []);
// groupRefused says whether the server refused a row: the line it named, counted among the rows that hold a DN.
function groupRefused(row: GroupRow): boolean {
  return refused.setting === "directory_groups" && counted(groupRows.value)[refused.line - 1]?.key === row.key;
}
const groupsSaid = (v: Value | null | undefined): string => {
  const n = linesOf(v).length;
  return n === 0 ? t("signinSettings.directory.noGroups") : t("signinSettings.directory.groupsSaid", { n }, n);
};
// Whoever can change the members of a group that makes Admins decides who is an Admin, which the section says.
const adminGroups = computed(() =>
  counted(groupRows.value)
    .filter((r) => r.role === "admin")
    .map((r) => groupName(r.dn)),
);
const adminsSaid = computed(() => {
  const names = adminGroups.value;
  const listed =
    names.length < 2
      ? (names[0] ?? "")
      : t("signinSettings.directory.and", { a: inRow(names.slice(0, -1)), b: names[names.length - 1] });
  return t("signinSettings.directory.adminsWarning", { groups: listed }, names.length);
});

const useRow = computed(() =>
  rowOf(["directory"], (v) => (v("directory") === true ? t("signinSettings.on") : t("signinSettings.off"))),
);
const serversRow = computed(() => rowOf(["directory_servers"], (v) => serversSaid(linesOf(v("directory_servers")))));
const certificateRow = computed(() => rowOf(["directory_ca"], (v) => certificateSaid(v("directory_ca"))));
// Bind account's source line says what the account was, or, while its password alone is changed, what the password was.
const bindRow = computed(() =>
  rowOf(["bind_dn", "bind_password"], (v) => {
    if (!props.form.isDirty("bind_password") || props.form.isDirty("bind_dn")) {
      return orNone(v("bind_dn"));
    }
    return settings.value.bind_password?.set
      ? t("signinSettings.directory.sealedPassword")
      : t("signinSettings.directory.none");
  }),
);
const whereRow = computed(() => rowOf(["base_dn", "user_filter"], (v) => orNone(v("base_dn"))));
const groupsRow = computed(() => rowOf(["directory_groups"], (v) => groupsSaid(v("directory_groups"))));
const resetAll = (names: string[]): void => names.forEach((n) => props.form.reset(n));
// Bind account's Reset takes its password away with it, as leaving the password's field empty does: a sealed one is
// kept until the change is saved, and Keep the saved one puts it back.
function resetBind(): void {
  props.form.reset("bind_dn");
  values.bind_password = "";
}
const cleared = computed(() => props.form.cleared.value.includes("bind_password"));
</script>

<template>
  <SettingsSection
    :title="t('signinSettings.directory.title')"
    :sub="on ? t('signinSettings.directory.sub') : ''"
    recent
  >
    <div v-if="cleared" class="bc-set-pad pt-3">
      <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="status">
        <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("signinSettings.directory.cleared") }}</div>
      </div>
    </div>
    <SettingRow
      v-slot="c"
      v-bind="useRow"
      :title="t('signinSettings.directory.use')"
      :help="on ? '' : t('signinSettings.directory.useHelp')"
      @reset="props.form.reset('directory')"
    >
      <div class="form-check form-switch">
        <input
          :id="ids.use"
          v-model="on"
          class="form-check-input"
          type="checkbox"
          role="switch"
          :aria-describedby="c.describedby"
        />
        <label class="form-check-label" :for="ids.use">{{ t("signinSettings.directory.useSwitch") }}</label>
      </div>
    </SettingRow>
    <template v-if="on">
      <SettingRow
        v-slot="c"
        v-bind="serversRow"
        :title="t('signinSettings.directory.servers')"
        :help="t('signinSettings.directory.serversHelp')"
        resettable
        @reset="props.form.reset('directory_servers')"
      >
        <div class="d-grid gap-2">
          <input
            v-model="server"
            class="form-control font-monospace"
            :class="{ 'is-invalid': serverRefused(0) }"
            :placeholder="t('signinSettings.directory.serverPlaceholder')"
            :aria-label="t('signinSettings.directory.server')"
            :aria-describedby="c.describedby"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
          />
          <input
            v-if="backupShown"
            ref="backupField"
            v-model="backup"
            class="form-control font-monospace"
            :class="{ 'is-invalid': serverRefused(1) }"
            :aria-label="t('signinSettings.directory.backup')"
            :aria-describedby="c.describedby"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
          />
          <button
            v-else
            type="button"
            class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
            @click="addBackup"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("signinSettings.directory.addBackup") }}
          </button>
        </div>
      </SettingRow>
      <SettingRow
        v-slot="c"
        v-bind="certificateRow"
        :title="t('signinSettings.directory.certificate')"
        :help="t('signinSettings.directory.certificateHelp')"
        resettable
        @reset="props.form.reset('directory_ca')"
      >
        <div class="d-flex align-items-center gap-2 flex-wrap">
          <i class="bi bi-file-earmark-text text-body-secondary" aria-hidden="true"></i>
          <span
            class="small"
            :class="{ 'font-monospace': hasCertificate, 'text-danger': c.invalid || refusedAt('directory_ca') }"
            >{{ certificateName }}</span
          >
          <input
            :id="ids.certificate"
            ref="certificateField"
            type="file"
            class="visually-hidden"
            accept=".pem,.crt,.cer,application/x-pem-file"
            :aria-label="t('signinSettings.directory.chooseCertificate')"
            :aria-describedby="c.describedby"
            @change="readCertificate"
          />
          <button type="button" class="btn btn-outline-secondary btn-sm" @click="certificateField?.click()">
            {{ hasCertificate ? t("signinSettings.directory.replace") : t("signinSettings.directory.addCertificate") }}
          </button>
        </div>
      </SettingRow>
      <SettingRow
        v-bind="bindRow"
        :title="t('signinSettings.directory.bind')"
        :help="t('signinSettings.directory.bindHelp')"
        resettable
        @reset="resetBind"
      >
        <template #default="c">
          <div class="d-grid gap-2">
            <textarea
              v-model="bindDN"
              class="form-control font-monospace"
              :class="{ 'is-invalid': refusedAt('bind_dn') }"
              rows="2"
              :placeholder="t('signinSettings.directory.bindDNPlaceholder')"
              :aria-label="t('signinSettings.directory.bindDN')"
              :aria-describedby="c.describedby"
              autocapitalize="none"
              spellcheck="false"
            ></textarea>
            <SecretField
              v-model="bindPassword"
              :set="!!settings.bind_password?.set"
              :placeholder="t('signinSettings.directory.bindPassword')"
              :invalid="refusedAt('bind_password') || passwordAgain"
              :describedby="c.describedby"
            />
            <div v-if="sealedSaid" class="src">
              <span>{{ sealedSaid }}</span>
            </div>
          </div>
        </template>
        <template v-if="passwordAgain" #source>
          <span class="text-primary fw-semibold">{{ t("settings.source.notSaved") }}</span>
          <span>{{ t("signinSettings.directory.passwordAgain") }}</span>
        </template>
      </SettingRow>
      <SettingRow
        v-slot="c"
        v-bind="whereRow"
        :title="t('signinSettings.directory.where')"
        :help="t('signinSettings.directory.whereHelp')"
        resettable
        @reset="resetAll(['base_dn', 'user_filter'])"
      >
        <div class="d-grid gap-2">
          <input
            v-model="baseDN"
            class="form-control font-monospace"
            :class="{ 'is-invalid': refusedAt('base_dn') }"
            :placeholder="t('signinSettings.directory.baseDNPlaceholder')"
            :aria-label="t('signinSettings.directory.baseDN')"
            :aria-describedby="c.describedby"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
          />
          <textarea
            v-model="userFilter"
            class="form-control font-monospace"
            :class="{ 'is-invalid': refused.setting === 'user_filter' }"
            rows="2"
            :placeholder="t('signinSettings.directory.userFilterPlaceholder')"
            :aria-label="t('signinSettings.directory.userFilter')"
            :aria-describedby="c.describedby"
            autocapitalize="none"
            spellcheck="false"
          ></textarea>
        </div>
      </SettingRow>
      <SettingRow
        v-bind="groupsRow"
        :title="t('signinSettings.directory.groups')"
        :help="t('signinSettings.directory.groupsHelp')"
        wide
        resettable
        @reset="props.form.reset('directory_groups')"
      >
        <div ref="groupsTable" class="table-responsive">
          <table class="table table-sm align-middle mb-2">
            <thead>
              <tr>
                <th scope="col">{{ t("signinSettings.directory.group") }}</th>
                <th scope="col">{{ t("signinSettings.directory.role") }}</th>
                <th scope="col" class="d-none d-md-table-cell">{{ t("signinSettings.directory.signedIn") }}</th>
                <th scope="col">
                  <span class="visually-hidden">{{ t("signinSettings.directory.remove") }}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="g in groupRows" :key="g.key" :class="{ 'table-danger': groupRefused(g) }">
                <td>
                  <input
                    v-if="g.typed"
                    :value="g.dn"
                    :data-group="g.key"
                    class="form-control form-control-sm font-monospace"
                    :class="{ 'is-invalid': groupRefused(g) }"
                    :placeholder="t('signinSettings.directory.groupPlaceholder')"
                    :aria-label="t('signinSettings.directory.groupDN')"
                    autocomplete="off"
                    autocapitalize="none"
                    spellcheck="false"
                    @input="setDN(g.key, ($event.target as HTMLInputElement).value)"
                  />
                  <template v-else>
                    <span class="fw-semibold">{{ groupName(g.dn) }}</span>
                    <span class="bc-cell-sub font-monospace text-break">{{ g.dn }}</span>
                  </template>
                </td>
                <td>
                  <div class="bc-set-grole">
                    <select
                      :value="g.role"
                      class="form-select form-select-sm"
                      :class="{ 'is-invalid': groupRefused(g) && !isRole(g.role) }"
                      :aria-label="
                        t('signinSettings.directory.roleFor', {
                          group: g.dn.trim() ? groupName(g.dn) : t('signinSettings.directory.newGroup'),
                        })
                      "
                      @change="setRole(g.key, ($event.target as HTMLSelectElement).value)"
                    >
                      <option v-if="!isRole(g.role)" value="" disabled></option>
                      <option v-for="r in roles" :key="r" :value="r">{{ t(`roles.${r}`) }}</option>
                    </select>
                  </div>
                </td>
                <td class="d-none d-md-table-cell small">
                  <template v-if="signedIn(g)">{{ signedIn(g) }}</template>
                  <span v-else class="text-body-secondary">{{ t("signinSettings.directory.noOneYet") }}</span>
                </td>
                <td class="text-end">
                  <button
                    type="button"
                    class="btn btn-outline-secondary btn-sm"
                    :aria-label="
                      t('signinSettings.directory.removeGroup', {
                        group: g.dn.trim() ? groupName(g.dn) : t('signinSettings.directory.newGroup'),
                      })
                    "
                    @click="removeGroup(g.key)"
                  >
                    <i class="bi bi-x-lg" aria-hidden="true"></i>
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="addGroup">
          <i class="bi bi-plus-lg" aria-hidden="true"></i> {{ t("signinSettings.directory.addGroup") }}
        </button>
      </SettingRow>
      <div v-if="adminGroups.length" class="bc-set-pad pb-3">
        <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
          <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ adminsSaid }}</div>
        </div>
      </div>
      <DirectoryTest :form="props.form" :names="DIRECTORY" :typed="typed" @tested="tested" />
    </template>
  </SettingsSection>
</template>
