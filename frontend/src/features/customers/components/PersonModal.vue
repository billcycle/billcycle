<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  addPerson,
  changePerson,
  removePerson,
  sendPersonLink,
  type MemberRole,
  type Person,
  type PersonForm,
} from "@/features/customers/api";
import { usePortalLengths } from "@/composables/usePortalLengths";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useWhyNot } from "@/composables/useWhyNot";

// Add a person, and Edit, one window (the drawing's Add someone, as staff have it): their name and address side by
// side, then their title there and their firm, each optional; what they can do, each role with what it allows; and what
// they get by email, Quotes off to start with, as drawn. Under a new person who can sign in, what adding them does: they
// are invited, and somebody who signs in for another customer already, as a bookkeeper might, has this one added to that
// sign-in. Somebody who can sign in is invited as they are added (Send invitation); somebody who gets copies by email
// alone is just added (Add).
//
// Edit is the same window, for somebody added: their address is who they are, so stays as it was added; Remove takes
// them off the customer's people, which signs them out of it; and Send a sign-in link emails somebody who can sign in a
// way in, as the row of the contact has it. Their name and firm are theirs wherever they sign in, which the server says
// when it refuses one. A field the server refuses is marked, with why; anything else is said over the buttons.
//
// Whoever signs in for a customer acts as it, and an account owner pays with what it saved, so a sign-in, or one that
// does more than theirs, is given by the roles that give them. For anybody else those choices are greyed out, with why
// under them, and a new person only gets copies.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ slug: string; customer: string; person: Person | null }>();
const emit = defineEmits<{ saved: [person: Person]; removed: [] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t } = useI18n();
const lengths = usePortalLengths();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const ids = {
  name: useId(),
  email: useId(),
  emailHelp: useId(),
  title: useId(),
  firm: useId(),
  can: useId(),
  held: useId(),
  gets: useId(),
};
const first = useTemplateRef<HTMLInputElement>("first");

// The roles in the order the drawing offers them, the one a bookkeeper has first.
const ROLES: MemberRole[] = ["pays", "quotes", "owner", "email"];
const EMAILS = ["invoices", "receipts", "quotes", "reminders"] as const;

// The choices held back from whoever is signed in, whose role gives no sign-ins: those that let the person do anything
// they cannot do now, as a new person can do nothing yet. An owner can do everything there is, and the two roles
// between an owner and Email only each do what the other does not.
const held = (role: MemberRole): boolean => {
  const now = props.person?.role ?? "email";
  return !session.can("customers.sign_ins") && now !== "owner" && role !== now && role !== "email";
};

