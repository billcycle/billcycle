<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getAutopay, type ChargeOn } from "@/features/portal-autopay/api";
import AgreedWords from "@/features/portal-autopay/components/AgreedWords.vue";
import { CHARGE_ONS, useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { getMethods, removeMethod } from "@/features/portal-methods/api";
import MethodNotes from "@/features/portal-methods/components/MethodNotes.vue";
import SavedMethodRow from "@/features/portal-methods/components/SavedMethodRow.vue";
import { useSaveMethod } from "@/features/portal-methods/composables/useSaveMethod";
import { notSaved } from "@/features/portal-methods/declined";
import type { PayMethod, SavedMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { lastDay, wayOf } from "@/features/portal-pay/saved";
import { getSubscriptions } from "@/features/portal-subscriptions/api";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { longDay, monthAndYear } from "@/utils/dates";
import { cardFee, feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// The cards and bank accounts the customer saved, as the drawing's portal-methods has them: the Saved card, each one
// with Replace and Remove, the one autopay charges chipped Autopay, saying which subscriptions it pays, and kept from
// removal until autopay moves; the buttons that add a card or a bank account, as Settings › Payments offers them; the
// nudge to a bank account, while one can be saved, none is, and card fees were paid this year; and Good to know.
// PayPal is not built yet, and with it wait PayPal's button and its states. Over the list, the card autopay charges that
// runs out before autopay next charges it is said in amber, with the day, the amount and what for, and Replace card.
//
// Add a card and Add a bank account open the window one is saved in, with the ways as Stripe's Payment Element draws
// them (PayElement, opened to save): Stripe's own fields under Stripe, and BillCycle's under the development stand-in.
// Replace opens it to save one in the place of another, which is removed once the new one is saved. Nothing is
// charged. Use it for autopay, under the field, saves it for autopay to charge, in the words the customer agrees to,
// which follow the way and the day: on while autopay is on, moving it, or while it is off and a subscription would
// have it pay, turning it on, with the day it charges to choose (the drawing's window for a PayPal account); off at
// first when replacing one autopay does not charge, so that replacing leaves autopay where it was. A way autopay may
// not charge (a bank account, while Settings › Autopay keeps to cards) has no switch. A card the bank wants approved opens the bank's window (Stripe's, or the stand-in's DevBankWindow), with
// the page's own put away while it is open, as Bootstrap's hold on the keyboard would keep the customer from answering
// their bank; a bank whose approval is a page of its own sends the customer back here with Stripe's setup_intent, which
// is asked after as the page opens. One not saved is said in the window, which comes back to say it.
//
// Remove removes at once, and says so, as only the customer saves one again. Staff viewing the portal as the
// customer's contact sees it see the page as the customer would, with every button off, as the strip over the page
// says, and the server would refuse the change.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const business = useBusinessStore();
const session = usePortalSessionStore();
const toasts = useToastsStore();
const account = usePortalAccountStore();
const words = usePaymentWords();
const viewing = computed(() => session.me?.viewing != null);
const ids = { ways: useId(), autopay: useId(), when: useId() };

// The page reads what is saved, autopay, and the subscriptions it pays, together.
const load = useLoad(async () => {
  const [methods, autopay, subs] = await Promise.all([getMethods(), getAutopay(), getSubscriptions()]);
  return { methods, autopay, subs };
});
const data = computed(() => load.data.value?.methods);
const auto = computed(() => load.data.value?.autopay ?? null);
const autopayWords = useAutopayWords();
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
// atStake is the card autopay charges, when it runs out before autopay next charges it, and that charge: the soonest
// invoice of the subscriptions it pays, on the day it charges each, with the card fee, as the account card says it;
// null while there is none, as nothing is at stake.
const atStake = computed(() => {
  const a = auto.value;
  const m = a?.status === "on" ? a.method : null;
  const ends = m ? lastDay(m) : "";
  if (!a || !m || !ends) {
    return null;
  }
  const due = a.charge_on === "due";
  const next = (load.data.value?.subs.subscriptions ?? [])
    .filter((x) => x.charge_itself && (x.status === "active" || x.status === "scheduled") && x.next)
    .map((x) => ({ x, day: due ? x.next!.due_on : x.next!.on }))
    .sort((p, q) => (p.day < q.day ? -1 : p.day > q.day ? 1 : 0))[0];
  if (!next || next.day <= ends) {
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
const bizName = computed(() => business.facts?.name ?? "");
const name = (m: SavedMethod) => words.how(wayOf(m));

// The ways one can be saved now: those Settings › Payments offers, while the payment provider takes them.
const offered = computed<PayMethod[]>(() => (data.value?.ready ? data.value.methods : []));
const feeOn = computed(() => {
  const f = data.value?.card_fee;
  return !!f && (f.percent > 0 || f.fixed > 0);
});
// The card fee as the tabs and the nudge say it: "3%", "2.9% + $0.30".
const feeSaid = computed(() => {
  const d = data.value!;
  return feeTerms(d.card_fee.percent, d.card_fee.fixed, d.currency, locale.value);
});
const nudge = computed(() => {
  const d = data.value;
  return (
    !!d &&
    feeOn.value &&
    d.card_fees > 0 &&
    offered.value.includes("bank_account") &&
    !d.saved.some((m) => m.method === "bank_account")
  );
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
// the server sent in place of those the window had, once they had changed.
const forAutopay = ref(false);
const day = ref<ChargeOn>("issued");
const shown = ref("");
const autopayOffered = computed(() => {
  const a = auto.value;
  return !!a && !!adding.value && a.kinds.includes(tab.value) && (a.status !== "off" || paying.value.length > 0);
});
const chargeDay = computed<ChargeOn>(() => {
  const a = auto.value;
  return !a || a.status === "on" || a.fixed ? (a?.charge_on ?? "issued") : day.value;
});
const agreeWords = computed(() => shown.value || auto.value?.words[tab.value]?.[chargeDay.value] || "");
const agreeing = computed(() => autopayOffered.value && forAutopay.value);
watch([tab, day, forAutopay], () => (shown.value = ""));
// What the switch says it does: moves autopay, or turns it on for the subscriptions it would pay.
const autopayHelp = computed(() => {
  const a = auto.value;
  if (a?.status === "on" && a.method) {
    return t(`portalMethods.moves.${tab.value}`, { method: name(a.method) });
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
        : t("portalMethods.savedToast", { method: name(m) });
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
  tab.value = offered.value.includes(way) ? way : (offered.value[0] ?? "card");
  adding.value = { replaces };
  const a = auto.value;
  forAutopay.value = !replaces || (a?.status === "on" && a.method?.id === replaces);
  day.value = a?.charge_on ?? "issued";
  shown.value = "";
  dialog.value = true;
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
    toasts.success(t("portalMethods.removedToast", { method: name(m) }));
  } catch (e) {
    // One removed already, from another tab say, is gone all the same, and the list read again shows it.
    if (!isRefusal(e, "not_found")) {
      toasts.error(errorMessage(e));
    }
  }
  await load.load();
  removing.value = 0;
}

// A card approved on the bank's own page comes back with Stripe's setup_intent, and the saved method it replaces, if
// it does (replacing), which the page asks after once it has read what is saved.
onMounted(async () => {
  const setup = route.query.setup_intent;
  const replaces = Number(route.query.replacing) || 0;
  if (typeof setup === "string" && setup) {
    await router.replace({ query: {} });
  }
  await load.load();
  if (typeof setup === "string" && setup) {
    adding.value = { replaces };
    void saving.returned(setup, replaces);
  }
});
</script>

<template>
  <PageHead :title="t('portalMethods.title')" :sub="t('portalMethods.lead')" />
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
    <div v-if="offered.length > 0" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <button
        type="button"
        class="btn btn-sm btn-primary"
        :disabled="viewing"
        @click="add(atStake.method.method, atStake.method.id)"
      >
        {{ t("portalMethods.replaceCard") }}
      </button>
    </div>
  </div>
  <div v-if="data" class="vstack gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalMethods.saved") }}</h2>
          <p class="bc-sub">
            {{ bizName ? t("portalMethods.savedSub", { business: bizName }) : t("portalMethods.savedSubNoName") }}
          </p>
        </div>
      </div>
      <div class="card-body">
        <div v-if="data.saved.length > 0" class="d-grid gap-2">
          <SavedMethodRow
            v-for="m in data.saved"
            :key="m.id"
            :method="m"
            :replaceable="offered.length > 0"
            :off="viewing || removing !== 0"
            :removing="removing === m.id"
            :autopay="charges(m)"
            :pays="pays"
            @replace="add(m.method, m.id)"
            @remove="remove(m)"
          />
        </div>
        <EmptyState v-else :title="t('portalMethods.nothing')" :level="3">{{
          t("portalMethods.nothingSub")
        }}</EmptyState>
        <div v-if="offered.length > 0" class="d-flex flex-wrap gap-2 mt-3">
          <button
            v-if="offered.includes('card')"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="add('card')"
          >
            <i class="bi bi-credit-card" aria-hidden="true"></i>{{ t("portalMethods.addCard") }}
          </button>
          <button
            v-if="offered.includes('bank_account')"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="viewing"
            @click="add('bank_account')"
          >
            <i class="bi bi-bank" aria-hidden="true"></i>{{ t("portalMethods.addBank") }}
          </button>
        </div>
        <p v-else class="small text-body-secondary mt-3 mb-0">
          {{ bizName ? t("portalMethods.notOnline", { business: bizName }) : t("portalMethods.notOnlineNoName") }}
        </p>
      </div>
    </div>
    <div v-if="nudge" class="card">
      <div class="card-body d-flex align-items-start gap-3">
        <span class="bc-org"><i class="bi bi-bank" aria-hidden="true"></i></span>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ t("portalMethods.skipFee") }}</div>
          <p class="small text-body-secondary mb-0">
            {{ t("portalMethods.skipFeeSays", { fees: money(data.card_fees, data.currency, locale), fee: feeSaid }) }}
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
    <MethodNotes :business="bizName" :bank="offered.includes('bank_account')" />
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
        :methods="offered"
        :fee="feeOn ? feeSaid : ''"
        :provider="data.provider"
        :publishable-key="data.publishable_key"
        :amount="0"
        :currency="data.currency"
        :labelledby="ids.ways"
        saving
      />
      <template v-if="autopayOffered && auto">
        <div class="form-check form-switch mt-3">
          <input
            :id="ids.autopay"
            v-model="forAutopay"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :aria-describedby="`${ids.autopay}-help`"
          />
          <label class="form-check-label" :for="ids.autopay">{{ t("portalMethods.useForAutopay") }}</label>
          <div :id="`${ids.autopay}-help`" class="form-text mt-0">{{ autopayHelp }}</div>
        </div>
        <template v-if="forAutopay">
          <fieldset v-if="auto.status !== 'on'" class="mt-3">
            <legend class="form-label fs-6">{{ t("portalAutopay.when") }}</legend>
            <p v-if="auto.fixed" class="small mb-0">
              {{
                bizName
                  ? t(`portalAutopay.fixed.${auto.charge_on}`, { business: bizName })
                  : t(`portalAutopay.fixedNoName.${auto.charge_on}`)
              }}
            </p>
            <div v-else class="small">
              <div v-for="d in CHARGE_ONS" :key="d" class="form-check">
                <input :id="`${ids.when}-${d}`" v-model="day" class="form-check-input" type="radio" :value="d" />
                <label class="form-check-label" :for="`${ids.when}-${d}`">
                  {{ autopayWords.choice(d, soonest?.next ?? null, soonest?.status === "scheduled", today).label
                  }}<span v-if="soonest?.next" class="text-body-secondary text-nowrap">
                    ·
                    {{ autopayWords.choice(d, soonest.next, soonest.status === "scheduled", today).when }}</span
                  >
                </label>
              </div>
            </div>
          </fieldset>
          <div
            class="border rounded-3 bg-body-tertiary p-3 small"
            :class="auto.status === 'on' ? 'mt-2' : 'mt-3'"
            data-test="agree"
          >
            <div class="fw-semibold mb-1">
              <i class="bi bi-shield-check text-success me-1" aria-hidden="true"></i>{{ t("portalAutopay.agree") }}
            </div>
            <AgreedWords :words="agreeWords" />
          </div>
        </template>
      </template>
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
</template>
