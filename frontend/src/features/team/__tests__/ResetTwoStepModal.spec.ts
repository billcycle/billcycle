// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json, lee } from "@/__tests__/staff";
import BaseModal from "@/components/BaseModal.vue";
import type { Member } from "@/features/team/api";
import ResetTwoStepModal from "@/features/team/components/ResetTwoStepModal.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// The window is drawn where it stands rather than over the page, so that the test can read it, and Bootstrap's opening
// and closing, which is not what is under test, waits on a clock the tests keep: the test says when it has gone.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// Lee on the team, with two-step sign-in set up.
const member: Member = {
  id: lee.id,
  username: lee.username,
  name: lee.name,
  email: lee.email,
  role: "staff",
  source: "local",
  directory_group: null,
  disabled: false,
  locked_until: null,
  temporary: null,
  two_step: true,
  last_sign_in_at: "2026-12-06T15:00:00Z",
  created_at: "2026-11-02T14:00:00Z",
};

function open(): VueWrapper {
  wrapper = mount(ResetTwoStepModal, {
    props: { open: true, member },
    global: { stubs: { teleport: true } },
  });
  return wrapper;
}

describe("Reset two-step, asked first", () => {
  it("says what it does, resets it once asked, and says so once the window has gone", async () => {
    const w = open();
    expect(w.get(".modal-title").text()).toBe("Reset Lee Chen's two-step sign-in?");
    expect(w.get(".modal-body").text()).toBe(
      "Lee is signed out everywhere, and their backup codes stop working. They set two-step sign-in up again at their next sign-in, with their password. BillCycle sends no email: tell them yourself.",
    );
    expect(w.findAll(".modal-footer button").map((b) => [b.text(), b.classes("btn-danger")])).toEqual([
      ["Cancel", false],
      ["Reset two-step", true],
    ]);
    const reset = { member: { ...member, two_step: false }, signed_out: 2 };
    fetchMock.mockResolvedValueOnce(json(reset));
    await w.get("form").trigger("submit");
    await flushPromises();
    const [path, init] = fetchMock.mock.calls[0]!;
    expect([String(path), init!.method]).toEqual(["/api/v1/admin/team/2/two-step", "DELETE"]);
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.emitted("reset")).toBeUndefined();
    w.findComponent(BaseModal).vm.$emit("closed");
    expect(w.emitted("reset")).toEqual([[reset]]);
  });

  it("asks for the password again when it was not typed lately, and resets it after", async () => {
    const w = open();
    fetchMock.mockResolvedValueOnce(json({ error: "Type your password again.", code: "recent_sign_in_required" }, 403));
    await w.get("form").trigger("submit");
    await flushPromises();
    const session = useAdminSessionStore();
    expect(session.confirming).toBe(true);
    fetchMock.mockResolvedValueOnce(json({ member, signed_out: 0 }));
    session.answered(true);
    await flushPromises();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("says what the server refused, and stays open", async () => {
    const w = open();
    fetchMock.mockResolvedValueOnce(
      json({ error: "Set yours up on a new phone from your profile.", code: "forbidden" }, 403),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Set yours up on a new phone from your profile.");
    expect(w.emitted("update:open")).toBeUndefined();
    w.findComponent(BaseModal).vm.$emit("closed");
    expect(w.emitted("reset")).toBeUndefined();
  });

  it("forgets what the server refused once it is opened again", async () => {
    const w = open();
    fetchMock.mockResolvedValueOnce(json({ error: "The database is not answering.", code: "unavailable" }, 503));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.find('[role="alert"]').exists()).toBe(true);
    // The window's own close goes through the page, which says so in turn.
    w.findComponent(BaseModal).vm.$emit("update:open", false);
    expect(w.emitted("update:open")).toEqual([[false]]);
    await w.setProps({ open: false });
    await w.setProps({ open: true });
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("resets it once however often it is asked", async () => {
    const w = open();
    let reply: (answer: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (reply = resolve)));
    await w.get("form").trigger("submit");
    expect(w.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true);
    // Enter sends the window's form whatever its button says.
    await w.get("form").trigger("submit");
    reply(json({ member, signed_out: 0 }));
    await flushPromises();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("tells of one reset after the window was closed while it was being reset", async () => {
    const w = open();
    const reset = { member: { ...member, two_step: false }, signed_out: 2 };
    let reply: (answer: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (reply = resolve)));
    await w.get("form").trigger("submit");
    await w.setProps({ open: false });
    w.findComponent(BaseModal).vm.$emit("closed");
    expect(w.emitted("reset")).toBeUndefined();
    reply(json(reset));
    await flushPromises();
    expect(w.emitted("reset")).toEqual([[reset]]);
  });
});
