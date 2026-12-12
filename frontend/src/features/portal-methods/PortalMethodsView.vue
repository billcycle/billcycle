<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getAutopay, type ChargeOn } from "@/features/portal-autopay/api";
import { getMethods, removeMethod } from "@/features/portal-methods/api";
import ForAutopay from "@/features/portal-methods/components/ForAutopay.vue";
import MethodNotes from "@/features/portal-methods/components/MethodNotes.vue";
import SavedMethodRow from "@/features/portal-methods/components/SavedMethodRow.vue";
import { useSaveMethod } from "@/features/portal-methods/composables/useSaveMethod";
import { useSavePayPal } from "@/features/portal-methods/composables/useSavePayPal";
import { notSaved, payPalNotSaved } from "@/features/portal-methods/declined";
import type { PayMethod, PayWay, SavedMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import PayPalButton from "@/features/portal-pay/components/PayPalButton.vue";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { lastDay, wayOf } from "@/features/portal-pay/saved";
import { getSubscriptions } from "@/features/portal-subscriptions/api";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay, longDay, monthAndYear } from "@/utils/dates";
import { cardFee, feeTerms, payPalFee } from "@/utils/fees";
import { money } from "@/utils/money";
import { sentences } from "@/utils/lists";

// The cards, bank accounts and PayPal account the customer saved, as the drawing's portal-methods has them: the Saved
// card, each card and bank account with Replace and Remove and a PayPal account with Remove alone, the one autopay
// charges chipped Autopay, saying which subscriptions it pays, and kept from removal until autopay moves; the buttons
// that add a card, a bank account or a PayPal account, as Settings › Payments offers them, the last left out once one
// is saved, as one is saved at most; the nudge to a bank account, while one can be saved, none is, and card fees or
// PayPal's were paid this year, for whichever came to more; and Good to know. PayPal is spoken of, from the page's lead
// on, while a PayPal account can be saved or one is. Over the list, the card autopay charges that runs out before
// autopay next charges it is said in amber, with the day, the amount and what for, and Replace card, while the window
// it opens can save a card or a bank account.
//
// Add a card and Add a bank account open the window one is saved in, with the ways as Stripe's Payment Element draws
// them (PayElement, opened to save): Stripe's own fields under Stripe, and BillCycle's under the development stand-in,
// saying nothing of fees to a customer whose processing fees are waived. Replace opens it to save one in the place of
// another, which is removed once the new one is saved. Nothing is
// charged. Use it for autopay, under the field (ForAutopay), saves it for autopay to charge, in the words the customer agrees to,
// which follow the way and the day: on while autopay is on, moving it, or while it is off and a subscription would
// have it pay, turning it on, with the day it charges to choose (the drawing's window for a PayPal account); off at
// first when replacing one autopay does not charge, so that replacing leaves autopay where it was. A way autopay may
// not charge (a bank account, while Settings › Autopay keeps to cards), or any while Settings › Customer portal has
// autopay turned off, has no switch. A card the bank wants approved opens the bank's window (Stripe's, or the stand-in's DevBankWindow), with
// the page's own put away while it is open, as Bootstrap's hold on the keyboard would keep the customer from answering
// their bank; a bank whose approval is a page of its own sends the customer back here with Stripe's setup_intent, which
// is asked after as the page opens. One not saved is said in the window, which comes back to say it.
//
// Add a PayPal account opens a window of its own, as the drawing's, which says what PayPal's page asks, with Use it
// for autopay as the field's window has it, while autopay may charge a PayPal account, and PayPal's button, which goes
// there (useSavePayPal) with what was agreed to, the window's words saying "opens" where the drawing says "opens in a
// window", as PayPal's page takes the tab's place. PayPal sends the customer back here with the saving's reference
// (?saving=), which the page asks after once it has read what is saved, and says the account saved, and that autopay
// charges it when it does; or, given up on PayPal's page (cancelled=1), or not saved, opens the window again saying
// so. Words that changed meanwhile are said so, and the page is read again for the words as they are now.
//
// While Settings › Customer portal has saving turned off, nothing new is saved: Add, Replace, the nudge and the amber
// line's Replace card are left out, and the Saved card says whom to write to instead. What is saved stays, and Remove
// still removes it.
//
// Remove removes at once, and says so, as only the customer saves one again. Staff viewing the portal as the
// customer's contact sees it see the page as the customer would, with every button off, as the strip over the page
// says, and the server would refuse the change.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const business = useBusinessStore();
const session = usePortalSessionStore();
const toasts = usePageToasts();
const account = usePortalAccountStore();
const words = usePaymentWords();
const viewing = computed(() => session.me?.viewing != null);
const ids = { ways: useId() };

