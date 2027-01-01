// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type Ref } from "vue";
import { useI18n } from "vue-i18n";
import type { RouteLocationRaw } from "vue-router";

import type { Home, Setup } from "@/features/home/api";
import { useAdminSessionStore, type Permission } from "@/stores/adminSession";
import { namedZone } from "@/utils/zones";

// Step is one step of setting BillCycle up, as the first day's list draws it.
export interface Step {
  key: "business" | "payments" | "mail" | "customers" | "team";
  title: string;
  done: boolean;
  // detail is what the step was set to once it is done, and what it asks for until then.
  detail: string;
  // go and to are the button that takes a step left: its words, and the settings page it opens.
  go: string;
  to: RouteLocationRaw;
}

export interface SetupList {
  steps: ComputedRef<Step[]>;
  done: ComputedRef<number>;
  // stripe is Stripe's own words in the payments step: connected, in its mode, or its keys saved and waiting for its
  // payment events; "" for neither, and on a development server.
  stripe: ComputedRef<string>;
  // shown is whether the list is drawn: while a step is left, for somebody who may take every step. Each is taken on a
  // settings page that only an Admin can change all of, so the others see the page without it.
  shown: ComputedRef<boolean>;
}

// The permission that changes what each step sets (services/staff/roles.go).
const PERMISSION: Record<Step["key"], Permission> = {
  business: "settings.billing",
  payments: "settings.providers",
  mail: "settings.providers",
  customers: "settings.server",
  team: "settings.team",
};

// useSetup is the first day's list of what is left to set up, from what the home page read (null until it has).
//
// Bringing the customers is done once there is one, imported or added by hand: its button opens the import, which only
// an Admin may run (settings.server), as only an Admin may take the other steps.
//
// Taking payments online is done once either provider takes them: Stripe once its keys and signing secret are saved,
// PayPal once its keys and webhook are, or at once on a development server, whose stand-ins take them. Done, it names
// each provider taking them, with the mode its keys are in, the one connected first, and the other as one that can be
// added too: "Stripe connected, live mode · PayPal can be added too". Stripe's keys saved without the signing secret,
// as setup saves them, leave the step to finish in Settings › Payments, unless PayPal takes payments.
export function useSetup(home: Ref<Home | null>): SetupList {
  const { t } = useI18n();
  const session = useAdminSessionStore();

  const stripeIs = (setup: Setup): string => {
    if (setup.provider === "dev") {
      return "";
    }
    if (setup.cards) {
      return t("home.setup.paymentsDone", { mode: t(setup.live ? "home.setup.live" : "home.setup.test") });
    }
    return setup.keys ? t("home.setup.paymentsKeys") : "";
  };
  const stripe = computed(() => (home.value ? stripeIs(home.value.setup) : ""));
  // connected is the payments step done: each provider as it stands.
  function connected(setup: Setup): string {
    const stripeSaid = stripeIs(setup) || t("home.setup.stripeToo");
    const payPalSaid = setup.paypal
      ? t("home.setup.payPalDone", { mode: t(setup.paypal_live ? "home.setup.live" : "home.setup.sandbox") })
      : t("home.setup.payPalToo");
    return (setup.cards ? [stripeSaid, payPalSaid] : [payPalSaid, stripeSaid]).join(" · ");
  }

  // zoneWords is a time zone as the list says it: "Eastern time" for a zone with an everyday name, else its IANA name.
  function zoneWords(zone: string): string {
    const named = namedZone(zone);
    return named ? t("home.setup.zoneTime", { zone: t(`zones.${named}`) }) : zone;
  }

  const steps = computed<Step[]>(() => {
    if (!home.value) {
      return [];
    }
    const { setup, business_name: name, currency, time_zone: zone } = home.value;
    const team = setup.team > 1;
    return [
      {
        key: "business",
        title: t("home.setup.business"),
        done: setup.business,
        detail: setup.business
          ? t("home.setup.businessDone", { name, currency: t(`currencies.${currency}`, 2), zone: zoneWords(zone) })
          : t("home.setup.businessTodo"),
        go: t("home.setup.businessGo"),
        to: { name: "admin-settings-general" },
      },
      {
        key: "payments",
        title: t("home.setup.payments"),
        done: setup.payments,
        detail: !setup.payments
          ? t(setup.keys ? "home.setup.paymentsKeys" : "home.setup.paymentsTodo")
          : setup.provider === "dev"
            ? t("home.setup.paymentsDev")
            : connected(setup),
        go: t(setup.keys ? "home.setup.paymentsFinish" : "home.setup.paymentsGo"),
        to: { name: "admin-settings-payments" },
      },
      {
        key: "mail",
        title: t("home.setup.mail"),
        done: setup.mail,
        detail: setup.mail
          ? t(setup.tested ? "home.setup.mailTested" : "home.setup.mailDone", { from: setup.from })
          : t("home.setup.mailTodo"),
        go: t("home.setup.mailGo"),
        to: { name: "admin-settings-mail" },
      },
      {
        key: "customers",
        title: t("home.setup.customers"),
        done: setup.customers > 0,
        detail: setup.customers > 0 ? t("home.setup.customersDone", setup.customers) : t("home.setup.customersTodo"),
        go: t("home.setup.customersGo"),
        to: { name: "admin-settings-data-import" },
      },
      {
        key: "team",
        title: t("home.setup.team"),
        done: team,
        detail: team ? t("home.setup.teamDone", { count: setup.team }) : t("home.setup.teamTodo"),
        go: t("home.setup.teamGo"),
        to: { name: "admin-settings-team" },
      },
    ];
  });
  const done = computed(() => steps.value.filter((s) => s.done).length);
  const shown = computed(
    () => done.value < steps.value.length && steps.value.every((s) => session.can(PERMISSION[s.key])),
  );
  return { steps, done, stripe, shown };
}
