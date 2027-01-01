// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { settingsRoutes } from "@/__tests__/settings";
import { spoken } from "@/__tests__/spoken";
import { json, off, sam } from "@/__tests__/staff";
import type { Member, Roles } from "@/features/team/api";
import TeamView from "@/features/team/TeamView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { accounting, admin, granted, jordan, member } from "./team";

// Bootstrap opens and closes the page's windows on a clock the tests keep, an hour after Jordan's temporary password
// was made.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ now: new Date("2026-12-07T16:00:00Z"), toFake: ["setTimeout", "clearTimeout", "Date"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// settle lets what was asked for be answered, and a window finish opening or closing.
async function settle(): Promise<void> {
  await flushPromises();
  await vi.advanceTimersByTimeAsync(1000);
  await flushPromises();
}

async function open(answers: Answers = {}, me: Staff = sam): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/settings": { health: {} },
    "GET /admin/roles": granted(),
    "GET /admin/team": { items: [admin, member()] },
    ...answers,
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [...settingsRoutes(), { path: "/profile", name: "admin-profile", component: { template: "<p>page</p>" } }],
  });
  await router.push("/settings/team");
  wrapper = mount(TeamView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// people are who is listed, in order, by name; and row is one person's.
const row = (w: VueWrapper, name: string) =>
  w.findAll("li.list-group-item").find((li) => li.find(".fw-semibold").exists() && li.text().includes(name))!;
const people = (w: VueWrapper): string[] =>
  w.findAll("li.list-group-item .bc-set-who .fw-semibold").map((n) => n.text().replace(/\s*\(you\)$/, ""));
const action = (w: VueWrapper, name: string, label: string) =>
  row(w, name)
    .findAll("button")
    .find((b) => b.text() === label)!;
// win is the window open over the page.
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal.show")!);

describe("Settings › Team", () => {
  it("lists who can sign in, and offers an Admin another", async () => {
    const w = await open();
    expect(asked(fetchMock).sort()).toEqual(["GET /admin/roles", "GET /admin/settings", "GET /admin/team"]);
    expect(w.get(".bc-sec-head h2").text()).toBe("2 people");
    expect(people(w)).toEqual(["Sam Ortiz", "Lee Chen"]);
    expect(w.get(".bc-head .btn-primary").text()).toBe("Add a person");
    // The columns are named for those who see them; each row says its own to a screen reader.
    const head = w.get("li.list-group-item");
    expect(head.attributes("aria-hidden")).toBe("true");
    expect(head.findAll("div").map((d) => d.text())).toEqual(["Person", "Username", "Role"]);
    // Nobody signs in with the directory, which is off, so there is nothing to say of it.
    expect(w.findAll(".bc-sec-head")).toHaveLength(1);
  });

  it("offers nobody else to somebody who may only look", async () => {
    const w = await open({}, { ...sam, role: "viewer", permissions: ["settings.read"] });
    expect(people(w)).toEqual(["Sam Ortiz", "Lee Chen"]);
    expect(w.find(".bc-head .btn-primary").exists()).toBe(false);
  });

  it("says what went wrong when the team cannot be read", async () => {
    const w = await open({
      "GET /admin/team": () => json({ error: "The database is not answering.", code: "unavailable" }, 503),
    });
    expect(w.get('[role="alert"]').text()).toBe("The database is not answering.");
    expect(w.findAll(".bc-sec-head")).toHaveLength(0);
  });

  it("adds a person, shows their temporary password once, and lists them where the server does", async () => {
    let team: Member[] = [admin, member()];
    const w = await open({
      "GET /admin/team": () => json({ items: team }),
      "POST /admin/team": () => {
        team = [admin, jordan, member()];
        return json({ member: jordan, temporary_password: "copper-meadow-41-reed", signed_out: 0 }, 201);
      },
    });
    await w.get(".bc-head .btn-primary").trigger("click");
    await settle();
    expect(win().get(".modal-title").text()).toBe("Add a person");
    const [name, username, email] = win().findAll("input");
    await name!.setValue("Jordan Okafor");
    await username!.setValue("jokafor");
    await email!.setValue("jordan@harborpine.example");
    await win().get("select").setValue("billing");
    await win().get("form").trigger("submit");
    await settle();
    await settle();
    expect(sent(fetchMock, "POST /admin/team")).toMatchObject({ username: "jokafor", role: "billing" });
    expect(win().get(".modal-title").text()).toBe("Jordan Okafor's temporary password");
    expect(win().get(".bc-code span").text()).toBe("copper-meadow-41-reed");
    // Somebody just added has no browser to be signed out of.
    expect(win().text()).not.toContain("is signed out everywhere else now");
    expect(asked(fetchMock).filter((a) => a === "GET /admin/team")).toHaveLength(2);
    expect(people(w)).toEqual(["Sam Ortiz", "Jordan Okafor", "Lee Chen"]);
    expect(w.get(".bc-sec-head h2").text()).toBe("3 people");

    await win().get(".btn-close").trigger("click");
    await settle();
    expect(document.body.querySelector(".modal.show")).toBeNull();
  });

  it("shows somebody added at the end when the list cannot be read again", async () => {
    let reads = 0;
    const w = await open({
      "GET /admin/team": () =>
        reads++ === 0
          ? json({ items: [admin, member()] })
          : json({ error: "The database is not answering.", code: "unavailable" }, 503),
      "POST /admin/team": () =>
        json({ member: jordan, temporary_password: "copper-meadow-41-reed", signed_out: 0 }, 201),
    });
    await w.get(".bc-head .btn-primary").trigger("click");
    await settle();
    await win().get("form").trigger("submit");
    await settle();
    await settle();
    expect(people(w)).toEqual(["Sam Ortiz", "Lee Chen", "Jordan Okafor"]);
    expect(win().get(".bc-code span").text()).toBe("copper-meadow-41-reed");
  });

  it("keeps somebody where they are in the list as their role changes", async () => {
    const w = await open({
      "GET /admin/team": { items: [admin, member({ role: "billing" }), member({ id: 9, name: "Ana Ruiz" })] },
      "PATCH /admin/team/2": member({ role: "viewer" }),
    });
    await row(w, "Lee Chen").get("select").setValue("viewer");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/team/2")).toEqual({ role: "viewer" });
    expect(people(w)).toEqual(["Sam Ortiz", "Lee Chen", "Ana Ruiz"]);
    expect(row(w, "Lee Chen").get("select").element.value).toBe("viewer");
    expect(asked(fetchMock).filter((a) => a === "GET /admin/team")).toHaveLength(1);
  });

  it("shows a temporary password set for somebody, who then has one to sign in with", async () => {
    const given = member({ temporary: jordan.temporary });
    const w = await open({
      "POST /admin/team/2/temporary-password": () =>
        json({ member: given, temporary_password: "amber-field-07-moss", signed_out: 2 }, 201),
    });
    await action(w, "Lee Chen", "Set a temporary password").trigger("click");
    await settle();
    expect(win().get(".modal-title").text()).toBe("Lee Chen's temporary password");
    expect(win().get(".bc-code span").text()).toBe("amber-field-07-moss");
    expect(win().findAll("li").at(-1)!.text()).toBe("Lee is signed out everywhere else now.");
    expect(row(w, "Lee Chen").text()).toContain("has a temporary password to sign in with");
  });

  it("says that a temporary password was not shown when the page was left before it was ready", async () => {
    const [added, given] = [held(), held()];
    const more = " You left the page before it was ready. Set another on Settings › Team to give them.";
    let w = await open({ "POST /admin/team": added.answer });
    await w.get(".bc-head .btn-primary").trigger("click");
    await settle();
    await win().get("form").trigger("submit");
    w.unmount();
    await added.give(json({ member: jordan, temporary_password: "copper-meadow-41-reed", signed_out: 0 }, 201));
    expect(notices()).toEqual([`Jordan Okafor's temporary password was not shown.${more}`]);

    w = await open({ "POST /admin/team/2/temporary-password": given.answer });
    await action(w, "Lee Chen", "Set a temporary password").trigger("click");
    w.unmount();
    await given.give(json({ member: member(), temporary_password: "amber-field-07-moss", signed_out: 2 }, 201));
    expect(notices()[1]).toBe(`Lee Chen's temporary password was not shown.${more}`);
    expect(useToastsStore().items.map((toast) => toast.kind)).toEqual(["danger", "danger"]);
  });

  it("resets somebody's two-step sign-in once asked whether to, and says they were signed out", async () => {
    const w = await open(
      {
        "GET /admin/team": { items: [admin, member({ two_step: true })] },
        "DELETE /admin/team/2/two-step": { member: member(), signed_out: 2 },
      },
      { ...sam, two_step: { ...off, on: true, set_up: true } },
    );
    expect(
      w
        .get("li.list-group-item")
        .findAll("div")
        .map((d) => d.text()),
    ).toEqual(["Person", "Username", "Role", "Two-step"]);
    await action(w, "Lee Chen", "Reset two-step").trigger("click");
    await settle();
    expect(win().get(".modal-title").text()).toBe("Reset Lee Chen's two-step sign-in?");
    expect(asked(fetchMock)).not.toContain("DELETE /admin/team/2/two-step");
    await win().get("form").trigger("submit");
    await settle();
    expect(asked(fetchMock)).toContain("DELETE /admin/team/2/two-step");
    expect(document.body.querySelector(".modal.show")).toBeNull();
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message])).toEqual([
      ["success", "Lee Chen's two-step sign-in was reset, and they were signed out of 2 browsers."],
    ]);
    expect(spoken(row(w, "Lee Chen").get(".bc-set-two").element)).toBe("Two-step Not yet");
  });

  // directory is what the section on the directory says: its help, whether it is off, or what each group gives.
  const directory = (w: VueWrapper): string[] => {
    const section = w.findAll("section").at(-1)!;
    return [
      section.get("h2").text(),
      spoken(section.get(".bc-set p").element),
      spoken(section.get("fieldset").element),
      section.get(".src").text(),
    ];
  };

  it("says how people join from the directory while it is on", async () => {
    const on = (groups: Roles["directory"]["groups"]) => ({ "GET /admin/roles": granted({ on: true, groups }) });
    let w = await open(on([{ dn: accounting, role: "billing" }]));
    const help =
      "People in a group mapped on Staff sign-in join the team at their first sign-in, with the role the group gives. Their role, their access and their password are changed in the directory.";
    expect(directory(w)).toEqual(["From the directory", help, "Accounting → Billing", "Set on Staff sign-in"]);
    expect(w.findAll("section").at(-1)!.get("a").attributes("href")).toBe("/settings/signin");
    // Adding a person then asks first how they sign in.
    await w.get(".bc-head .btn-primary").trigger("click");
    await settle();
    expect(win().get("legend").text()).toBe("Signs in with");
    w.unmount();

    w = await open(on([]));
    expect(directory(w)).toEqual(["From the directory", help, "No groups are mapped yet", "Set on Staff sign-in"]);
  });

  it("says that those who joined from the directory cannot sign in while it is off", async () => {
    const w = await open({
      "GET /admin/team": { items: [admin, member({ source: "directory", directory_group: accounting })] },
    });
    expect(directory(w)).toEqual([
      "From the directory",
      "The directory is off on Staff sign-in, so the people who sign in with it cannot sign in. Their accounts stay, and they sign in again once it is back on.",
      "Off",
      "Set on Staff sign-in",
    ]);
  });
});
