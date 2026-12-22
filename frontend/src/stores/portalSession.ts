// SPDX-License-Identifier: Apache-2.0
// Who is signed in to the portal, as the page knows it. The session itself is an HttpOnly cookie of its own, apart from
// admin's, that no script can read; this store keeps what the server says of it. The calls that open and end the session
// are made here, as the store's own actions, so that what it keeps is always what the server last said.

import { acceptHMRUpdate, defineStore } from "pinia";
import { onScopeDispose, ref, watch } from "vue";

import { ApiError, call, onUnauthorized } from "@/api/http";
import { useLanguageStore } from "@/stores/language";

// PortalPerson is a person, as the portal names them (api/v1/portal/session, PersonResponse): who is signed in, or the
// customer's contact. first_name is what the portal calls them, by the rule the emails follow; both names are "" for a
// person known only by their address. firm is the business they work for when it is not the customer, "" for none.
export interface PortalPerson {
  name: string;
  first_name: string;
  email: string;
  firm: string;
}

// PortalCustomer is the customer they are signed in for, as the portal's frame shows it (CustomerResponse): by its
// address name, which changes when they switch to another, and its name. since is the day the business started billing
// them, for "Account since Apr 2023".
export interface PortalCustomer {
  slug: string;
  name: string;
  since: string;
  currency: string;
  // The language they are written to in, and the country they are in, "" for one nobody said: the portal is in it, and
  // writes numbers and days as that country does (stores/language.ts).
  language: string;
  country: string;
}

// PortalViewing is staff viewing the portal as one of the customer's people sees it (viewingResponse): back is the
// customer's page in admin, where stopping goes, and ends_at when the view ends by itself, an hour after it started.
export interface PortalViewing {
  back: string;
  ends_at: string;
}

// PortalRole is what a person is at the customer (services/portal/roles.go): an account owner, one who pays invoices,
// or one who approves quotes. Those who only get copies by email cannot sign in, so are never anybody's session.
export type PortalRole = "owner" | "pays" | "quotes";

// Capability is a thing a role lets a person do in the portal, by the names the API gives them
// (services/portal/roles.go): see invoices and the overview; pay them; pay with a saved method; see payments and
// receipts; see subscriptions; see and answer quotes; manage payment methods and autopay; manage the company's details,
// its people and its subscriptions; and choose how they sign in and what they get by email.
export type Capability =
  "invoices" | "pay" | "pay_saved" | "payments" | "subscriptions" | "quotes" | "methods" | "account" | "own";

// PortalSession is who is signed in, and for which customer (sessionResponse): what they are there, and what that lets
// them do, which the menus and the router follow; how many customers they sign in for, the switcher's from two; and the
// customer's contact, who decides what each person can do, null for a customer with none. viewing is set while staff
// view the portal as them, and null for a person signed in.
export interface PortalSession {
  person: PortalPerson;
  customer: PortalCustomer;
  role: PortalRole;
  can: Capability[];
  accounts: number;
  contact: PortalPerson | null;
  viewing: PortalViewing | null;
}

// SignedIn is a session just started, as the server answers it: with the page of the portal a link opens, as its path,
// or "" for the overview; and whether the person is to choose which customer to open (Choose an account), as somebody
// who signs in for several does from the sign-in page.
interface SignedIn extends PortalSession {
  opens?: string;
  choose?: boolean;
}

// Account is a customer the person signs in for, as Choose an account and the switcher list it (api/v1/portal/session,
// accountResponse): by its address name, which opens it; what they are there; whether it is the one open; and where it
// stands, what is left to pay in each currency, its own first and none when nothing is, how many invoices are late,
// and whether a bank payment is clearing.
export interface Account {
  slug: string;
  name: string;
  role: PortalRole;
  open: boolean;
  owed: { currency: string; total: number }[];
  overdue: number;
  clearing: boolean;
}

