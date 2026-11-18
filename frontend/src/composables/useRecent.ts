// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount } from "vue";

import { isRefusal } from "@/api/http";
import { useAdminSessionStore } from "@/stores/adminSession";

// useRecent is for the changes that need the password typed lately: the team, roles, keys, the other sensitive
// settings, and the files that hold everything. The password is asked for in a window over the page
// (RecentPasswordModal, in admin's frame). It is asked for what the page wants to do, so it is put aside as the page
// is left, and is not asked for at all once it has been: typed over the next page, it would make a change nobody there
// is looking at.
export function useRecent() {
  const session = useAdminSessionStore();
  let left = false;
  let asking = 0;
  onBeforeUnmount(() => {
    left = true;
    if (asking > 0) {
      session.answered(false);
    }
  });

  async function ask(): Promise<boolean> {
    if (left) {
      return false;
    }
    asking++;
    const typed = await session.askForPassword();
    asking--;
    return typed;
  }

  // withRecent makes a change. When the server answers that it needs the password (403 recent_sign_in_required), it is
  // asked for, and the change is made again once it has been typed. Put aside, the change is not made, and the
  // server's refusal is what the change throws, for the page to say. The page does not try to know beforehand: the
  // server is the one that decides, and asking it costs one answer.
  async function withRecent<T>(change: () => Promise<T>): Promise<T> {
    try {
      return await change();
    } catch (e) {
      if (!isRefusal(e, "recent_sign_in_required") || !(await ask())) {
        throw e;
      }
      return change();
    }
  }

  // typedLately asks first, for what is dear to be refused, such as a file sent whole: it says whether the password was
  // typed lately, or has been now.
  async function typedLately(): Promise<boolean> {
    const until = session.me?.recent_until;
    return (!!until && new Date(until).getTime() > Date.now()) || ask();
  }

  return { withRecent, typedLately };
}
