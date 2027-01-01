<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import type { MemberRole } from "@/features/customers/api";
import { usePersonWords } from "@/features/customers/composables/usePersonWords";
import {
  addPerson,
  changePerson,
  removePerson,
  type PortalPerson,
  type PortalPersonForm,
} from "@/features/portal-people/api";
import { useBusinessStore } from "@/stores/business";

// Add someone, and Edit, one window, as the drawing's portal-people:add has it: their name and address side by side;
// what they can do, each role with what it allows, Pays invoices first, as a bookkeeper is who is added most; what they
// get by email, Quotes off to start with; and, for somebody who can sign in, what adding them does: they get an email
// to sign in with, an account they sign in to for another customer already gets this one, and the business is told.
// Somebody who can sign in is invited as they are added (Send invitation); somebody who gets copies by email alone is
// just added (Add).
//
// Edit is the same window, for somebody added (the drawing has none): their address is who they are, so stays as it
// was added; a name they have with other customers of the business too stays theirs; and Remove takes them off the
// customer's people, which signs them out of it. A field the server refuses is marked, with why; anything else is said
// over the buttons.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ person: PortalPerson | null }>();
const emit = defineEmits<{ saved: [person: PortalPerson]; removed: [person: PortalPerson] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t } = useI18n();
const toasts = usePageToasts();
const business = useBusinessStore();
const { named } = usePersonWords();
const ids = { name: useId(), nameHelp: useId(), email: useId(), emailHelp: useId(), can: useId(), gets: useId() };
const first = useTemplateRef<HTMLInputElement>("first");

// The roles in the order the drawing offers them, the one a bookkeeper has first.
const ROLES: MemberRole[] = ["pays", "quotes", "owner", "email"];
const EMAILS = ["invoices", "receipts", "quotes", "reminders"] as const;
const FIELDS = ["name", "email", "role"];

const blank = (): PortalPersonForm => ({
  name: "",
  email: "",
  role: "pays",
  invoices: true,
  receipts: true,
  quotes: false,
  reminders: true,
});
const form = reactive(blank());
const busy = ref(false);
const error = reactive({ field: "", message: "" });

// The window is filled each time it opens, with the person to change, or afresh.
watch(
  open,
  (now) => {
    if (!now) {
      return;
    }
    const p = props.person;
    Object.assign(
      form,
      p
        ? {
            name: p.name,
            email: p.email,
            role: p.role,
            invoices: p.invoices,
            receipts: p.receipts,
            quotes: p.quotes,
            reminders: p.reminders,
          }
        : blank(),
    );
    Object.assign(error, { field: "", message: "" });
  },
  { immediate: true },
);

const editing = computed(() => props.person !== null);
const nameFixed = computed(() => !!props.person?.name_fixed);
const title = computed(() =>
  props.person ? t("portalPeople.editTitle", { name: named(props.person) }) : t("portalPeople.addTitle"),
);
// Somebody added who can sign in is sent an invitation as they are added.
const invites = computed(() => !editing.value && form.role !== "email");

// The window's first field takes the focus as it opens: the name, or what they can do where the name stays as it is.
function focusFirst(): void {
  if (nameFixed.value) {
    document.getElementById(`${ids.can}-${form.role}`)?.focus();
    return;
  }
  first.value?.focus();
}

// The business by name where the words have it, or without it before the business has one.
const said = (key: string, args: Record<string, unknown> = {}): string => {
  const name = business.facts?.name ?? "";
  return name ? t(`portalPeople.${key}`, { ...args, business: name }) : t(`portalPeople.${key}NoName`, args);
};

async function run(act: () => Promise<void>): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    await act();
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}

const sent = (): PortalPersonForm => ({ ...form, name: form.name.trim(), email: form.email.trim() });