// The page reads what is saved, autopay, and the subscriptions it pays, together.
const load = useLoad(async () => {
  const [methods, autopay, subs] = await Promise.all([getMethods(), getAutopay(), getSubscriptions()]);
  return { methods, autopay, subs };
});
const data = computed(() => load.data.value?.methods);
const auto = computed(() => load.data.value?.autopay ?? null);
// paying are the subscriptions autopay pays, or would: while it is on or paused, those that charge themselves, as staff
// may have taken one off it; while it is off, those that have not ended, as turning it on has each of them charge
// itself. pays names them: "Website care and Hosting". next is the soonest invoice among them, which the day autopay
// charges is shown with.
const paying = computed(() => {
  const on = auto.value !== null && auto.value.status !== "off";
  return (load.data.value?.subs.subscriptions ?? []).filter((x) => x.status !== "ended" && (!on || x.charge_itself));
});
const pays = computed(() =>
  new Intl.ListFormat(locale.value, { type: "conjunction" }).format(paying.value.map((x) => x.name)),
);
const soonest = computed(
  () =>
    paying.value
      .filter((x) => x.next)
      .sort((x, y) => (x.next!.on < y.next!.on ? -1 : x.next!.on > y.next!.on ? 1 : 0))[0] ?? null,
);
const today = computed(() => load.data.value?.subs.today ?? "");
// coming is autopay's next charge while it is on: the soonest invoice of the subscriptions it pays, on the day it
// charges each; null while none is coming.
const coming = computed(() => {
  const a = auto.value;
  if (a?.status !== "on") {
    return null;
  }
  const due = a.charge_on === "due";
  return (
    (load.data.value?.subs.subscriptions ?? [])
      .filter((x) => x.charge_itself && (x.status === "active" || x.status === "scheduled") && x.next)
      .map((x) => ({ x, day: due ? x.next!.due_on : x.next!.on }))
      .sort((p, q) => (p.day < q.day ? -1 : p.day > q.day ? 1 : 0))[0] ?? null
  );
});
// atStake is the card autopay charges, when it runs out before autopay next charges it, and that charge, with the card
// fee, as the account card says it; null while there is none, as nothing is at stake.
const atStake = computed(() => {
  const a = auto.value;
  const m = a?.status === "on" ? a.method : null;
  const ends = m ? lastDay(m) : "";
  const next = coming.value;
  if (!a || !m || !ends || !next || next.day <= ends) {
    return null;
  }
  const total = next.x.next!.total;
  const fee = cardFee(a.card_fee.percent, a.card_fee.fixed, total);
  const said = {
    day: longDay(next.day),
    amount: money(total + fee, next.x.currency, locale.value),
    subscription: next.x.name,
  };
  return {
    method: m,
    title: t("portalMethods.endsFirst", { method: name(m), month: monthAndYear(ends, "long") }),
    more: fee > 0 ? t("portalMethods.endsFirstFee", said) : t("portalMethods.endsFirstMore", said),
  };
});
const charges = (m: SavedMethod) => auto.value?.status === "on" && auto.value.method?.id === m.id;
// palNext is what the PayPal account autopay charges says under its address, as the drawing's PayPal on autopay has it:
// what autopay pays, and its next charge, with PayPal's fee: "Pays Website & booking · next $269.10 on Jan 1, 2027,
// with the 3.5% fee".
const palNext = computed(() => {
  const a = auto.value;
  const next = coming.value;
  if (!a || !pays.value) {
    return "";
  }
  if (!next) {
    return t("portalMethods.paysLine", { pays: pays.value });
  }
  const total = next.x.next!.total;
  const { percent, fixed } = a.paypal_fee;
  const fee = payPalFee(percent, fixed, total);
  const said = {
    pays: pays.value,
    amount: money(total + fee, next.x.currency, locale.value),
    day: calendarDay(next.day, today.value),
  };
  return fee > 0
    ? t("portalMethods.payPalPaysFee", { ...said, fee: feeTerms(percent, fixed, next.x.currency, locale.value) })
    : t("portalMethods.payPalPays", said);
});
const bizName = computed(() => business.facts?.name ?? "");
const name = (m: SavedMethod) => words.how(wayOf(m));
// A saved one as a toast names it: "Visa ••4242", or "Your PayPal account".
const toastName = (m: SavedMethod) => (m.method === "paypal" ? t("portalMethods.yourPayPal") : name(m));

