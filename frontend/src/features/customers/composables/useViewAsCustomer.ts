// SPDX-License-Identifier: Apache-2.0
import { useAction } from "@/composables/useAction";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import { viewAsCustomer } from "@/features/customers/api";

// useViewAsCustomer is View as customer: the server starts staff's view of the customer's portal and sets its cookie,
// and the browser then opens the portal's page given, in this tab, so that Stop viewing brings staff back to the
// customer. The button is in a page's head, with no room beside it for an alert, so what went wrong is a toast.
export function useViewAsCustomer() {
  const toasts = usePageToasts();
  const router = usePageRouter();
  const action = useAction(async (slug: string, page: string, person?: number) => {
    await viewAsCustomer(slug, person);
    await router.leaveFor(page);
  });

  // open views the portal of the customer whose address name is slug, at page ("/" for the overview), as the person
  // with the ID given sees it (What Jamie sees), or as their contact.
  async function open(slug: string, page = "/", person?: number): Promise<void> {
    if (!(await action.run(slug, page, person))) {
      toasts.error(action.error.value);
    }
  }

  return { open, busy: action.busy };
}
