// SPDX-License-Identifier: Apache-2.0
import { useAction } from "@/composables/useAction";
import { usePageRouter } from "@/composables/usePageRouter";
import { viewAsCustomer } from "@/features/customers/api";
import { sitePage } from "@/utils/site";

// useViewAsCustomer is View as customer: the server starts staff's view of the customer's portal, and the browser then
// opens the portal's page given, in this tab, so that Stop viewing brings staff back to the customer. Beside the portal
// the server has set the view's cookie, and the page is all there is to open; from an address of admin's own the browser
// takes the view's ticket to the portal, which opens the view with it and then the page (PortalStaffView): after the
// "#", which a browser sends to no server. The button is in a page's head, with no room beside it for an alert, so what
// went wrong is a toast.
export function useViewAsCustomer() {
  const router = usePageRouter();
  const action = useAction(
    async (slug: string, page: string, person?: number) => {
      const { ticket } = await viewAsCustomer(slug, person);
      await router.leaveFor(ticket ? `${sitePage("/sign-in/view")}?to=${encodeURIComponent(page)}#${ticket}` : page);
    },
    { seen: false },
  );

  // open views the portal of the customer whose address name is slug, at page ("/" for the overview), as the person
  // with the ID given sees it (What Jamie sees), or as their contact.
  async function open(slug: string, page = "/", person?: number): Promise<void> {
    await action.run(slug, page, person);
  }

  return { open, busy: action.busy };
}