// The ways one can be saved now: those Settings › Payments offers, a card and a bank account while the payment
// provider takes them, and PayPal, which the server offers only while a PayPal account can be saved; and those the
// window's field saves, all but PayPal.
const offered = computed<PayWay[]>(() => {
  const d = data.value;
  return d ? d.methods.filter((m) => m === "paypal" || d.ready) : [];
});
const fieldOffered = computed(() => offered.value.filter((m): m is PayMethod => m !== "paypal"));
// The PayPal account saved, null for none; another is added only while none is.
const payPalSaved = computed(() => data.value?.saved.find((m) => m.method === "paypal") ?? null);
const addPayPal = computed(() => offered.value.includes("paypal") && !payPalSaved.value);
// Whether the page speaks of PayPal accounts: while one can be saved, or one is.
const withPayPal = computed(() => offered.value.includes("paypal") || payPalSaved.value !== null);
const feeOn = computed(() => {
  const f = data.value?.card_fee;
  return !!f && (f.percent > 0 || f.fixed > 0);
});
// The card fee as the tabs and the nudge say it: "3%", "2.9% + $0.30"; and PayPal's, while it has one.
const feeSaid = computed(() => {
  const d = data.value!;
  return feeTerms(d.card_fee.percent, d.card_fee.fixed, d.currency, locale.value);
});
const palFeeSaid = computed(() => {
  const f = data.value?.paypal_fee;
  return f && (f.percent > 0 || f.fixed > 0) ? feeTerms(f.percent, f.fixed, data.value!.currency, locale.value) : "";
});
// The nudge to a bank account, while one can be saved and none is: for the card fees paid this year, or PayPal's,
// whichever came to more, while that fee is still taken; null for none. While autopay charges a card or a PayPal
// account and may charge a bank account, it says autopay can use one instead, as the drawing's do.
const nudge = computed(() => {
  const d = data.value;
  if (
    !d ||
    !business.portal.save_methods ||
    !offered.value.includes("bank_account") ||
    d.saved.some((m) => m.method === "bank_account")
  ) {
    return null;
  }
  const card = feeOn.value ? d.card_fees : 0;
  const pal = palFeeSaid.value ? d.paypal_fees : 0;
  if (card <= 0 && pal <= 0) {
    return null;
  }
  const a = auto.value;
  const then = a?.status === "on" && !!a.method && a.kinds.includes("bank_account") ? "Autopay" : "";
  return pal > card
    ? {
        title: t("portalMethods.skipPayPalFee"),
        says: t(`portalMethods.skipPayPalFeeSays${then}`, {
          fees: money(pal, d.currency, locale.value),
          fee: palFeeSaid.value,
        }),
      }
    : {
        title: t("portalMethods.skipFee"),
        says: t(`portalMethods.skipFeeSays${then}`, {
          fees: money(card, d.currency, locale.value),
          fee: feeSaid.value,
        }),
      };
});
// The page's lead and the Saved card's line, PayPal accounts among what is kept while the page speaks of them.
const lead = computed(() => (withPayPal.value ? t("portalMethods.leadPayPal") : t("portalMethods.lead")));
const savedSub = computed(() => {
  const key = withPayPal.value ? "savedSubPayPal" : "savedSub";
  return bizName.value ? t(`portalMethods.${key}`, { business: bizName.value }) : t(`portalMethods.${key}NoName`);
});
const addable = computed(() => business.portal.save_methods && (fieldOffered.value.length > 0 || addPayPal.value));
// What the empty list says: that each invoice waits to be paid; and, while autopay is offered and has a subscription to
// pay, that a way saved lets autopay pay its invoices, as the drawing's does, or else that one saved pays next time
// without its details given again.
const nothingSaid = computed(() => {
  if (business.portal.autopay && (auto.value?.kinds.length ?? 0) > 0 && paying.value.length > 0) {
    return t("portalMethods.nothingSubAutopay", paying.value.length);
  }
  return withPayPal.value ? t("portalMethods.nothingSubPayPal") : t("portalMethods.nothingSub");
});

