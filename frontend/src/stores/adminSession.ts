// SPDX-License-Identifier: Apache-2.0
// Who is signed in to admin, as the page knows it. The session itself is an HttpOnly cookie that no script can read,
// which the browser sends with every call to the API; this store keeps what the server says of it. The calls that open,
// change and end the session are made here, as the store's own actions, so that what it keeps is always what the
// server last said.

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";

import { ApiError, call, onUnauthorized } from "@/api/http";

// The four roles, by the names the API gives them (services/staff/roles.go), in the order the pages list them.
export const roles = ["admin", "billing", "staff", "viewer"] as const;
export type Role = (typeof roles)[number];

// What a role may do, by the names the API gives them (services/staff/roles.go). The pages show only what the person
// signed in may do; the server refuses the rest on its own.
export type Permission =
  | "customers.read"
  | "customers.edit"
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
  password_changed_at: string | null;
  // Until when a change that asks for the password can be made without typing it again.
  recent_until: string | null;
  // Set for a session opened with a temporary password, which may do nothing but choose a password.
  must_choose_password: boolean;
  // Who set that temporary password; empty when it was set on the server.
  temporary_set_by?: string;
}

interface SessionBody {
  staff: Staff;
}

export const useAdminSessionStore = defineStore("adminSession", () => {
  // me is who is signed in, and null for nobody.
  const me = ref<Staff | null>(null);
  // known is false until the server has been asked.
  const known = ref(false);
  // ended is set when the server ended the session (a 401 from any call), rather than the person signing out, so that
  // signing in again can bring them back to the page they were on.
  const ended = ref(false);

  // The question in flight, so that the page and the router asking at once make one request.
  let asking: Promise<Staff | null> | null = null;

  // whoami asks the server who is signed in the first time, and answers from memory after that.
  function whoami(): Promise<Staff | null> {
    if (known.value) {
      return Promise.resolve(me.value);
    }
    asking ??= (async () => {
      try {
        me.value = (await call<SessionBody>("GET", "/admin/session")).staff;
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
    known.value = true;
    ended.value = false;
    return body.staff;
  }

  async function signIn(username: string, password: string): Promise<Staff> {
    return keep(await call<SessionBody>("POST", "/admin/sessions", { username, password }));
  }

  // choosePassword sets the password of somebody signed in with a temporary one.
  async function choosePassword(password: string): Promise<Staff> {
    return keep(await call<SessionBody>("PUT", "/admin/first-password", { password }));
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

  // changed keeps what a page changed of the person signed in, their name or email, so that the bar says it too.
  function changed(fields: Partial<Pick<Staff, "name" | "email" | "password_changed_at" | "recent_until">>): void {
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
    known,
    ended,
    whoami,
    signIn,
    choosePassword,
    confirm,
    signOut,
    changed,
    forget,
    can,
    confirming,
    askForPassword,
    answered,
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useAdminSessionStore, import.meta.hot));
}
