// SPDX-License-Identifier: Apache-2.0
// Somebody signed in to the portal, for the tests of the site's pages, as the API sends them.

import type { PortalSession } from "@/stores/portalSession";

// dana is Harbor & Pine Dental's contact, signed in to its portal.
export const dana: PortalSession = {
  person: { name: "Dana Whitlock", email: "office@harborpine.example" },
  customer: { name: "Harbor & Pine Dental", since: "2023-04-11", currency: "USD", language: "en" },
};