// ---- the window one is saved in
// adding is what the window is open for: the saved method the one saved takes the place of, 0 for none; null while it
// is closed, when the field in it is gone with what was typed.
const adding = ref<{ replaces: number } | null>(null);
const replacing = computed(() => data.value?.saved.find((m) => m.id === adding.value?.replaces) ?? null);
const tab = ref<PayMethod>("card");
const dialog = ref(false);
const bankOpen = ref(false);
// The window is away while the bank's is over the page, and comes back unless the card is saved.
let away = false;
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");

// ---- for autopay
// forAutopay is the switch; day, the day autopay is to charge, while it is not on, which is chosen; shown, the words
// the server sent in place of those the window had, once they had changed. The windows share them, as one is open at a
// time: the field's, which saves the way of its tab, and PayPal's (way).
const forAutopay = ref(false);
const day = ref<ChargeOn>("issued");
const shown = ref("");
const payPalOpen = ref(false);
const way = computed<PayWay>(() => (payPalOpen.value ? "paypal" : tab.value));
const autopayOffered = computed(() => {
  const a = auto.value;
  return (
    !!a &&
    business.portal.autopay &&
    (payPalOpen.value || !!adding.value) &&
    a.kinds.includes(way.value) &&
    (a.status !== "off" || paying.value.length > 0)
  );
});
const chargeDay = computed<ChargeOn>(() => {
  const a = auto.value;
  return !a || a.status === "on" || a.fixed ? (a?.charge_on ?? "issued") : day.value;
});
const agreeWords = computed(() => shown.value || auto.value?.words[way.value]?.[chargeDay.value] || "");
const agreeing = computed(() => autopayOffered.value && forAutopay.value);
watch([tab, day, forAutopay], () => (shown.value = ""));
// forNew sets the switch and the day as a window opens to save another: on, unless it replaces one autopay does not
// charge, so that replacing leaves autopay where it was.
function forNew(on: boolean): void {
  forAutopay.value = on;
  day.value = auto.value?.charge_on ?? "issued";
  shown.value = "";
}
// What the switch says it does: moves autopay, or turns it on for the subscriptions it would pay.
const autopayHelp = computed(() => {
  const a = auto.value;
  if (a?.status === "on" && a.method) {
    return t(`portalMethods.moves.${way.value}`, { method: name(a.method) });
  }
  const subscriptions = pays.value || t("portalMethods.yourSubscriptions");
  const next = soonest.value?.next;
  return next
    ? t("portalMethods.paysFrom", { subscriptions, day: longDay(next.on) })
    : t("portalMethods.paysEach", { subscriptions });
});

const saving = useSaveMethod(
  {
    saved: async (m, replaces, agreed) => {
      const old = data.value?.saved.find((s) => s.id === replaces);
      const open = dialog.value;
      away = false;
      dialog.value = false;
      if (!open) {
        adding.value = null;
      }
      const said = old
        ? t("portalMethods.replacedToast", { method: name(m), old: name(old) })
        : t("portalMethods.savedToast", { method: toastName(m) });
      // The one autopay charged, replaced by one not agreed to, leaves autopay waiting for another.
      const then = agreed
        ? t("portalMethods.autopayToast")
        : old && charges(old)
          ? t("portalMethods.autopayWaits")
          : "";
      toasts.success(then ? `${said} ${then}` : said);
      if (then) {
        void account.loadAutopay();
      }
      await load.load();
    },
    changed: () => load.load(),
    away: () => {
      away = true;
      dialog.value = false;
    },
    back: () => {
      if (adding.value) {
        away = false;
        dialog.value = true;
      }
    },
    wordsChanged: (now) => {
      if (now) {
        shown.value = now;
      }
    },
    seen: () => dialog.value,
  },
  () => (data.value?.provider === "stripe" ? data.value.publishable_key : ""),
);
watch(saving.waiting, (w) => (bankOpen.value = !!w));
watch(saving.declined, (code) => {
  if (code && code !== NOT_APPROVED) {
    element.value?.refuse(saving.method.value);
  }
});

