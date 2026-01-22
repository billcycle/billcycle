// SPDX-License-Identifier: Apache-2.0
import { createPinia } from "pinia";
import { createApp } from "vue";

import "@/styles/app.scss";

import App from "@/App.vue";
import { i18n } from "@/i18n";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import router from "@/router/admin";
import { useBusinessStore } from "@/stores/business";
import { useThemeStore } from "@/stores/theme";
import { reloadForANewBuild } from "@/utils/newBuild";

// Admin's page (admin.html): an application of its own beside the site's (main.ts), started the same way, with admin's
// router in place of the site's. The frame round each page is the same one (App.vue), because each page brings its own
// shell. What both pages load (Vue, the stores, the stylesheet, the fonts) is built once and shared.
const app = createApp(App).use(createPinia());

useThemeStore().init();
useBusinessStore().init("/admin/business");
reloadForANewBuild();

app.use(i18n).use(router).use(unexpectedErrors);

// Mounted once the router has opened the first address, as the site's page is (main.ts).
void router
  .isReady()
  .catch(() => undefined)
  .then(() => app.mount("#app"));
