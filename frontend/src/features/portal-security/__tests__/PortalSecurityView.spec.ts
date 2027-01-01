// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { PortalDevice, SigningIn } from "@/features/portal-security/api";
import { viewed } from "@/__tests__/portal";
import PortalSecurityView from "@/features/portal-security/PortalSecurityView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { setBusinessZone } from "@/utils/dates";

// The server is asked of a password once typing pauses, and the page says when as a person does, both on a clock the
// tests keep: today is the drawing's, December 9, 2026, at 10:20 AM.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  vi.setSystemTime(new Date(2026, 11, 9, 10, 20));
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const at = (month: number, day: number, hour: number, minute: number) =>
  new Date(2026, month, day, hour, minute).toISOString();

// Dana Whitlock's devices as the drawing has them: the Mac she is on, an iPhone and a Windows desktop.
const mac: PortalDevice = {
  id: 31,
  created_at: at(11, 9, 9, 2),
  last_seen_at: at(11, 9, 10, 18),
  ip_address: "203.0.113.24",
  browser: "Chrome",
  system: "mac",
  device: "computer",
  current: true,
};
const iphone: PortalDevice = {
  id: 27,
  created_at: at(11, 1, 8, 0),
  last_seen_at: at(11, 4, 19, 12),
  ip_address: "198.51.100.40",
  browser: "Safari",
  system: "iphone",
  device: "phone",
  current: false,
};
const windows: PortalDevice = {
  id: 19,
  created_at: at(10, 20, 8, 30),
  last_seen_at: at(10, 30, 8, 47),
  ip_address: "192.0.2.77",
  browser: "Edge",
  system: "windows",
  device: "computer",
  current: false,
};

// linkOnly is Dana signing in by link alone, the iPhone listed first, as the latest used after this Mac would be.
const linkOnly: SigningIn = {
  email: "office@harborpine.example",
  password: false,
  password_at: null,
  sessions: [iphone, mac, windows],
};
const withPassword: SigningIn = { ...linkOnly, password: true, password_at: at(11, 9, 10, 20) };

const refused = (message: string, status = 422, details: Record<string, unknown> = {}): (() => Response) => {
  return () => json({ error: message, code: status === 404 ? "not_found" : "validation_failed", details }, status);
};

// open shows Signing in, the server answering as answers say and the page read as page is.
async function open(page: SigningIn = linkOnly, answers: Answers = {}): Promise<VueWrapper> {
  answer(fetchMock, { "GET /portal/signing-in": page, ...answers });
  wrapper = mount(PortalSecurityView);
  await flushPromises();
  return wrapper;
}

const pw = (w: VueWrapper) => w.get("[data-testid=password]");
const button = (w: VueWrapper, words: string) => {
  const found = w.findAll("button").find((b) => b.text() === words);
  if (!found) {
    throw new Error(`no button says ${words}`);
  }
  return found;
};
const devices = (w: VueWrapper) =>
  w.findAll(".list-group-item").map((li) => [li.get(".fw-semibold").text(), li.get(".small").text()]);
const rules = (w: VueWrapper) =>
  pw(w)
    .findAll("ul li")
    .map((li) => [li.text(), li.classes().find((c) => c.startsWith("text-"))]);
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

async function type(w: VueWrapper, password: string, check?: { is_common: boolean }) {
  if (check) {
    answer(fetchMock, { "GET /portal/signing-in": linkOnly, "POST /portal/signing-in/password/checks": check });
  }
  await w.get('input[autocomplete="new-password"]').setValue(password);
  vi.advanceTimersByTime(300);
  await flushPromises();
}