const save = () =>
  run(async () => {
    const p = props.person;
    const done = p ? await changePerson(p.id, sent()) : await addPerson(sent());
    if (p) {
      toasts.success(t("portalPeople.saved", { name: named(done) }));
    } else if (done.signs_in) {
      toasts.success(t("portalPeople.invited", { name: named(done), email: done.email }));
    } else {
      toasts.success(t("portalPeople.added", { name: named(done) }));
    }
    open.value = false;
    tell("saved", done);
  });

const remove = () =>
  run(async () => {
    const p = props.person!;
    await removePerson(p.id);
    toasts.success(t("portalPeople.removed", { name: named(p) }));
    open.value = false;
    tell("removed", p);
  });
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save" @shown="focusFirst">
    <div class="row g-3 mb-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.name">{{ t("portalPeople.name") }}</label>
        <input
          :id="ids.name"
          ref="first"
          v-model="form.name"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'name' }"
          :placeholder="t('portalPeople.namePlaceholder')"
          :disabled="nameFixed"
          :aria-describedby="nameFixed ? ids.nameHelp : undefined"
          autocomplete="off"
        />
        <div v-if="error.field === 'name'" class="invalid-feedback">{{ error.message }}</div>
        <div v-if="nameFixed" :id="ids.nameHelp" class="form-text">
          {{ said("nameFixed", { name: named(person!) }) }}
        </div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.email">{{ t("portalPeople.email") }}</label>
        <input
          :id="ids.email"
          v-model="form.email"
          type="email"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'email' }"
          :placeholder="t('portalPeople.emailPlaceholder')"
          :disabled="editing"
          :aria-describedby="editing ? ids.emailHelp : undefined"
          autocomplete="off"
          required
        />
        <div v-if="error.field === 'email'" class="invalid-feedback">{{ error.message }}</div>
        <div v-if="editing" :id="ids.emailHelp" class="form-text">{{ t("portalPeople.emailFixed") }}</div>
      </div>
    </div>
    <fieldset class="mb-3">
      <legend class="form-label">{{ t("portalPeople.canLegend") }}</legend>
      <div class="d-grid gap-2">
        <div v-for="r in ROLES" :key="r" class="form-check">
          <input
            :id="`${ids.can}-${r}`"
            v-model="form.role"
            class="form-check-input"
            :class="{ 'is-invalid': error.field === 'role' }"
            type="radio"
            :name="ids.can"
            :value="r"
          />
          <label class="form-check-label" :for="`${ids.can}-${r}`"
            ><span class="fw-semibold">{{ t(`people.can.${r}.title`) }}</span
            ><span class="d-block small text-body-secondary">{{ t(`people.can.${r}.about`) }}</span></label
          >
        </div>
      </div>
      <div v-if="error.field === 'role'" class="invalid-feedback d-block">{{ error.message }}</div>
    </fieldset>
    <fieldset>
      <legend class="form-label">{{ t("portalPeople.getsLegend") }}</legend>
      <div>
        <div v-for="g in EMAILS" :key="g" class="form-check form-check-inline">
          <input :id="`${ids.gets}-${g}`" v-model="form[g]" class="form-check-input" type="checkbox" />
          <label class="form-check-label" :for="`${ids.gets}-${g}`">{{ t(`customers.people.checks.${g}`) }}</label>
        </div>
      </div>
    </fieldset>
    <p v-if="invites" class="small text-body-secondary mt-3 mb-0">{{ said("invites") }}</p>
    <div v-if="error.message && !FIELDS.includes(error.field)" class="alert alert-danger mt-3 mb-0" role="alert">
      {{ error.message }}
    </div>
    <template #footer>
      <button v-if="person" type="button" class="btn btn-outline-danger me-auto" :disabled="busy" @click="remove">
        {{ t("portalPeople.remove") }}
      </button>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy">
        {{ person ? t("portalPeople.save") : invites ? t("portalPeople.sendInvitation") : t("portalPeople.addOnly") }}
      </button>
    </template>
  </BaseModal>
</template>
