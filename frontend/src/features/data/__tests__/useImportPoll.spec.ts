// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";

import { POLL_EVERY, useImportPoll, type ImportPoll } from "@/features/data/composables/useImportPoll";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

// following mounts a page that follows a run with ask, while going says it goes on.
function following(ask: () => Promise<unknown>, going: () => boolean) {
  let poll: ImportPoll | undefined;
  const Page = defineComponent({
    setup() {
      poll = useImportPoll(ask, going);
      return () => h("p", "page");
    },
  });
  const wrapper = mount(Page);
  return { wrapper, poll: poll! };
}

// tick lets a second go by, and the answer to what it asked come.
async function tick(): Promise<void> {
  await vi.advanceTimersByTimeAsync(POLL_EVERY);
  await flushPromises();
}

describe("following a run", () => {
  it("asks each second while the run goes on, and stops once it has ended", async () => {
    let runs = 3;
    const ask = vi.fn(async () => {
      runs--;
    });
    const { wrapper, poll } = following(ask, () => runs > 0);
    poll.follow();
    expect(ask).not.toHaveBeenCalled();
    await tick();
    expect(ask).toHaveBeenCalledTimes(1);
    await tick();
    await tick();
    expect(ask).toHaveBeenCalledTimes(3);
    await tick();
    expect(ask).toHaveBeenCalledTimes(3);
    wrapper.unmount();
  });

  it("asks nothing when no run goes on", async () => {
    const ask = vi.fn(async () => {});
    const { wrapper, poll } = following(ask, () => false);
    poll.follow();
    await tick();
    expect(ask).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it("asks again after an answer that failed", async () => {
    const ask = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValue(undefined);
    const { wrapper, poll } = following(ask, () => true);
    poll.follow();
    await tick();
    await tick();
    expect(ask).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it("asks one at a time, when followed again meanwhile", async () => {
    const ask = vi.fn(async () => {});
    const { wrapper, poll } = following(ask, () => true);
    poll.follow();
    poll.follow();
    await tick();
    expect(ask).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it("stops when told to, and when the page is left", async () => {
    const ask = vi.fn(async () => {});
    const { wrapper, poll } = following(ask, () => true);
    poll.follow();
    poll.stop();
    await tick();
    expect(ask).not.toHaveBeenCalled();

    poll.follow();
    await tick();
    expect(ask).toHaveBeenCalledTimes(1);
    wrapper.unmount();
    await tick();
    expect(ask).toHaveBeenCalledTimes(1);
  });

  it("stops after an answer that comes once it was told to", async () => {
    let answer: () => void = () => {};
    const ask = vi.fn(() => new Promise<void>((resolve) => (answer = resolve)));
    const { wrapper, poll } = following(ask, () => true);
    poll.follow();
    await vi.advanceTimersByTimeAsync(POLL_EVERY);
    poll.stop();
    answer();
    await tick();
    expect(ask).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });
});
