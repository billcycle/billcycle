// SPDX-License-Identifier: Apache-2.0
import { callWithAsyncErrorHandling, ErrorCodes, getCurrentInstance, toHandlerKey } from "vue";

// useLateEmit is a component's own emit, heard whenever it comes. Vue lets nothing through that a component emits once
// it has been taken away, which is what becomes of a window whose page is left while the server is still at what was
// asked in it. That is done all the same, and the page that listens is the one that says so, wherever the person has
// gone on to by then. What it goes on to show of it, nobody sees.
export function useLateEmit<Emit extends (...args: never[]) => void>(emit: Emit): Emit {
  const self = getCurrentInstance()!;
  const say = emit as unknown as (event: string, ...args: unknown[]) => void;
  return ((event: string, ...args: unknown[]) => {
    if (!self.isUnmounted) {
      say(event, ...args);
      return;
    }
    const listener = self.vnode.props?.[toHandlerKey(event)] as ((...args: unknown[]) => void) | undefined;
    if (listener) {
      callWithAsyncErrorHandling(listener, self, ErrorCodes.COMPONENT_EVENT_HANDLER, args);
    }
  }) as unknown as Emit;
}
