// SPDX-License-Identifier: Apache-2.0
// Who is signed in to admin, as the page knows it. The session itself is an HttpOnly cookie that no script can read,
// which the browser sends with every call to the API; this store keeps what the server says of it. The calls that open,
// change and end the session are made here, as the store's own actions, so that what it keeps is always what the
// server last said.
//
// Whoever is signed in may have chosen a time zone of their own to see times in, which the pages write every time in
// from then on (utils/dates.ts): the store tells them, and that nobody has once nobody is signed in.

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, onScopeDispose, ref, watch } from "vue";

import { ApiError, call, onUnauthorized } from "@/api/http";
import { app } from "@/content/app";
import { useLanguageStore } from "@/stores/language";
import { setChosenZone } from "@/utils/dates";

// The four roles, by the names the API gives them (services/staff/roles.go), in the order the pages list them.
export const roles = ["admin", "billing", "staff", "viewer"] as const;
export type Role = (typeof roles)[number];

// What a role may do, by the names the API gives them (services/staff/roles.go). The pages show only what the person
// signed in may do; the server refuses the rest on its own.
export type Permission =
  | "customers.read"
  | "customers.edit"
  | "customers.sign_ins"
  | "customers.view_as"
  | "documents.write"
  | "quotes.send"
  | "invoices.send"
  | "invoices.void"
  | "payments.record"
  | "payments.charge"
  | "autopay.turn_on"
  | "payments.refund"
  | "time.log"
  | "time.edit_others"
  | "projects.manage"
  | "time.invoice"
  | "products.edit"
  | "records.read"
  | "records.resend"
  | "settings.read"
  | "settings.billing"
  | "settings.payments"
  | "settings.providers"
  | "settings.team"
  | "staff.reset_passwords"
  | "staff.make_admins"
  | "settings.server";

// Staff is who is signed in, as the API sends it (api/v1/admin/session, StaffResponse).
export interface Staff {
  id: number;
  username: string;
  name: string;
  email: string;
  role: Role;
  permissions: Permission[];
  // How they sign in, and the DN of the directory group that gave a directory account its role; null for a local one.
  source: "local" | "directory";
  directory_group: string | null;
  // The time zone they chose to see times in, by its IANA name; "" for the business's.
  time_zone: string;
  // The language they chose to read admin in; "" for none, when it is in their browser's (stores/language.ts).
  language: string;
  password_changed_at: string | null;
  // Until when a change that asks for the password can be made without typing it again.
  recent_until: string | null;
  // Set for a session opened with a temporary password, which may do nothing but choose a password.
  must_choose_password: boolean;
  // Who set that temporary password; empty when it was set on the server.
  temporary_set_by?: string;
  two_step: TwoStep;
}

// TwoStep is two-step sign-in as it stands for whoever is signed in (api/v1/admin/session, twoStepResponse).
export interface TwoStep {
  // Whether it is on for all staff, and since when and by whom, as Settings › Staff sign-in recorded it: null and empty
  // while it is off.
  on: boolean;
  since: string | null;
  by: string;
  // Whether they have set it up, and how many of their backup codes still work.
  set_up: boolean;
  backup_codes_left: number;
  // What this session has yet to do before anything else: type the code ("code"), or set two-step sign-in up
  // ("set_up"); empty for nothing.
  needs: "" | "code" | "set_up";
}

// Step is a page somebody signed in sees before any other, by its route's name, until they have taken that step: the
// code two-step sign-in asks for, on the sign-in page; a password of their own, in place of a temporary one; and
// setting two-step sign-in up. The server asks for them in that order, and refuses everything else meanwhile.
export type Step = "admin-sign-in" | "admin-password" | "admin-two-step";

// stepFor is the step somebody signed in has yet to take, or null for none.
export function stepFor(me: Staff): Step | null {
  if (me.two_step.needs === "code") {
    return "admin-sign-in";
  }
  if (me.must_choose_password) {
    return "admin-password";
  }
  return me.two_step.needs === "set_up" ? "admin-two-step" : null;
}

