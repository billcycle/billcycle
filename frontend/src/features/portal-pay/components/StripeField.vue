<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import inter400 from "@fontsource/inter/files/inter-latin-400-normal.woff2?url";
import inter600 from "@fontsource/inter/files/inter-latin-600-normal.woff2?url";
import more400 from "@fontsource/inter/files/inter-latin-ext-400-normal.woff2?url";
import more600 from "@fontsource/inter/files/inter-latin-ext-600-normal.woff2?url";
import { onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import type { PayMethod } from "@/features/portal-pay/api";
import {
  stripeFor,
  type Appearance,
  type ElementsOptions,
  type FontSource,
  type PaymentElement,
  type Stripe,
  type StripeElements,
} from "@/features/portal-pay/stripe";
import { stripeLocale } from "@/features/portal-pay/stripeLocale";

// A way to pay under Stripe (method): Stripe's Payment Element, which draws a card's number, expiry, security code,
// country and postcode, or has the customer sign in to their bank and choose a US bank account, in frames of Stripe's,
// so that the details go from the customer's browser to Stripe and never reach BillCycle. It is opened without a
// payment made first (Stripe's deferred intent): the page pays with the confirmation token it makes of the card or the
// account (token()), which the server makes the payment with, so the field is told only what is to be paid, which a
// bank's approval of a card payment shows.
//
// Each field offers its one way: the ways to pay are the page's own tabs over it (PayElement), each with a field of
// its own, and the server makes a payment for the one way its token was made for. A bank account is taken only once
// the customer has signed in to their bank through Stripe, as the server asks for it (verified at once): one checked by
// small deposits would wait days for the customer to type their amounts in, which nothing in BillCycle asks them to
// do, so Stripe leaves typing the account's numbers out.
//
// The card's field offers Apple Pay and Google Pay beside it, in tabs of Stripe's own, to a customer whose device and
// browser have a card in either, once Stripe has this address registered, which the server sees to
// (services/payments/connect). What either pays with is a card's token like any other, for the same fee. A field that
// saves a card offers neither: the number a device pays with in a card's place is that device's, and can stop working
// once it is replaced, which autopay would find out when a payment is due. Link, a way to pay of its own, is left out.
//
// A field that saves the card or the account (saving) is opened with nothing to pay, as Payment methods saves one: the
// token it makes is what the server saves it with, and Stripe's field then says itself that the business may charge
// it later.
//
// It is drawn in the page's colours, read from the palette where it is, as Stripe's frames cannot read the page's
// styles, and drawn again when the colour mode changes.
const props = withDefaults(
  defineProps<{
    method: PayMethod;
    publishableKey: string;
    // What is to be paid, in minor units of currency, the fee included; nothing when saving.
    amount: number;
    currency: string;
    saving?: boolean;
  }>(),
  { saving: false },
);
const { t, locale } = useI18n();

// opening: Stripe.js is loading. open: Stripe draws the field, ready once it has. unavailable: Stripe.js or the field
// could not be loaded.
const state = ref<"opening" | "open" | "unavailable">("opening");
const ready = ref(false);
// What went wrong making a token, other than what Stripe marks beside the card or the account itself.
const said = ref("");
const host = useTemplateRef<HTMLDivElement>("host");
let stripe: Stripe | null = null;
let elements: StripeElements | null = null;
let element: PaymentElement | null = null;
let modes: MutationObserver | null = null;
let gone = false;

// Stripe's colours, by the palette's custom property each is read from (styles/_brand.scss), which holds the colour
// as #rrggbb in either mode, as Stripe wants its colours.
const colours = {
  colorPrimary: "--bc-accent",
  colorBackground: "--bc-surface",
  colorText: "--bc-fg",
  colorTextSecondary: "--bc-muted",
  colorTextPlaceholder: "--bc-muted",
  colorDanger: "--bc-danger",
} as const;

// faded is colour, #rrggbb, at opacity: the focus ring's, as the page's own fields draw it.
function faded(colour: string, opacity: number): string {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(colour);
  if (!m) {
    return colour;
  }
  const [r, g, b] = m.slice(1).map((h) => parseInt(h, 16));
  return `rgba(${r}, ${g}, ${b}, ${opacity})`;
}

// appearance is the field drawn as the page's own fields are, in the colour mode where it is: Bootstrap's form-control
// and form-label as the theme sets them (styles/_variables.scss), on Stripe's own theme for the mode. The card's
// numbers are typed at 16px, which Stripe asks for so that a phone does not zoom in on the field, and its boxes are
// as tall as the page's.
function appearance(): Appearance {
  const at = host.value ?? document.documentElement;
  const css = getComputedStyle(at);
  const read = (property: string): string => css.getPropertyValue(property).trim();
  const variables: Record<string, string> = {
    fontFamily: getComputedStyle(document.body).fontFamily,
    fontSizeBase: "16px",
    borderRadius: "8px",
  };
  for (const [variable, property] of Object.entries(colours)) {
    const colour = read(property);
    if (colour) {
      variables[variable] = colour;
    }
  }
  const dark = at.closest("[data-bs-theme]")?.getAttribute("data-bs-theme") === "dark";
  return {
    theme: dark ? "night" : "stripe",
    labels: "above",
    variables,
    rules: {
      ".Input": {
        border: `1px solid ${read("--bc-border")}`,
        boxShadow: "none",
        padding: "8px 12px",
        lineHeight: "1.4",
      },
      ".Input:focus": {
        border: `1px solid ${read("--bc-accent")}`,
        boxShadow: `0 0 0 0.2rem ${faded(read("--bc-accent"), 0.35)}`,
      },
      ".Input--invalid": { border: `1px solid ${read("--bc-danger")}`, boxShadow: "none" },
      ".Label": { fontSize: "14px", fontWeight: "600" },
      ".Error": { fontSize: "13px" },
      // The tabs Stripe draws once it offers a wallet beside the card, as the page's own over them (.bc-paytab). The
      // chosen one's words and icon are given their colour too, as Stripe's night theme has them dark, for a tab filled
      // with the accent.
      ".Tab": { border: `1px solid ${read("--bc-border")}`, boxShadow: "none" },
      ".Tab--selected": {
        backgroundColor: read("--bc-accent-wash"),
        border: `1px solid ${read("--bc-accent")}`,
        boxShadow: `0 0 0 1px ${read("--bc-accent")}`,
      },
      ".TabLabel": { fontSize: "13px", fontWeight: "600" },
      ".TabLabel--selected": { color: read("--bc-accent") },
      ".TabIcon--selected": { fill: read("--bc-accent") },
    },
  };
}

// fonts are the page's own Inter, in the weights the field draws in (what is typed at 400, the labels at 600), as the
// files the page's styles load (styles/_fonts.scss). A frame of Stripe's cannot use a typeface the page has loaded, so
// without them the field drew in Inter only on a computer with Inter installed, and in another face everywhere else.
// Polish needs the letters past the latin ones, which a frame fetches once it has a word with one. The server lets other
// origins read these files (api/ui).
function fonts(): FontSource[] {
  const inter = (file: string, weight: string): FontSource => ({
    family: "Inter",
    src: `url(${new URL(file, window.location.href).href})`,
    weight,
  });
  return [
    inter(inter400, "400"),
    inter(inter600, "600"),
    { ...inter(more400, "400"), unicodeRange: "U+0100-02BA" },
    { ...inter(more600, "600"), unicodeRange: "U+0100-02BA" },
  ];
}

function drop(): void {
  modes?.disconnect();
  modes = null;
  element?.destroy();
  element = null;
  elements = null;
  stripe = null;
  ready.value = false;
}

async function open(): Promise<void> {
  drop();
  state.value = "opening";
  said.value = "";
  const loaded = await stripeFor(props.publishableKey);
  if (gone) {
    return;
  }
  if (!loaded || !host.value) {
    state.value = "unavailable";
    return;
  }
  state.value = "open";
  stripe = loaded;
  const options: ElementsOptions = props.saving
    ? {
        mode: "setup",
        currency: props.currency.toLowerCase(),
        allowedPaymentMethodTypes: [props.method === "card" ? "card" : "us_bank_account"],
        appearance: appearance(),
        fonts: fonts(),
        locale: stripeLocale(locale.value),
      }
    : {
        mode: "payment",
        // Stripe wants something to be paid; until there is, Pay is off, and the field is told once there is.
        amount: Math.max(props.amount, 1),
        currency: props.currency.toLowerCase(),
        allowedPaymentMethodTypes: [props.method === "card" ? "card" : "us_bank_account"],
        appearance: appearance(),
        fonts: fonts(),
        locale: stripeLocale(locale.value),
      };
  if (props.method === "bank_account") {
    // As the server makes the payment or saves the account, which Stripe checks against what the field was opened with.
    options.paymentMethodOptions = { us_bank_account: { verification_method: "instant" } };
  }
  elements = loaded.elements(options);
  // Tabs, as the page's own over it are, which Stripe leaves out for a field offering one way: the card's form or the
  // bank's alone, under the page's tab for it, rather than in a box of its own headed with the way again. With a
  // wallet to offer there is a tab for each, in the order Stripe finds the customer best served by.
  const wallet = props.method === "card" && !props.saving ? "auto" : "never";
  element = elements.create("payment", {
    layout: "tabs",
    wallets: { applePay: wallet, googlePay: wallet, link: "never" },
  });
  element.on("ready", () => {
    ready.value = true;
  });
  element.on("loaderror", () => {
    state.value = "unavailable";
    ready.value = false;
  });
  element.mount(host.value);
  // The colour mode is the page's, set on it by the theme store (stores/theme.ts), and the field follows it.
  modes = new MutationObserver(() => elements?.update({ appearance: appearance() }));
  modes.observe(document.documentElement, { attributes: true, attributeFilter: ["data-bs-theme"] });
}

// What is to be paid changes with what is ticked, the part typed and the way chosen, and a bank's approval says it. A
// field that saves has nothing to pay.
watch(
  () => [props.amount, props.currency] as const,
  ([amount, currency]) => {
    if (elements && amount > 0 && !props.saving) {
      elements.update({ amount, currency: currency.toLowerCase() });
    }
  },
);

// token is the confirmation token Stripe makes of the card as typed, or of the account chosen, which the page pays
// with; or null when there is none to give, and why has been said: by Stripe, in the field, for what is typed wrong or
// left out, and under the field for anything else. A wallet chosen opens its own sheet as Stripe is asked (submit),
// showing what is to be paid. A browser lets it open only as the answer to the customer's own press of Pay, so nothing
// is waited for before asking.
async function token(): Promise<string | null> {
  said.value = "";
  if (!stripe || !elements || !ready.value) {
    said.value = t(`stripeField.notReady.${props.method}`);
    return null;
  }
  const submitted = await elements.submit();
  if (submitted.error) {
    if (submitted.error.type !== "validation_error") {
      said.value = submitted.error.message || t(`stripeField.unchecked.${props.method}`);
    }
    return null;
  }
  const made = await stripe.createConfirmationToken({ elements });
  if (!made.confirmationToken) {
    said.value = made.error?.message || t(`stripeField.unchecked.${props.method}`);
    return null;
  }
  return made.confirmationToken.id;
}

onMounted(() => void open());
onBeforeUnmount(() => {
  gone = true;
  drop();
});

defineExpose({ token, ready });
</script>

<template>
  <div>
    <div
      v-if="state === 'opening'"
      class="d-flex align-items-center gap-2 small text-body-secondary py-2"
      role="status"
    >
      <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t(`stripeField.opening.${method}`) }}
    </div>
    <div
      v-else-if="state === 'unavailable'"
      class="alert alert-danger d-flex gap-2 align-items-start mb-0"
      role="alert"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t(`stripeField.unreachable.${method}`) }}</div>
      <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="open">
        {{ t("portal.tryAgain") }}
      </button>
    </div>
    <!-- Stripe draws the field in here, in frames of its own. -->
    <div v-show="state === 'open'" ref="host"></div>
    <div v-if="said" class="text-danger small mt-2" role="alert">{{ said }}</div>
  </div>
</template>
