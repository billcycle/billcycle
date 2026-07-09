// SPDX-License-Identifier: Apache-2.0
// How a business with a logo of its own looks, as GET /business says it, for the tests of the site's pages: the
// drawing's Northeast Web Co., with a logo for dark grounds, an icon, and the green the drawing suggests in place of one
// too faint to read.

import type { Brand } from "@/stores/business";

export const northeast: Brand = {
  logo: "/brand/logo-6c1f0e.png",
  logo_dark: "/brand/logo_dark-93ab27.png",
  icon: "/brand/icon-d04e5a.png",
  own: true,
  powered_by: "/brand/billcycle-powered-by-4b7e11.png",
  accent: { light: "#197F64", on_light: "#FFFFFF", dark: "#3C927B", on_dark: "#0E1017" },
};

// billCycle is how a business looks before it has a logo of its own: BillCycle's logo and blue.
export const billCycle: Brand = {
  logo: "/brand/billcycle-logo-0f3a5c.png",
  logo_dark: "",
  icon: "",
  own: false,
  powered_by: "/brand/billcycle-powered-by-4b7e11.png",
  accent: { light: "#2F5BFF", on_light: "#FFFFFF", dark: "#6E8BFF", on_dark: "#0E1017" },
};
