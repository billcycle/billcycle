// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type Ref } from "vue";
import { useI18n } from "vue-i18n";
import type { RouteLocationRaw } from "vue-router";

import type { Home } from "@/features/home/api";
import { useAdminSessionStore, type Permission } from "@/stores/adminSession";
import { namedZone } from "@/utils/zones";

// Step is one step of setting BillCycle up, as the first day's list draws it.
export interface Step {
  key: "business" | "payments" | "mail" | "team";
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
  // shown is whether the list is drawn: while a step is left, for somebody who may take every step. Each is taken on a
  // settings page that only an Admin can change all of, so the others see the page without it.
  shown: ComputedRef<boolean>;
}

// The permission that changes what each step sets (services/staff/roles.go).
const PERMISSION: Record<Step["key"], Permission> = {
  business: "settings.billing",
  payments: "settings.providers",
  mail: "settings.providers",
  team: "settings.team",
};

// useSetup is the first day's list of what is left to set up, from what the home page read (null until it has). Only
// the steps that can be taken today are on it; bringing in the customers joins it when BillCycle comes to do it.
//
// Taking payments online is done once Stripe's keys and signing secret are saved, which says the mode the keys are in,
// or at once on a development server, whose stand-in takes them. Keys saved without the signing secret, as setup saves
// them, leave the step to finish in Settings › Payments.
export function useSetup(home: Ref<Home | null>): SetupList {
  const { t } = useI18n();
  const session = useAdminSessionStore();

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
            : t("home.setup.paymentsDone", { mode: t(setup.live ? "home.setup.live" : "home.setup.test") }),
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
  return { steps, done, shown };
}
