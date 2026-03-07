// SPDX-License-Identifier: Apache-2.0
import { useAction } from "@/composables/useAction";
import { viewAsCustomer } from "@/features/customers/api";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

// useViewAsCustomer is View as customer: the server starts staff's view of the customer's portal and sets its cookie,
// and the browser then opens the portal's page given, in this tab, so that Stop viewing brings staff back to the
// customer. The button is in a page's head, with no room beside it for an alert, so what went wrong is a toast.
export function useViewAsCustomer() {
  const toasts = useToastsStore();
  const action = useAction(async (slug: string, page: string) => {
    await viewAsCustomer(slug);
    leaveFor(page);
  });

  // open views the portal as the customer whose address name is slug, at page: "/" for the overview.
  async function open(slug: string, page = "/"): Promise<void> {
    if (!(await action.run(slug, page))) {
      toasts.error(action.error.value);
    }
  }

  return { open, busy: action.busy };
}