describe("Signing in", () => {
  it("says how long a link works, and a device stays signed in, as the business has them", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, link_for: "1h", stay_for: "2160h" },
      notice: "",
      can_pay: false,
    };
    const w = await open();
    expect(w.get(".card-header .bc-sub").text()).toBe(
      "Each stays signed in for 90 days on a device you marked as your own.",
    );
    expect(w.get(".card-body > .d-flex .small").text()).toBe(
      "To office@harborpine.example. Each link works once, within 1 hour.",
    );
  });

  it("says passwords are off while the business takes none, and that one chosen is kept, with nothing to change", async () => {
    for (const [page, says] of [
      [linkOnly, "Passwords are turned off for now. Sign in with the link we email you."],
      [
        withPassword,
        "Passwords are turned off for now, and yours is kept for when they are back. Sign in with the link we email you.",
      ],
    ] as const) {
      useBusinessStore().facts = {
        name: "Fjord Works",
        email: "billing@fjord.example",
        phone: "",
        version: "1.0.0",
        site: "billing.fjord.example",
        time_zone: "",
        brand: null,
        portal: { ...firstStart, passwords: false },
        notice: "",
        can_pay: false,
      };
      const w = await open(page);
      expect(pw(w).get(".fw-semibold").text()).toBe("A password");
      expect(pw(w).get(".small").text()).toBe(says);
      expect(pw(w).findAll("button")).toHaveLength(0);
      w.unmount();
      wrapper = null;
    }
  });

  it("shows the link on and no password, and where they are signed in, this device first", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Signing in");
    expect(w.get(".bc-head .bc-sub").text()).toBe("How you sign in, and where you are signed in now.");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["How you sign in", "Where you're signed in"]);
    expect(w.findAll(".card-header .bc-sub").map((p) => p.text())).toEqual([
      "Each stays signed in for 30 days on a device you marked as your own.",
    ]);
    const link = w.get(".card-body > .d-flex");
    expect(link.get(".fw-semibold").text()).toBe("A link we email you");
    expect(link.get(".small").text()).toBe("To office@harborpine.example. Each link works once, within 15 minutes.");
    expect(link.get(".badge").text()).toBe("On");
    expect(pw(w).get(".fw-semibold").text()).toBe("A password");
    expect(pw(w).get(".small").text()).toBe("Optional, for when email is slow to arrive. The link keeps working too.");
    expect(
      pw(w)
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Add a password"]);

    expect(devices(w)).toEqual([
      ["Chrome on a Mac This device", "203.0.113.24 · signed in today at 9:02 AM"],
      ["Safari on an iPhone", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Edge on Windows", "192.0.2.77 · last used Nov 30, 8:47 AM"],
    ]);
    expect(w.findAll(".list-group-item > i").map((i) => i.classes().find((c) => c.startsWith("bi-")))).toEqual([
      "bi-laptop",
      "bi-phone",
      "bi-pc-display",
    ]);
    expect(w.findAll(".list-group-item button").map((b) => [b.text(), b.attributes("aria-label")])).toEqual([
      ["Sign out", "Sign out of Safari on an iPhone"],
      ["Sign out", "Sign out of Edge on Windows"],
    ]);
    expect(button(w, "Sign out everywhere else").attributes("disabled")).toBeUndefined();
  });

  it("adds a password: ticks off the rules as it is typed, and saves it once they are met and typed again", async () => {
    const w = await open(linkOnly, { "PUT /portal/signing-in/password": withPassword });
    await button(w, "Add a password").trigger("click");
    expect(pw(w).get("h3").text()).toBe("Add a password");
    expect(pw(w).get<HTMLInputElement>('input[autocomplete="username"]').element.value).toBe(
      "office@harborpine.example",
    );
    expect(rules(w)).toEqual([
      ["At least 12 characters", "text-body-secondary"],
      ["Not a common password", "text-body-secondary"],
      ["Not your email address", "text-body-secondary"],
    ]);
    const save = () => button(w, "Save password");
    expect(save().attributes("disabled")).toBeDefined();

    await type(w, "harbor");
    expect(rules(w)).toEqual([
      ["At least 12 characters: 6 so far", "text-danger"],
      ["Not a common password", "text-body-secondary"],
      ["Not your email address", "text-success"],
    ]);
    await type(w, "Office@HarborPine.example", { is_common: false });
    expect(rules(w)[2]).toEqual(["Not your email address", "text-danger"]);
    expect(pw(w).text()).toContain("Not allowed");

    await type(w, "harbor-pine-front-desk", { is_common: false });
    expect(rules(w).map((r) => r[1])).toEqual(["text-success", "text-success", "text-success"]);
    expect(pw(w).text()).toContain("Strong");
    const input = pw(w).get('input[autocomplete="new-password"]');
    expect(input.classes()).toContain("is-valid");
    expect(save().attributes("disabled")).toBeDefined();
    const again = pw(w).findAll('input[autocomplete="new-password"]')[1]!;
    await again.setValue("harbor-pine-front");
    expect(again.classes()).toContain("is-invalid");
    expect(pw(w).text()).toContain("The two copies do not match.");
    expect(save().attributes("disabled")).toBeDefined();
    await again.setValue("harbor-pine-front-desk");
    expect(save().attributes("disabled")).toBeUndefined();

    answer(fetchMock, { "PUT /portal/signing-in/password": withPassword });
    await pw(w).get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/signing-in/password")).toEqual({ password: "harbor-pine-front-desk" });
    expect(pw(w).find("form").exists()).toBe(false);
    expect(pw(w).get(".small").text()).toBe("Set today at 10:20 AM. Either way works.");
    expect(
      pw(w)
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Change", "Remove"]);
    expect(toasts()).toEqual([["success", "Password saved. Sign in with it, or with a link by email."]]);
  });

  it("says a password the server refuses under it, and keeps the form open", async () => {
    const w = await open();
    await button(w, "Add a password").trigger("click");
    await type(w, "harbor-pine-front-desk", { is_common: false });
    await pw(w).findAll('input[autocomplete="new-password"]')[1]!.setValue("harbor-pine-front-desk");
    answer(fetchMock, {
      "PUT /portal/signing-in/password": refused("Choose a password that is not a common one.", 422, {
        field: "password",
        rule: "common",
      }),
    });
    await pw(w).get("form").trigger("submit");
    await flushPromises();
    const input = pw(w).get('input[autocomplete="new-password"]');
    expect(input.classes()).toContain("is-invalid");
    expect(input.classes()).not.toContain("is-valid");
    expect(pw(w).get(".invalid-feedback").text()).toBe("Choose a password that is not a common one.");
    expect(input.attributes("aria-describedby")).toBe(pw(w).get(".invalid-feedback").attributes("id"));
    expect(pw(w).find("form").exists()).toBe(true);
    expect(toasts()).toEqual([]);
  });

  it("puts the form away with Cancel, sending nothing", async () => {
    const w = await open();
    await button(w, "Add a password").trigger("click");
    await type(w, "harbor-pine");
    await button(w, "Cancel").trigger("click");
    expect(pw(w).find("form").exists()).toBe(false);
    expect(asked(fetchMock)).toEqual(["GET /portal/signing-in"]);
    await button(w, "Add a password").trigger("click");
    expect(pw(w).get<HTMLInputElement>('input[autocomplete="new-password"]').element.value).toBe("");
  });

  it("changes the password there is with the same form, titled so", async () => {
    const w = await open(withPassword);
    await button(w, "Change").trigger("click");
    expect(pw(w).get("h3").text()).toBe("Change your password");
  });

  it("says a password brought in from before has no day it was set", async () => {
    const w = await open({ ...withPassword, password_at: null });
    expect(pw(w).get(".small").text()).toBe("Either way works.");
  });

  it("takes the password away, the link working on", async () => {
    const w = await open(withPassword, { "DELETE /portal/signing-in/password": linkOnly });
    await button(w, "Remove").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/signing-in", "DELETE /portal/signing-in/password"]);
    expect(pw(w).get(".small").text()).toBe("Optional, for when email is slow to arrive. The link keeps working too.");
    expect(toasts()).toEqual([["success", "Password removed. Sign in with a link by email."]]);
  });

  it("signs out of another device, then everywhere else", async () => {
    const w = await open(linkOnly, {
      "DELETE /portal/signing-in/sessions/27": { ...linkOnly, sessions: [mac, windows] },
      "DELETE /portal/signing-in/sessions": { ...linkOnly, sessions: [mac] },
    });
    await w.get('[aria-label="Sign out of Safari on an iPhone"]').trigger("click");
    await flushPromises();
    expect(devices(w).map((d) => d[0])).toEqual(["Chrome on a Mac This device", "Edge on Windows"]);
    await button(w, "Sign out everywhere else").trigger("click");
    await flushPromises();
    expect(devices(w).map((d) => d[0])).toEqual(["Chrome on a Mac This device"]);
    expect(button(w, "Sign out everywhere else").attributes("disabled")).toBeDefined();
    expect(asked(fetchMock)).toEqual([
      "GET /portal/signing-in",
      "DELETE /portal/signing-in/sessions/27",
      "DELETE /portal/signing-in/sessions",
    ]);
    expect(toasts()).toEqual([]);
  });

  it("says why a change was not made, and reads the page again", async () => {
    const w = await open(linkOnly, {
      "DELETE /portal/signing-in/sessions/27": refused("That device is signed out already.", 404),
    });
    answer(fetchMock, {
      "GET /portal/signing-in": { ...linkOnly, sessions: [mac, windows] },
      "DELETE /portal/signing-in/sessions/27": refused("That device is signed out already.", 404),
    });
    await w.get('[aria-label="Sign out of Safari on an iPhone"]').trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "That device is signed out already."]]);
    expect(asked(fetchMock)).toEqual([
      "GET /portal/signing-in",
      "DELETE /portal/signing-in/sessions/27",
      "GET /portal/signing-in",
    ]);
    expect(devices(w).map((d) => d[0])).toEqual(["Chrome on a Mac This device", "Edge on Windows"]);
  });

  it("makes one change at a time", async () => {
    let done!: (r: Response) => void;
    const w = await open(withPassword, {
      "DELETE /portal/signing-in/password": () => new Promise<Response>((resolve) => (done = resolve)) as never,
    });
    await button(w, "Remove").trigger("click");
    const off = () => w.findAll("button").map((b) => [b.text(), b.attributes("disabled") !== undefined]);
    expect(off()).toEqual([
      ["Change", true],
      ["Remove", true],
      ["Sign out everywhere else", true],
      ["Sign out", true],
      ["Sign out", true],
    ]);
    done(json(linkOnly));
    await flushPromises();
    expect(off()).toEqual([
      ["Add a password", false],
      ["Sign out everywhere else", false],
      ["Sign out", false],
      ["Sign out", false],
    ]);
  });

  it("says why the page could not be read, and reads it again", async () => {
    const w = await open(linkOnly, { "GET /portal/signing-in": refused("The server could not answer.", 500) });
    expect(w.get(".alert-danger").text()).toContain("The server could not answer.");
    expect(w.find(".card").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/signing-in": linkOnly });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.findAll(".card")).toHaveLength(2);
  });

  it("says when by the business's clock, wherever whoever reads it is", async () => {
    // Twenty past ten in the morning of the 9th in New York, and twenty past four of the 10th in Auckland.
    vi.setSystemTime(new Date("2026-12-09T15:20:00Z"));
    const w = await open({
      ...linkOnly,
      sessions: [
        { ...mac, created_at: "2026-12-09T10:30:00Z" },
        { ...iphone, last_seen_at: "2026-12-05T00:12:00Z" },
      ],
    });
    setBusinessZone("America/New_York");
    await flushPromises();
    expect(devices(w).map(([, when]) => when)).toEqual([
      "203.0.113.24 · signed in today at 5:30 AM",
      "198.51.100.40 · last used Dec 4, 7:12 PM",
    ]);
    setBusinessZone("Pacific/Auckland");
    await flushPromises();
    expect(devices(w).map(([, when]) => when)).toEqual([
      "203.0.113.24 · signed in yesterday at 11:30 PM",
      "198.51.100.40 · last used Dec 5, 1:12 PM",
    ]);
  });

  it("names each device by what its browser says, and draws it as what it is", async () => {
    const device = (more: Partial<PortalDevice>): PortalDevice => ({ ...iphone, ...more });
    const w = await open({
      ...linkOnly,
      sessions: [
        mac,
        device({ id: 1, browser: "Firefox", system: "", device: "computer", last_seen_at: at(11, 8, 16, 5) }),
        device({ id: 2, browser: "", system: "linux", device: "computer" }),
        device({ id: 3, browser: "", system: "", device: "tablet" }),
        device({ id: 4, browser: "Opera", system: "plan9", device: "phone" }),
        device({ id: 5, browser: "Samsung Internet", system: "android", device: "phone" }),
        device({ id: 6, browser: "Safari", system: "ipad", device: "tablet" }),
        device({ id: 7, browser: "Chrome", system: "chromeos", device: "computer" }),
      ],
    });
    expect(devices(w).slice(1)).toEqual([
      ["Firefox", "198.51.100.40 · last used yesterday at 4:05 PM"],
      ["A browser on Linux", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Tablet", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Opera", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Samsung Internet on Android", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Safari on an iPad", "198.51.100.40 · last used Dec 4, 7:12 PM"],
      ["Chrome on ChromeOS", "198.51.100.40 · last used Dec 4, 7:12 PM"],
    ]);
    expect(
      w
        .findAll(".list-group-item > i")
        .slice(1)
        .map((i) => i.classes().find((c) => c.startsWith("bi-"))),
    ).toEqual(["bi-laptop", "bi-pc-display", "bi-tablet", "bi-phone", "bi-phone", "bi-tablet", "bi-laptop"]);
  });

  it("keeps every control off for staff viewing the portal as the contact sees it", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open({ ...linkOnly, password: true, password_at: "2026-11-02T15:00:00Z" });
    const all = w.get("fieldset");
    expect(all.attributes("disabled")).toBeDefined();
    expect(all.findAll("button").map((b) => b.text())).toEqual(
      expect.arrayContaining(["Change", "Remove", "Sign out everywhere else"]),
    );
  });
});