// add opens the window to save by way, in the place of the saved method with ID replaces, 0 for none.
function add(way: PayMethod, replaces = 0): void {
  if (viewing.value) {
    return;
  }
  saving.forget();
  tab.value = fieldOffered.value.includes(way) ? way : (fieldOffered.value[0] ?? "card");
  adding.value = { replaces };
  const a = auto.value;
  forNew(!replaces || (a?.status === "on" && a.method?.id === replaces));
  dialog.value = true;
}

// replace opens the window to save another card or bank account in the place of m. A PayPal account is never replaced,
// as one is saved at most: it is removed, and another added.
function replace(m: SavedMethod): void {
  if (m.method !== "paypal") {
    add(m.method, m.id);
  }
}

// A window closed by the customer forgets what it was open for; one put away for the bank's keeps it.
function closed(): void {
  if (!away) {
    adding.value = null;
    saving.forget();
  }
}

const canSave = computed(
  () => !viewing.value && (element.value?.ready ?? false) && (!agreeing.value || !!agreeWords.value),
);
function saveNow(): void {
  const open = adding.value;
  if (!open || !canSave.value || saving.busy.value) {
    return;
  }
  void saving.save(
    tab.value,
    open.replaces,
    async () => (await element.value?.token()) ?? null,
    agreeing.value ? { charge_on: chargeDay.value, words: agreeWords.value } : undefined,
  );
}
const title = computed(() => {
  if (replacing.value) {
    return t("portalMethods.replaceTitle", { method: name(replacing.value) });
  }
  return tab.value === "card" ? t("portalMethods.addCard") : t("portalMethods.addBank");
});
// The declined alert in the window, its first sentence in bold.
const notSavedSaid = computed(() => notSaved(saving.declined.value, saving.method.value));

// ---- the window a PayPal account is saved from
// Saved, the page is read again, and says whether autopay charges it now: as agreed to before PayPal's page, which the
// server kept with the saving.
const savingPal = useSavePayPal({
  saved: async (m) => {
    payPalOpen.value = false;
    await load.load();
    const said = t("portalMethods.savedToast", { method: toastName(m) });
    if (charges(m)) {
      toasts.success(sentences([said, t("portalMethods.autopayToast")]));
      void account.loadAutopay();
    } else {
      toasts.success(said);
    }
  },
  changed: () => load.load(),
  back: () => {
    if (!payPalOpen.value) {
      forNew(true);
      payPalOpen.value = true;
    }
  },
  seen: () => payPalOpen.value,
});
const palNotSavedSaid = computed(() => payPalNotSaved(savingPal.declined.value, fieldOffered.value));
// addPayPalAccount opens the window, as it was first opened: what came of the last try is forgotten.
function addPayPalAccount(): void {
  if (viewing.value) {
    return;
  }
  savingPal.forget();
  forNew(true);
  payPalOpen.value = true;
}
// savePayPal goes to PayPal's page to save the account, with what was agreed to for autopay, when it was.
function savePayPal(): void {
  if (viewing.value || (agreeing.value && !agreeWords.value)) {
    return;
  }
  void savingPal.start(agreeing.value ? { charge_on: chargeDay.value, words: agreeWords.value } : undefined);
}

// ---- removing
// removing is the ID of the saved method being removed, 0 for none.
const removing = ref(0);
async function remove(m: SavedMethod): Promise<void> {
  if (viewing.value || removing.value) {
    return;
  }
  removing.value = m.id;
  try {
    await removeMethod(m.id);
    toasts.success(t("portalMethods.removedToast", { method: toastName(m) }));
  } catch (e) {
    // One removed already, from another tab say, is gone all the same, and the list read again shows it.
    if (!isRefusal(e, "not_found")) {
      toasts.error(errorMessage(e));
    }
  }
  await load.load();
  removing.value = 0;
}

// asked is the way a link from elsewhere in the portal asks the page to open the window to save, by its address:
// ?add=card (Home's first step, Add) or ?add=bank (Add a bank account, from Subscriptions and Payments); undefined for
// none, or for anything else.
function asked(add: unknown): PayMethod | undefined {
  switch (add) {
    case "card":
      return "card";
    case "bank":
      return "bank_account";
  }
  return undefined;
}

