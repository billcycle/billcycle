// SPDX-License-Identifier: Apache-2.0
import { isRefusal } from "@/api/http";
import { useAdminSessionStore } from "@/stores/adminSession";

// useRecent returns withRecent, which makes a change that may need the password typed lately: the team, roles, keys and
// the other sensitive settings. When the server answers that it does (403 recent_sign_in_required), the password is
// asked for in a window over the page (RecentPasswordModal, in admin's frame), and the change is made again once it has
// been typed. Put aside, the change is not made, and the server's refusal is what the change throws, for the page to
// say.
//
// The page does not try to know beforehand: the server is the one that decides, and asking it costs one answer.
export function useRecent(): <T>(change: () => Promise<T>) => Promise<T> {
  const session = useAdminSessionStore();
  return async <T>(change: () => Promise<T>): Promise<T> => {
    try {
      return await change();
    } catch (e) {
      if (!isRefusal(e, "recent_sign_in_required") || !(await session.askForPassword())) {
        throw e;
      }
      return change();
    }
  };
}