// Rules are how staff sign in, as the server goes by it now (api/v1/admin/session, rulesResponse), for the pages that
// say so: no page repeats one of these numbers of its own. Lengths of time are in minutes.
export interface Rules {
  // The fewest characters a new password may have, and whether a common one is refused (Settings › Staff sign-in).
  password_length: number;
  refuse_common: boolean;
  // How long a session may go unused, and how long it lasts at the most, from when it began (the same page).
  idle_minutes: number;
  session_minutes: number;
  // How long a typed password counts as typed lately, for the changes that ask for it again.
  recent_minutes: number;
  // How long a temporary password works, once.
  temporary_minutes: number;
}

// FIRST_RULES are how staff sign in as BillCycle starts, which the pages say until the server has said otherwise.
export const FIRST_RULES: Readonly<Rules> = {
  password_length: app.minPasswordLength,
  refuse_common: true,
  idle_minutes: 60,
  session_minutes: 12 * 60,
  recent_minutes: 15,
  temporary_minutes: 24 * 60,
};

interface SessionBody {
  staff: Staff;
  // A server that sends no rules, as a test's may not, leaves them as they were.
  rules?: Rules;
}

// SetupState is how setting BillCycle up stands, as the server says (api/v1/admin/setup, setupResponse).
export interface SetupState {
  // required is set while BillCycle has no account at all.
  required: boolean;
  // closed is set when it has none and the setup page's thirty minutes are up.
  closed: boolean;
  // When those thirty minutes end; null once there is an account.
  open_until: string | null;
  // The database the server's environment gave it, while the page is open: postgres, mysql, mariadb or sqlite, its
  // name or SQLite's file, and the host it is on ("" for SQLite).
  database: { engine: string; name: string; host: string } | null;
}

// NewAdmin is the first Admin, as the setup page asks for them.
export interface NewAdmin {
  name: string;
  username: string;
  email: string;
  password: string;
}

