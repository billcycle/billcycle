// SPDX-License-Identifier: Apache-2.0
import { createPinia } from "pinia";
import { createApp } from "vue";

import "@/styles/app.scss";

import App from "@/App.vue";
import { i18n } from "@/i18n";
import "@/i18n/admin";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import router from "@/router/admin";
import { useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";
import { useThemeStore } from "@/stores/theme";
import { keepComposing } from "@/utils/composing";
import { reloadForANewBuild } from "@/utils/newBuild";

// Admin's page (admin.html): an application of its own beside the site's (main.ts), started the same way, with admin's
// router in place of the site's. The frame round each page is the same one (App.vue), because each page brings its own
// shell. What both pages load (Vue, the stores, the stylesheet, the fonts) is built once and shared.
const app = createApp(App).use(createPinia());

useThemeStore().init();
const language = useLanguageStore();
void language.init(false);
// The business's facts are asked of admin's own API, and asked for at once: every time on a page is written in the
// business's time zone, which they say, unless whoever is signed in chose another (stores/adminSession.ts).
const business = useBusinessStore();
business.init("/admin/business");
void business.load();
reloadForANewBuild();
keepComposing();

app.use(i18n).use(router).use(unexpectedErrors);

// Mounted once the router has opened the first address, and the words of whoever is signed in are here, as the site's
// page is (main.ts).
void router
  .isReady()
  .catch(() => undefined)
  .then(() => language.settled())
  .then(() => app.mount("#app"));
