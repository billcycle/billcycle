// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { settingsRoutes } from "@/__tests__/settings";
import { json, sam } from "@/__tests__/staff";
import AddPersonModal from "@/features/team/components/AddPersonModal.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { jordan } from "./team";

// Bootstrap opens and closes the window on a clock the tests keep.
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

const given = { member: jordan, temporary_password: "copper-meadow-41-reed", signed_out: 0 };

// settle lets what was asked for be answered, and the window finish opening or closing.
async function settle(): Promise<void> {
  await flushPromises();
  await vi.advanceTimersByTimeAsync(1000);
  await flushPromises();
}

async function open(directory = false, answers: Answers = {}, me: Staff = sam): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers);
  const router = createRouter({ history: createMemoryHistory(), routes: settingsRoutes() });
  await router.push("/settings/team");
  wrapper = mount(AddPersonModal, {
    props: { open: true, directory, "onUpdate:open": (now: boolean) => void wrapper!.setProps({ open: now }) },
    global: { plugins: [router] },
  });
  await settle();
  return wrapper;
}

// win is the window over the page, and field its control a label names.
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const isOpen = (): boolean => win().classes("show");
function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = win()
    .findAll("label")
    .find((l) => l.text() === label)!;
  return win().find<HTMLInputElement>(`#${CSS.escape(found.attributes("for")!)}`);
}
const buttons = (): string[] =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());
const values = (): string[] => ["Name", "Username", "Email", "Role"].map((label) => field(label).element.value);
async function fill(): Promise<void> {
  await field("Name").setValue(" Jordan Okafor ");
  await field("Username").setValue("jokafor ");
  await field("Email").setValue(" jordan@harborpine.example");
  await field("Role").setValue("billing");
}

describe("Add a person", () => {
  it("adds a local account, and hands on its temporary password once the window has gone", async () => {
    const w = await open(false, { "POST /admin/team": () => json(given, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a person");
    expect(document.activeElement).toBe(field("Name").element);
    expect(win().find("fieldset").exists()).toBe(false);
    await fill();
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/team")).toEqual({
      name: "Jordan Okafor",
      username: "jokafor",
      email: "jordan@harborpine.example",
      role: "billing",
    });
    // The window with the password waits for this one to go.
    expect(w.emitted("added")).toBeUndefined();
    await settle();
    expect(isOpen()).toBe(false);
    expect(w.emitted("added")).toEqual([[given]]);

    // Opened again, it is empty, and closed again without adding anybody it hands on nothing.
    await w.setProps({ open: true });
    await settle();
    expect(values()).toEqual(["", "", "", "staff"]);
    await w.setProps({ open: false });
    await settle();
    expect(w.emitted("added")).toHaveLength(1);
  });

  it("hands on the temporary password of one added after the window was closed while they were being added", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(false, {
      "POST /admin/team": () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await fill();
    await win().get("form").trigger("submit");
    await flushPromises();
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await settle();
    expect(isOpen()).toBe(false);
    expect(w.emitted("added")).toBeUndefined();
    release(json(given, 201));
    await flushPromises();
    expect(w.emitted("added")).toEqual([[given]]);
  });

  it.each([
    ["name", "Name"],
    ["username", "Username"],
    ["email", "Email"],
    ["role", "Role"],
  ])("marks the %s the server refused, with why, and keeps what was typed", async (name, label) => {
    await open(false, {
      "POST /admin/team": () =>
        json({ error: "That one will not do.", code: "validation_failed", details: { field: name } }, 422),
    });
    await fill();
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(field(label).classes()).toContain("is-invalid");
    expect(win().findAll(".is-invalid")).toHaveLength(1);
    expect(
      win()
        .findAll(".invalid-feedback")
        .map((f) => f.text()),
    ).toEqual(["That one will not do."]);
    expect(win().find('[role="alert"]').exists()).toBe(false);
    expect(isOpen()).toBe(true);
    expect(values()).toEqual([" Jordan Okafor ", "jokafor ", "jordan@harborpine.example", "billing"]);
    expect(win().get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(false);
  });

  it("says any other refusal under the fields, and forgets it once closed", async () => {
    const w = await open(false, {
      "POST /admin/team": () => json({ error: "The database is not answering.", code: "unavailable" }, 503),
    });
    await fill();
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().get('[role="alert"]').text()).toBe("The database is not answering.");
    expect(win().find(".is-invalid").exists()).toBe(false);
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await settle();
    expect(w.emitted("added")).toBeUndefined();
    await w.setProps({ open: true });
    await settle();
    expect(win().find('[role="alert"]').exists()).toBe(false);
    expect(values()).toEqual(["", "", "", "staff"]);
  });

  it("offers Admin to those who may make one alone", async () => {
    const offered = () =>
      win()
        .findAll<HTMLOptionElement>("option")
        .map((o) => [o.element.value, !o.element.disabled]);
    const w = await open();
    expect(offered()).toEqual([
      ["admin", true],
      ["billing", true],
      ["staff", true],
      ["viewer", true],
    ]);
    w.unmount();
    await open(false, {}, { ...sam, permissions: ["settings.read", "settings.team"] });
    expect(offered()[0]).toEqual(["admin", false]);
    expect(offered()[1]).toEqual(["billing", true]);
  });

  it("asks how they sign in while the directory is on, and has nothing to add for the directory", async () => {
    const w = await open(true);
    expect(win().get("legend").text()).toBe("Signs in with");
    expect(field("A local account").element.checked).toBe(true);
    expect(buttons()).toEqual(["Cancel", "Add and make a temporary password"]);

    await field("The directory").setValue(true);
    expect(win().findAll("input:not([type='radio']), select")).toHaveLength(0);
    expect(win().get('[role="note"]').text().replace(/\s+/g, " ")).toBe(
      "There is nothing to add here: once they are in a group mapped on Staff sign-in, they join the team at their first sign-in, with the role that group gives.",
    );
    expect(buttons()).toEqual(["Cancel"]);
    // Enter still sends the window's form.
    await win().get("form").trigger("submit");
    await settle();
    expect(asked(fetchMock)).toEqual([]);
    expect(isOpen()).toBe(true);

    // Opened again, it asks afresh.
    await w.setProps({ open: false });
    await settle();
    await w.setProps({ open: true });
    await settle();
    expect(field("A local account").element.checked).toBe(true);
    expect(field("Name").exists()).toBe(true);
  });

  it("closes as somebody follows a link out of it", async () => {
    const w = await open(true);
    const link = win().get("a");
    expect([link.text(), link.attributes("href")]).toEqual(["What each role can do", "/settings/roles"]);
    await link.trigger("click");
    await settle();
    expect(isOpen()).toBe(false);
    w.unmount();

    await open(true);
    await field("The directory").setValue(true);
    const signin = win().get('[role="note"] a');
    expect([signin.text(), signin.attributes("href")]).toEqual(["Staff sign-in", "/settings/signin"]);
    await signin.trigger("click");
    await settle();
    expect(isOpen()).toBe(false);
  });
});