// A card approved on the bank's own page comes back with Stripe's setup_intent, and the saved method it replaces, if
// it does (replacing), and a PayPal account with the saving's reference (saving), with cancelled=1 when it was given up
// on PayPal's page; the page asks after either once it has read what is saved. A link asking to add one (asked) opens
// the window to save it once the page has read what can be saved, while one can, as the drawing's links do. Each
// address is put back without its query, so that the page opened again opens as itself.
onMounted(async () => {
  const setup = route.query.setup_intent;
  const replaces = Number(route.query.replacing) || 0;
  const pal = route.query.saving;
  const left = route.query.cancelled === "1";
  const card = typeof setup === "string" && setup !== "";
  const back = typeof pal === "string" && pal !== "";
  const adds = asked(route.query.add);
  if (card || back || adds) {
    await router.replace({ query: {} });
  }
  await load.load();
  if (card) {
    adding.value = { replaces };
    void saving.returned(setup, replaces);
  } else if (back && left) {
    savingPal.cancelled();
  } else if (back) {
    void savingPal.returned(pal);
  } else if (adds && business.portal.save_methods && fieldOffered.value.length > 0) {
    add(adds);
  }
});
</script>

<template>
  <PageHead :title="t('portalMethods.title')" :sub="lead" />
  <div v-if="load.error.value && !data" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <div
    v-if="data && atStake"
    class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-4"
    role="alert"
    data-test="ends-first"
  >
    <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ atStake.title }}</b> {{ atStake.more }}
    </div>
    <div
      v-if="fieldOffered.length > 0 && business.portal.save_methods"
      class="flex-none d-flex flex-wrap gap-2 bc-alert-act"
    >
      <button type="button" class="btn btn-sm btn-primary" :disabled="viewing" @click="add('card', atStake.method.id)">
        {{ t("portalMethods.replaceCard") }}
      </button>
    </div>
  </div>
  <div v-if="data" class="vstack gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalMethods.saved") }}</h2>
          <p class="bc-sub">{{ savedSub }}</p>
        </div>
      </div>
      <div class="card-body">
        <div v-if="data.saved.length > 0" class="d-grid gap-2">
          <SavedMethodRow
            v-for="m in data.saved"
            :key="m.id"
            :method="m"
            :replaceable="fieldOffered.length > 0 && business.portal.save_methods"
            :off="viewing || removing !== 0"
            :removing="removing === m.id"
            :autopay="charges(m)"
            :pays="pays"
            :next="palNext"
            @replace="replace(m)"
            @remove="remove(m)"
          />
        </div>
        <EmptyState v-else :title="t('portalMethods.nothing')" :level="3">{{ nothingSaid }}</EmptyState>
        <div v-if="addable" class="d-flex flex-wrap gap-2 mt-3">
          <button
            v-if="fieldOffered.includes('card')"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="add('card')"
          >
            <i class="bi bi-credit-card" aria-hidden="true"></i>{{ t("portalMethods.addCard") }}
          </button>
          <button
            v-if="fieldOffered.includes('bank_account')"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="add('bank_account')"
          >
            <i class="bi bi-bank" aria-hidden="true"></i>{{ t("portalMethods.addBank") }}
          </button>
          <button
            v-if="addPayPal"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="addPayPalAccount"
          >
            <i class="bi bi-paypal" aria-hidden="true"></i>{{ t("portalMethods.addPayPal") }}
          </button>
        </div>
        <p v-else-if="offered.length === 0" class="small text-body-secondary mt-3 mb-0">
          {{ bizName ? t("portalMethods.notOnline", { business: bizName }) : t("portalMethods.notOnlineNoName") }}
        </p>
        <PortalTurnedOff v-else-if="!business.portal.save_methods" what="save_methods" class="mt-3" />
      </div>
    </div>
    <div v-if="nudge" class="card">
      <div class="card-body d-flex align-items-start gap-3">
        <span class="bc-org"><i class="bi bi-bank" aria-hidden="true"></i></span>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ nudge.title }}</div>
          <p class="small text-body-secondary mb-0">
            {{ nudge.says }}
            <button
              type="button"
              class="btn btn-link btn-sm p-0 align-baseline"
              :disabled="viewing"
              @click="add('bank_account')"
            >
              {{ t("portalMethods.addOne") }}
            </button>
          </p>
        </div>
      </div>
    </div>
    <MethodNotes
      :business="bizName"
      :bank="offered.includes('bank_account')"
      :fees="feeOn || palFeeSaid !== ''"
      :paypal="withPayPal"
      :paypal-fee="palFeeSaid"
    />
  </div>
  <BaseModal v-model:open="dialog" :title="title" @submit="saveNow" @closed="closed">
    <template v-if="adding && data">
      <p v-if="replacing" class="small text-body-secondary">
        {{ t("portalMethods.replaceSays", { method: name(replacing) }) }}
      </p>
      <div v-if="notSavedSaid" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ notSavedSaid.title }}</b> {{ notSavedSaid.rest }}
        </div>
      </div>
      <span :id="ids.ways" class="visually-hidden">{{ t("portalMethods.ways") }}</span>
      <PayElement
        ref="element"
        v-model:method="tab"
        :methods="fieldOffered"
        :fee="feeOn ? feeSaid : ''"
        :fees-off="data.fees_off"
        :provider="data.provider"
        :publishable-key="data.publishable_key"
        :amount="0"
        :currency="data.currency"
        :labelledby="ids.ways"
        saving
      />
      <ForAutopay
        v-if="autopayOffered && auto"
        v-model:on="forAutopay"
        v-model:day="day"
        class="mt-3"
        :autopay="auto"
        :help="autopayHelp"
        :words="agreeWords"
        :next="soonest?.next ?? null"
        :first="soonest?.status === 'scheduled'"
        :today="today"
        :business="bizName"
      />
      <p class="small text-body-secondary mt-3 mb-0">{{ t(`portalMethods.nothingCharged.${tab}`) }}</p>
      <div
        v-if="saving.problem.value"
        class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0"
        role="alert"
      >
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ saving.problem.value }}</div>
      </div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalMethods.cancel") }}
      </button>
      <button
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="!canSave || saving.busy.value"
      >
        <template v-if="saving.busy.value">
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalMethods.savingNow") }}
        </template>
        <template v-else>{{ tab === "card" ? t("portalMethods.saveCard") : t("portalMethods.saveBank") }}</template>
      </button>
    </template>
  </BaseModal>
  <DevBankWindow
    v-if="data?.provider === 'dev'"
    v-model:open="bankOpen"
    saving
    :business="bizName"
    @answer="saving.answer"
  />
  <BaseModal v-if="data" v-model:open="payPalOpen" :title="t('portalMethods.addPayPal')">
    <div v-if="savingPal.left.value" class="alert alert-info d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("portalMethods.leftPayPal") }}</div>
    </div>
    <div v-if="palNotSavedSaid" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ palNotSavedSaid.title }}</b> {{ palNotSavedSaid.rest }}
      </div>
    </div>
    <div v-if="savingPal.problem.value" class="alert alert-danger small d-flex gap-2 align-items-start" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ savingPal.problem.value }}</div>
    </div>
    <p>
      {{ bizName ? t("portalMethods.payPalOpens", { business: bizName }) : t("portalMethods.payPalOpensNoName") }}
    </p>
    <ForAutopay
      v-if="autopayOffered && auto"
      v-model:on="forAutopay"
      v-model:day="day"
      :autopay="auto"
      :help="autopayHelp"
      :words="agreeWords"
      :next="soonest?.next ?? null"
      :first="soonest?.status === 'scheduled'"
      :today="today"
      :business="bizName"
    />
    <div class="d-grid mt-3">
      <PayPalButton
        :label="t('portalMethods.saveWithPayPal')"
        :disabled="viewing || (agreeing && !agreeWords)"
        :busy="savingPal.busy.value"
        @pay="savePayPal"
      />
    </div>
    <p class="small text-body-secondary d-flex gap-2 mt-2 mb-0">
      <i class="bi bi-box-arrow-up-right flex-none mt-1" aria-hidden="true"></i>
      <span>{{
        bizName ? t("portalMethods.payPalBack", { business: bizName }) : t("portalMethods.payPalBackNoName")
      }}</span>
    </p>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalMethods.cancel") }}
      </button>
    </template>
  </BaseModal>
</template>