export const usePortalSessionStore = defineStore("portalSession", () => {
  // me is who is signed in, and null for nobody.
  const me = ref<PortalSession | null>(null);
  // known is false until the server has been asked.
  const known = ref(false);
  // ended is set when the server ended the session (a 401 from any of the portal's calls), rather than the person
  // signing out, so that signing in again can bring them back to the page they were on.
  const ended = ref(false);

  // The portal is in the language of the customer open, from the moment it is known whose it is. Nobody signed in any
  // more leaves it in the last one's: the sign-in page they are taken to is for them.
  const language = useLanguageStore();
  watch(
    () => me.value && `${me.value.customer.language} ${me.value.customer.country}`,
    () => me.value && language.read(me.value.customer),
    { flush: "sync" },
  );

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

  // started keeps the session a sign-in started, and says where it goes: the page of the portal a link opens, as its
  // path, or "" for the overview; and whether to choose a customer first.
  function started({ opens, choose, ...session }: SignedIn): { opens: string; choose: boolean } {
    keep(session);
    return { opens: opens ?? "", choose: !!choose };
  }

  // signInWithLink signs in with the token after the "#" in an emailed link, which then works no more.
  async function signInWithLink(token: string): Promise<{ opens: string; choose: boolean }> {
    return started(await call<SignedIn>("POST", "/portal/sessions", { token }));
  }

  // signInWithPassword signs in with an address and a password, keeping the device signed in when remember is ticked.
  async function signInWithPassword(
    email: string,
    password: string,
    remember = false,
  ): Promise<{ opens: string; choose: boolean }> {
    return started(await call<SignedIn>("POST", "/portal/sessions", { email, password, remember }));
  }

  // can is whether the person signed in, or the person staff view the portal as, may do c at the customer open.
  function can(c: Capability): boolean {
    return me.value?.can.includes(c) ?? false;
  }

  // accounts are the customers the person signs in for, as the server last listed them, and null until it has.
  const accounts = ref<Account[] | null>(null);
  async function loadAccounts(): Promise<Account[]> {
    const { items } = await call<{ items: Account[] }>("GET", "/portal/accounts");
    accounts.value = items;
    return items;
  }

  // switchTo opens another of the person's customers in this session, the one whose address name is slug, and keeps who
  // the server then says is signed in, as their role there.
  async function switchTo(slug: string): Promise<PortalSession> {
    const session = keep(await call<PortalSession>("PUT", "/portal/session/customer", { slug }));
    if (accounts.value) {
      accounts.value = accounts.value.map((a) => ({ ...a, open: a.slug === slug }));
    }
    return session;
  }

  async function signOut(): Promise<void> {
    try {
      await call<void>("DELETE", "/portal/sessions/current");
    } finally {
      forget(false);
    }
  }

  // openView opens staff's view of the portal with the ticket admin gave them for it, where admin has an address of its
  // own and cannot open it itself. Who the view is of, the page it opens asks afresh.
  async function openView(ticket: string): Promise<void> {
    await call<void>("POST", "/portal/views", { ticket });
    me.value = null;
    accounts.value = null;
    known.value = false;
  }

  // stopViewing ends staff's view of the portal, and only the view. What the store keeps is left as it was: the page
  // goes back to admin, where it came from, rather than to the portal's sign-in.
  async function stopViewing(): Promise<void> {
    await call<void>("DELETE", "/portal/sessions/current");
  }

  // written keeps the language the customer chose in Company details, which the portal is then in, whatever was chosen
  // at the foot of its pages before. It answers once the portal is in it, so that what is said next is said in it.
  function written(to: string): Promise<void> {
    if (!me.value) {
      return Promise.resolve();
    }
    me.value.customer.language = to;
    return language.choose("");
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
    accounts.value = null;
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

  return {
    me,
    known,
    ended,
    accounts,
    whoami,
    can,
    signInWithLink,
    signInWithPassword,
    loadAccounts,
    switchTo,
    signOut,
    openView,
    stopViewing,
    forget,
    renamed,
    written,
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(usePortalSessionStore, import.meta.hot));
}
