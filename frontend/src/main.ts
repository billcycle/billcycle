// SPDX-License-Identifier: Apache-2.0
import { createPinia } from "pinia";
import { createApp } from "vue";

import "@/styles/app.scss";
import "@/styles/accent.scss";

import App from "@/App.vue";
import { i18n } from "@/i18n";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import router from "@/router";
import { useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";
import { useThemeStore } from "@/stores/theme";
import { showBrand } from "@/utils/brand";
import { keepComposing } from "@/utils/composing";
import { reloadForANewBuild } from "@/utils/newBuild";

// Pinia is installed before anything uses a store: the colour mode is applied from its store before the page is
// mounted. None of Bootstrap's JavaScript is loaded yet; each plugin is imported on its own when a page first needs it.
const app = createApp(App).use(createPinia());

useThemeStore().init();
const language = useLanguageStore();
void language.init(true);
// The business's facts, for the feet of pages and the time zone every time is written in, are asked of this page's own
// API; admin's page asks admin's (admin.ts).
// This page wears the business's look: the server writes its accent and icon into the page as it sends it, which
// Vite's dev server does not, so they are written again once the facts come.
const business = useBusinessStore();
business.init("/business", true);
void business.load().then(() => {
  const brand = business.facts?.brand;
  if (brand) {
    showBrand(brand);
  }
});
reloadForANewBuild();
keepComposing();

app.use(i18n).use(router).use(unexpectedErrors);

// The page is mounted once the router has opened the first address: until then every address is the front page, which
// would be drawn for a moment first. A first address that fails to open is mounted all the same, to say so. Opening it
// asked who is signed in, so by then the page's language is known, and it is drawn once its words are here.
void router
  .isReady()
  .catch(() => undefined)
  .then(() => language.settled())
  .then(() => app.mount("#app"));