const blank = (): PersonForm => ({
  name: "",
  email: "",
  title: "",
  firm: "",
  role: held("pays") ? "email" : "pays",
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
            title: p.title,
            firm: p.firm,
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
const named = (p: Person): string => p.name || p.email;
const title = computed(() =>
  props.person ? t("customers.people.editTitle", { name: named(props.person) }) : t("customers.people.addTitle"),
);
const heldWhy = computed(() => {
  if (!ROLES.some(held)) {
    return "";
  }
  return props.person
    ? t("customers.people.raisesHeld", { name: named(props.person) })
    : t("customers.people.signInsHeld");
});
// Somebody added who can sign in is sent an invitation as they are added.
const invites = computed(() => !editing.value && form.role !== "email");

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

const sent = (): PersonForm => ({
  ...form,
  name: form.name.trim(),
  email: form.email.trim(),
  title: form.title.trim(),
  firm: form.firm.trim(),
});

const save = () =>
  run(async () => {
    const p = props.person;
    const done = p ? await changePerson(props.slug, p.id, sent()) : await addPerson(props.slug, sent());
    if (p) {
      toasts.success(t("customers.people.saved", { name: named(done) }));
    } else if (done.signs_in) {
      toasts.success(t("customers.people.invited", { name: named(done), email: done.email }));
    } else {
      toasts.success(t("customers.people.added", { name: named(done) }));
    }
    open.value = false;
    tell("saved", done);
  });

const remove = () =>
  run(async () => {
    const p = props.person!;
    await removePerson(props.slug, p.id);
    toasts.success(t("customers.people.removed", { name: named(p), customer: props.customer }));
    open.value = false;
    tell("removed");
  });

// A sign-in link leaves the window open, with what was typed in it.
const link = () =>
  run(async () => {
    const p = props.person!;
    await sendPersonLink(props.slug, p.id);
    toasts.success(t("customers.portal.sent", { email: p.email, length: lengths.linkFor.value }));
  });

const FIELDS = ["name", "email", "title", "firm", "role"];
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save" @shown="first?.focus()">
    <div class="row g-3 mb-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.name">{{ t("customers.people.name") }}</label>
        <input
          :id="ids.name"
          ref="first"
          v-model="form.name"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'name' }"
          :placeholder="t('customers.people.namePlaceholder')"
          autocomplete="off"
        />
        <div v-if="error.field === 'name'" class="invalid-feedback">{{ error.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.email">{{ t("customers.people.email") }}</label>
        <input
          :id="ids.email"
          v-model="form.email"
          type="email"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'email' }"
          :placeholder="t('customers.people.emailPlaceholder')"
          :disabled="editing"
          :aria-describedby="editing ? ids.emailHelp : undefined"
          autocomplete="off"
          required
        />
        <div v-if="error.field === 'email'" class="invalid-feedback">{{ error.message }}</div>
        <div v-if="editing" :id="ids.emailHelp" class="form-text">{{ t("customers.people.emailFixed") }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.title"
          >{{ t("customers.people.personTitle") }}
          <span class="text-body-secondary fw-normal">{{ t("customers.people.optional") }}</span></label
        >
        <input
          :id="ids.title"
          v-model="form.title"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'title' }"
          autocomplete="off"
        />
        <div v-if="error.field === 'title'" class="invalid-feedback">{{ error.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.firm"
          >{{ t("customers.people.firm") }}
          <span class="text-body-secondary fw-normal">{{ t("customers.people.optional") }}</span></label
        >
        <input
          :id="ids.firm"
          v-model="form.firm"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'firm' }"
          autocomplete="off"
        />
        <div v-if="error.field === 'firm'" class="invalid-feedback">{{ error.message }}</div>
      </div>
    </div>
    <fieldset class="mb-3">
      <legend class="form-label">{{ t("customers.people.canLegend") }}</legend>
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
            :disabled="held(r)"
            :aria-describedby="held(r) ? ids.held : undefined"
          />
          <label class="form-check-label" :for="`${ids.can}-${r}`"
            ><span class="fw-semibold">{{ t(`people.can.${r}.title`) }}</span
            ><span class="d-block small text-body-secondary">{{ t(`people.can.${r}.about`) }}</span></label
          >
        </div>
      </div>
      <p v-if="heldWhy" :id="ids.held" class="small text-body-secondary mt-2 mb-0">
        <i class="bi bi-lock me-1" aria-hidden="true"></i>{{ heldWhy }}
      </p>
      <div v-if="error.field === 'role'" class="invalid-feedback d-block">{{ error.message }}</div>
    </fieldset>
    <fieldset>
      <legend class="form-label">{{ t("customers.people.getsLegend") }}</legend>
      <div>
        <div v-for="g in EMAILS" :key="g" class="form-check form-check-inline">
          <input :id="`${ids.gets}-${g}`" v-model="form[g]" class="form-check-input" type="checkbox" />
          <label class="form-check-label" :for="`${ids.gets}-${g}`">{{ t(`customers.people.checks.${g}`) }}</label>
        </div>
      </div>
    </fieldset>
    <p v-if="invites" class="small text-body-secondary mt-3 mb-0">
      {{ t("customers.people.invites", { name: customer }) }}
    </p>
    <div v-if="error.message && !FIELDS.includes(error.field)" class="alert alert-danger mt-3 mb-0" role="alert">
      {{ error.message }}
    </div>
    <template #footer>
      <template v-if="person">
        <button type="button" class="btn btn-outline-danger me-auto" :disabled="busy" @click="remove">
          {{ t("customers.people.remove") }}
        </button>
        <button
          v-if="person.signs_in"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="busy"
          @click="link"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("customers.people.sendLink") }}
        </button>
      </template>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy">
        {{
          person
            ? t("customers.people.save")
            : invites
              ? t("customers.people.sendInvitation")
              : t("customers.people.addOnly")
        }}
      </button>
    </template>
  </BaseModal>
</template>
