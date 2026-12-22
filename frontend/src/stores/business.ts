// SPDX-License-Identifier: Apache-2.0
// The business's public facts, for the feet of pages: its name and how to reach it, and which BillCycle it runs. A foot
// shows them whether anybody is signed in or not, so they are asked for with no credential, once for the page, and kept
// here for every foot on it.
//
// Each page asks its own API, the site's page the site's and admin's page admin's, which may be at another address
// altogether, so each entry point names the path (main.ts, admin.ts). Until one has, nothing is asked, and a foot drawn
// without an entry point, as in a test, says nothing.
//
// The facts say how the business looks too, which the site's pages show (branded): its logo in the bar and over a bare
// page's card, and Powered by BillCycle at the foot. Admin keeps BillCycle's look.
//
// They say the time zone the business keeps, which the pages write every time in (utils/dates.ts): the store tells them
// as it hears it, and again when Settings › General has saved another. Admin's go by another for staff who chose one
// (stores/adminSession.ts).
//
// They say what Settings › Customer portal lets customers do, and how long their sign-in and links last, which the
// portal's pages follow (portal): until the server has said, as first start leaves them, everything on, which is what
// the server refuses anything switched off by anyway. And they say the portal's notice while it is in force, which the
// site's pages show under their bar (notice); admin's never do.

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, ref, watch } from "vue";

import { call } from "@/api/http";
import type { Accent } from "@/utils/contrast";
import { setBusinessZone } from "@/utils/dates";

// Business is what the server says of the business (api/v1/business, businessResponse). Its name and how to reach it are
// "" until setup has asked for them. site is the address customers sign in at, as they type it
// ("billing.fjord.example"), which a quote waiting on them says they can answer it at.
export interface Business {
  name: string;
  email: string;
  phone: string;
  version: string;
  site: string;
  // The business's time zone, by its IANA name: UTC until it has chosen one.
  time_zone: string;
  // The language a new customer starts in, and those customers are offered, that one among them (Settings › General),
  // which the site's pages can be read in. A server that sends neither, as a test's may not, offers no choice.
  language?: string;
  languages?: string[];
  // How the business looks; null when the server could not say, and the page is BillCycle's.
  brand: Brand | null;
  // What customers can do in the portal, and how long their sign-in and links last.
  portal: Portal;
  // The portal's notice while it is in force, "" while it is not.
  notice: string;
  // Whether customers can pay online now: a way to pay is offered whose provider takes payments, and Settings ›
  // Customer portal lets them pay. The portal's sign-in says so under its title.
  can_pay: boolean;
}

// Portal is Settings › Customer portal as the portal's pages follow it (portalResponse): each switch of what customers
// can do, whether passwords are taken and new customers invited, what an emailed link may do, and the three lengths as
// the settings write them ("15m", "720h").
export interface Portal {
  pay: boolean;
  approve: boolean;
  save_methods: boolean;
  autopay: boolean;
  company_details: boolean;
  people: boolean;
  cancel: boolean;
  invite: boolean;
  passwords: boolean;
  link_for: string;
  stay_for: string;
  links_for: string;
  approve_from_link: boolean;
  pay_from_link: boolean;
}

// Switch names one of the things Settings › Customer portal lets customers do for themselves, or not, as Portal's own
// (settings.Switch): in the portal, or from the link in a document's email. Turned off, the server refuses it, and the
// pages leave it out.
export type Switch =
  | "pay"
  | "approve"
  | "save_methods"
  | "autopay"
  | "company_details"
  | "people"
  | "cancel"
  | "approve_from_link"
  | "pay_from_link";

// firstStart is Settings › Customer portal as first start leaves it (services/settings): everything on, sign-in links
// that last 15 minutes, a device that stays signed in for 30 days, and links in emails that last 90.
export const firstStart: Portal = {
  pay: true,
  approve: true,
  save_methods: true,
  autopay: true,
  company_details: true,
  people: true,
  cancel: true,
  invite: true,
  passwords: true,
  link_for: "15m",
  stay_for: "720h",
  links_for: "2160h",
  approve_from_link: true,
  pay_from_link: true,
};

// Brand is how the business looks (brandResponse): where its logo is served, BillCycle's until it has its own (own),
// the light version of it for dark grounds and its icon, "" for none, Powered by BillCycle, and the accent with its
// partners.
export interface Brand {
  logo: string;
  logo_dark: string;
  icon: string;
  own: boolean;
  powered_by: string;
  accent: Accent;
}

export const useBusinessStore = defineStore("business", () => {
  // facts are what the server last said, or null until it has answered.
  const facts = ref<Business | null>(null);
  const branded = ref(false);
  let path = "";
  let asked: Promise<void> | null = null;
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;
  // Told at once, before anything that hears the same answer writes a time.
  watch(() => facts.value?.time_zone ?? "", setBusinessZone, { immediate: true, flush: "sync" });

  // init names the path this page's facts are asked at, which is in the page's own API, and whether the page wears the
  // business's look (the site's) or BillCycle's (admin's).
  function init(p: string, brand = false): void {
    path = p;
    branded.value = brand;
  }

  // own is how the business looks where the page wears its look and it has a logo of its own; null where the page
  // shows BillCycle's.
  const own = computed(() => {
    const brand = facts.value?.brand;
    return branded.value && brand?.own ? brand : null;
  });

  // portal is what the portal's pages follow: as the server said, or as first start leaves it until it has.
  const portal = computed<Portal>(() => facts.value?.portal ?? firstStart);
  // notice is the portal's notice while it is in force, on the site's pages; "" on admin's.
  const notice = computed(() => (branded.value && facts.value?.notice) || "");

  function ask(): Promise<void> {
    const n = ++asking;
    return call<Business>("GET", path).then(
      (answer) => {
        if (n === asking) {
          facts.value = answer;
        }
      },
      () => {
        // A foot without its words is no reason to trouble the page. The next foot to want them asks again.
        asked = null;
      },
    );
  }

  // load asks once for the page: a foot that asks while the question is out waits for the same answer.
  function load(): Promise<void> {
    if (!path) {
      return Promise.resolve();
    }
    asked ??= ask();
    return asked;
  }

  // refresh asks again, once the business's name, how to reach it or its time zone has been changed (Settings › General,
  // and setup).
  function refresh(): Promise<void> {
    asked = null;
    return load();
  }

  return { facts, own, portal, notice, init, load, refresh };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useBusinessStore, import.meta.hot));
}
