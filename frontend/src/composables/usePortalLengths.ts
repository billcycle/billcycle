// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef } from "vue";

import { useLengthWords } from "@/composables/useLengthWords";
import { useBusinessStore } from "@/stores/business";

// PortalLengths are, in words, how long a sign-in link works, how long a device kept signed in stays so, and how long a
// link in an email opens its document: "15 minutes", "30 days", "90 days".
export interface PortalLengths {
  linkFor: ComputedRef<string>;
  stayFor: ComputedRef<string>;
  linksFor: ComputedRef<string>;
}

// usePortalLengths are the lengths Settings › Customer portal sets, as the server last said them (GET /business), for
// the pages that tell customers, or staff, how long each lasts. The business's facts are asked for, once for the page,
// should nothing on it have asked yet; until they come, the lengths are as first start leaves them.
export function usePortalLengths(): PortalLengths {
  const business = useBusinessStore();
  const words = useLengthWords();
  void business.load();
  return {
    linkFor: computed(() => words(business.portal.link_for)),
    stayFor: computed(() => words(business.portal.stay_for)),
    linksFor: computed(() => words(business.portal.links_for)),
  };
}
