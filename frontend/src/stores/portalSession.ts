// SPDX-License-Identifier: Apache-2.0
// Who is signed in to the portal, as the page knows it. The session itself is an HttpOnly cookie of its own, apart from
// admin's, that no script can read; this store keeps what the server says of it. The calls that open and end the session
// are made here, as the store's own actions, so that what it keeps is always what the server last said.

import { acceptHMRUpdate, defineStore } from "pinia";
import { onScopeDispose, ref } from "vue";

import { ApiError, call, onUnauthorized } from "@/api/http";

// PortalPerson is who is signed in: the customer's contact, until people of their own come with the People page
// (api/v1/portal/session, PersonResponse). first_name is what the portal calls them, by the rule the emails follow, and
// "" when no contact is named.
export interface PortalPerson {
  name: string;
  first_name: string;
  email: string;
}

// PortalCustomer is the customer they are signed in for, as the portal's frame shows it (CustomerResponse). since is the
// day the business started billing them, for "Account since Apr 2023".
export interface PortalCustomer {
  name: string;
  since: string;
  currency: string;
  language: string;
}

// PortalViewing is staff viewing the portal as the contact sees it (viewingResponse): back is the customer's page in
// admin, where stopping goes, and ends_at when the view ends by itself, an hour after it started.
export interface PortalViewing {
  back: string;
  ends_at: string;
}

// PortalSession is who is signed in, and for which customer (sessionResponse); viewing is set while staff view the
// portal as them, and null for the contact signed in.
export interface PortalSession {
  person: PortalPerson;
  customer: PortalCustomer;
  viewing: PortalViewing | null;
}

// SignedIn is a session just started with a link, as the server answers it: with the page of the portal the link opens,
// as its path, or "" for the overview.
interface SignedIn extends PortalSession {
  opens?: string;
}

export const usePortalSessionStore = defineStore("portalSession", () => {
  // me is who is signed in, and null for nobody.
  const me = ref<PortalSession | null>(null);
  // known is false until the server has been asked.
  const known = ref(false);
  // ended is set when the server ended the session (a 401 from any of the portal's calls), rather than the person
  // signing out, so that signing in again can bring them back to the page they were on.
  const ended = ref(false);

  // The question in flight, so that the page and the router asking at once make one request.
  let asking: Promise<PortalSession | null> | null = null;

  // whoami asks the server who is signed in the first time, and answers from memory after that.
  function whoami(): Promise<PortalSession | null> {
    if (known.value) {
      return Promise.resolve(me.value);
    }
    asking ??= (async () => {
      try {
        me.value = await call<PortalSession>("GET", "/portal/session");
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

  function keep(session: PortalSession): PortalSession {
    me.value = session;
    known.value = true;
    ended.value = false;
    return session;
  }

  // signInWithLink signs in with the token after the "#" in an emailed link, which then works no more, and is the page of
  // the portal the link opens, as its path, or "" for the overview.
  async function signInWithLink(token: string): Promise<string> {
    const { opens, ...session } = await call<SignedIn>("POST", "/portal/sessions", { token });
    keep(session);
    return opens ?? "";
  }

  async function signInWithPassword(email: string, password: string): Promise<PortalSession> {
    return keep(await call<PortalSession>("POST", "/portal/sessions", { email, password }));
  }

  async function signOut(): Promise<void> {
    try {
      await call<void>("DELETE", "/portal/sessions/current");
    } finally {
      forget(false);
    }
  }

  // stopViewing ends staff's view of the portal, and only the view. What the store keeps is left as it was: the page
  // goes back to admin, where it came from, rather than to the portal's sign-in.
  async function stopViewing(): Promise<void> {
    await call<void>("DELETE", "/portal/sessions/current");
  }

  // renamed keeps the name the customer saved in Company details, so that the frame names them by it without asking the
  // server again.
  function renamed(name: string): void {
    if (me.value) {
      me.value.customer.name = name;
    }
  }

  // forget says nobody is signed in: after signing out, or when the server ends the session.
  function forget(byServer: boolean): void {
    me.value = null;
    known.value = true;
    ended.value = byServer;
  }

  // A 401 from any of the portal's calls means its session has ended. Admin's are another session's.
  onScopeDispose(
    onUnauthorized((path) => {
      if (path.startsWith("/portal/")) {
        forget(true);
      }
    }),
  );

  return { me, known, ended, whoami, signInWithLink, signInWithPassword, signOut, stopViewing, forget, renamed };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(usePortalSessionStore, import.meta.hot));
}