export const useAdminSessionStore = defineStore("adminSession", () => {
  // me is who is signed in, and null for nobody.
  const me = ref<Staff | null>(null);
  // rules are how staff sign in, as the server last said.
  const rules = ref<Rules>({ ...FIRST_RULES });
  // known is false until the server has been asked.
  const known = ref(false);
  // ended is set when the server ended the session (a 401 from any call), rather than the person signing out, so that
  // signing in again can bring them back to the page they were on.
  const ended = ref(false);

  // The question in flight, so that the page and the router asking at once make one request.
  let asking: Promise<Staff | null> | null = null;
  // Told at once, before anything that hears the same answer writes a time.
  watch(() => me.value?.time_zone ?? "", setChosenZone, { immediate: true, flush: "sync" });
  // Admin is in the language of whoever is signed in, from the moment it is known who. Signing out leaves the page in
  // it, for the sign-in page they are taken to.
  const language = useLanguageStore();
  watch(
    () => me.value?.language,
    (theirs) => theirs !== undefined && language.read({ language: theirs, country: "" }),
    { flush: "sync" },
  );

  // whoami asks the server who is signed in the first time, and answers from memory after that.
  function whoami(): Promise<Staff | null> {
    if (known.value) {
      return Promise.resolve(me.value);
    }
    asking ??= (async () => {
      try {
        const body = await call<SessionBody>("GET", "/admin/session");
        me.value = body.staff;
        rules.value = body.rules ?? rules.value;
      } catch (e) {
        if (!(e instanceof ApiError) || e.status !== 401) {
          throw e;
        }
      } finally {
        asking = null;
      }
      known.value = true;
      return me.value;
    })();
    return asking;
  }

  function keep(body: SessionBody): Staff {
    me.value = body.staff;
    rules.value = body.rules ?? rules.value;
    known.value = true;
    ended.value = false;
    return body.staff;
  }

  // reread asks the server again who is signed in and how staff sign in, after a page here changed how, as Settings ›
  // Staff sign-in does when it is saved.
  async function reread(): Promise<void> {
    keep(await call<SessionBody>("GET", "/admin/session"));
  }

  async function signIn(username: string, password: string): Promise<Staff> {
    return keep(await call<SessionBody>("POST", "/admin/sessions", { username, password }));
  }

  // choosePassword sets the password of somebody signed in with a temporary one.
  async function choosePassword(password: string): Promise<Staff> {
    return keep(await call<SessionBody>("PUT", "/admin/first-password", { password }));
  }

  // typeCode takes the code the authenticator app shows, after the password, while two-step sign-in is on; and
  // typeBackupCode one of the person's backup codes in its place, which works once.
  async function typeCode(code: string): Promise<Staff> {
    return keep(await call<SessionBody>("POST", "/admin/sessions/current/codes", { code }));
  }

  async function typeBackupCode(code: string): Promise<Staff> {
    return keep(await call<SessionBody>("POST", "/admin/sessions/current/backup-codes", { code }));
  }

  // finishTwoStep finishes setting two-step sign-in up, at sign-in or on a new phone: the set-up begun, as the server
  // sealed it, and the code the app shows for its key.
  async function finishTwoStep(setUp: string, code: string): Promise<Staff> {
    return keep(await call<SessionBody>("PUT", "/admin/two-step", { set_up: setUp, code }));
  }

  // confirm types the password again, so that the changes that ask for it can be made for the next 15 minutes.
  async function confirm(password: string): Promise<Staff> {
    return keep(await call<SessionBody>("POST", "/admin/sessions/current/confirmations", { password }));
  }

  async function signOut(): Promise<void> {
    try {
      await call<void>("DELETE", "/admin/sessions/current");
    } finally {
      forget(false);
    }
  }

  // changed keeps what a page changed of the person signed in: their name or email, so that the bar says it too, the
  // time zone they see times in, the language they read admin in, or their backup codes, made afresh.
  function changed(
    fields: Partial<
      Pick<Staff, "name" | "email" | "time_zone" | "language" | "password_changed_at" | "recent_until" | "two_step">
    >,
  ): void {
    if (me.value) {
      me.value = { ...me.value, ...fields };
    }
  }

  // forget says nobody is signed in: after signing out, or when the server ends the session.
  function forget(byServer: boolean): void {
    me.value = null;
    known.value = true;
    ended.value = byServer;
    answered(false);
  }

  // can says whether the person signed in may do something. A getter that returns a function, so that a template can
  // call session.can("settings.team") and stay up to date.
  const can = computed(
    () =>
      (permission: Permission): boolean =>
        me.value?.permissions.includes(permission) ?? false,
  );

  // ---- asking for the password again
  // A change the server refuses until the password is typed again (403 recent_sign_in_required) asks for it here and
  // waits; the window that asks (RecentPasswordModal, in admin's frame) answers when it is typed or put aside.
  const confirming = ref(false);
  let answer: ((confirmed: boolean) => void) | null = null;

  // askForPassword opens the window, and resolves true once the password has been typed again, false if it was not.
  function askForPassword(): Promise<boolean> {
    answered(false);
    confirming.value = true;
    return new Promise((resolve) => {
      answer = resolve;
    });
  }

  // answered closes it, with whether the password was typed.
  function answered(confirmed: boolean): void {
    confirming.value = false;
    const waiting = answer;
    answer = null;
    waiting?.(confirmed);
  }

  // ---- setting BillCycle up
  // setup is how setup stands, as the server last said; null until it has been asked.
  const setup = ref<SetupState | null>(null);

  // needsSetup asks the server whether BillCycle has no account yet. Once it has one the answer is kept, as nothing
  // takes every account away; until then it is asked at every page, as an account can be made elsewhere meanwhile, in
  // another browser or on the server, and the setup page's thirty minutes run out.
  async function needsSetup(): Promise<boolean> {
    if (setup.value?.required !== false) {
      setup.value = await call<SetupState>("GET", "/admin/setup");
    }
    return setup.value.required;
  }

  // setUp makes the first Admin and signs in as them, with the password just chosen: being asked for it again at once
  // would be ceremony.
  async function setUp(admin: NewAdmin): Promise<Staff> {
    const made = await call<{ username: string }>("POST", "/admin/setup", admin);
    setup.value = { required: false, closed: false, open_until: null, database: null };
    return signIn(made.username, admin.password);
  }

  // A 401 from any of admin's calls means its session has ended. The portal's are another session's.
  onScopeDispose(
    onUnauthorized((path) => {
      if (path.startsWith("/admin/")) {
        forget(true);
      }
    }),
  );

  return {
    me,
    rules,
    known,
    ended,
    whoami,
    reread,
    signIn,
    typeCode,
    typeBackupCode,
    finishTwoStep,
    choosePassword,
    confirm,
    signOut,
    changed,
    forget,
    can,
    confirming,
    askForPassword,
    answered,
    setup,
    needsSetup,
    setUp,
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useAdminSessionStore, import.meta.hot));
}
