// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { Pictures, Setting, Settings, Value } from "@/features/settings/api";
import BrandingView from "@/features/settings/BrandingView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const stamp = { at: "2026-11-02T14:00:00Z", by: "Sam Ortiz" };
const setting = (name: string, value: Value, fallback: Value, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "number" ? "integer" : "text",
  value,
  default: fallback,
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: value === fallback ? null : stamp,
  ...more,
});
const none: Pictures = { logo: "", logo_dark: "", icon: "" };
const own: Pictures = {
  logo: "/brand/logo-1a.png",
  logo_dark: "/brand/logo_dark-2b.png",
  icon: "/brand/icon-3c.png",
};

// Settings › Branding as the server sends it: BillCycle's look, or with the values given.
function view(values: Record<string, Value> = {}, pictures: Pictures = none): Settings {
  const v = { logo: 0, logo_dark: 0, icon: 0, accent: "#2F5BFF", ...values };
  return {
    sections: [
      {
        name: "general",
        settings: [
          setting("business_name", "Fjord Works", "", { required: true }),
          setting("billing_email", "billing@fjord.example", "", { required: true }),
          setting("currency", "USD", "USD"),
        ],
      },
      {
        name: "branding",
        settings: [
          setting("logo", v.logo, 0),
          setting("logo_dark", v.logo_dark, 0),
          setting("icon", v.icon, 0),
          setting("accent", v.accent, "#2F5BFF"),
        ],
      },
    ],
    health: { mail: "ok" },
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
    pictures,
  };
}
const yours = (): Settings => view({ logo: 11, logo_dark: 12, icon: 13 }, own);

const Blank = { template: "<p>page</p>" };

async function open(settings = view(), me: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] }) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(json(settings));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      "general",
      "branding",
      "invoicing",
      "taxes",
      "payments",
      "autopay",
      "late-fees",
      "custom-fields",
      "portal",
      "templates",
      "mail",
      "signin",
      "team",
      "roles",
      "server",
    ].map((name) => ({ path: `/settings/${name}`, name: `admin-settings-${name}`, component: Blank })),
  });
  await router.push("/settings/branding");
  wrapper = mount(BrandingView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// row is the row found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text() === title);
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
// source is a row's source line as it reads.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
// lines are the contrast check's lines, as they read: what is checked, then how far apart it stands, and whether that
// passes.
const lines = (w: VueWrapper): string[] =>
  row(w, "Contrast check")
    .findAll("li")
    .map((li) =>
      li
        .findAll(":scope > span")
        .map((part) => part.text().replace(/\s+/g, " "))
        .join(" "),
    );
const bar = (w: VueWrapper): string => w.get(".bc-savebar .grow").text().replace(/\s+/g, " ");
const saveButton = (w: VueWrapper) => w.get<HTMLButtonElement>('button[type="submit"]').element;
const toasts = () => useToastsStore().items.map((i) => i.message);

// choose picks a file in a row's file input, as the browser's chooser does, and waits while it is read and uploaded.
async function choose(w: VueWrapper, title: string, file: File): Promise<void> {
  const input = row(w, title).get('input[type="file"]');
  Object.defineProperty(input.element, "files", { value: [file], configurable: true });
  await input.trigger("change");
  await vi.waitFor(() => expect(row(w, title).find(".spinner-border").exists()).toBe(false));
  await flushPromises();
}
const png = (name = "fjord-works.png") => new File(["\x89PNG"], name, { type: "image/png" });
const uploaded = (id: number, purpose: string) =>
  json({ id, purpose, name: "fjord-works.png", content_type: "image/png", bytes: 4, width: 1200, height: 232 }, 201);

// saved answers a save with the settings as they then stand.
const saved = (values: Record<string, Value>, pictures: Pictures | null) => {
  const settings = view(values, pictures ?? none);
  for (const s of settings.sections[1]!.settings) {
    if (s.name in values) s.changed = { at: "2026-12-07T15:00:00Z", by: "Sam Ortiz" };
  }
  return json({ changed: Object.keys(values), cleared: [], settings: { ...settings, pictures } });
};
function patched(call: number): { method: string; path: string; body: unknown } {
  const [path, init] = fetchMock.mock.calls[call]!;
  return { method: init!.method!, path: String(path), body: JSON.parse(String(init!.body)) };
}

describe("Settings › Branding", () => {
  it("shows BillCycle's look until the business uploads its own", async () => {
    const w = await open();
    expect(w.get(".bc-head.mb-3 .bc-sub").text()).toBe(
      "How Fjord Works looks to customers: the logo, and the colour of buttons and links.",
    );
    const logo = row(w, "Logo");
    expect(logo.find(".bc-logo svg").exists()).toBe(true);
    expect(logo.text()).toContain("On documents now, until you upload yours");
    expect(logo.findAll(".bc-upload > span").map((s) => s.text())).toEqual([
      "Drop your logo here, or choose a file",
      "SVG, or PNG at least 400 pixels wide",
    ]);
    expect(source(w, "Logo")).toBe("Default: BillCycle's logo");
    expect(row(w, "Logo for dark grounds").get(".bc-upload > span").text()).toBe(
      "Drop a light version here, or choose a file",
    );
    expect(source(w, "Logo for dark grounds")).toBe("Default: none");
    expect(row(w, "Icon").get("p").text()).toBe("Square: in the browser's tab.");
    expect(row(w, "Icon").find(".bc-logo.icon").exists()).toBe(true);
    expect(row(w, "Icon").get("button").text()).toBe("Add an icon");
    expect(source(w, "Icon")).toBe("Default: BillCycle's icon");

    expect(row(w, "Accent colour").get("p").text()).toBe("BillCycle's signal blue.");
    expect(source(w, "Accent colour")).toBe("Default: #2F5BFF, signal blue");
    expect(lines(w)).toEqual([
      "On light pages, #2F5BFF 5.1:1 Passes",
      "On dark pages, #6E8BFF, a lighter shade 5.6:1 Passes",
    ]);
    expect(source(w, "Contrast check")).toBe("Worked out from the colour as typed");
    const buttons = row(w, "Contrast check").findAll(".btn-primary");
    expect(buttons.map((b) => b.text())).toEqual(["Pay $2,337.30", "Pay $2,337.30"]);
    expect(buttons[0]!.attributes("style")).toContain("--bs-btn-bg: #2F5BFF");
    expect(buttons[0]!.attributes("style")).toContain("--bs-btn-color: #FFFFFF");
    expect(buttons[1]!.attributes("style")).toContain("--bs-btn-bg: #6E8BFF");
    expect(buttons[1]!.attributes("style")).toContain("--bs-btn-color: #0E1017");
    expect(row(w, "Contrast check").get(".row").attributes()).toHaveProperty("inert");

    const foot = row(w, "At the foot");
    expect(foot.get("p").text()).toBe(
      "Shown at the foot of the portal, documents and emails once your own logo is in use. While BillCycle's logo is up top, it would say the same thing twice.",
    );
    expect(
      foot
        .get(".border")
        .findAll(":scope > span")
        .map((s) => s.text()),
    ).toEqual(["Fjord Works · billing@fjord.example", "Not shown"]);
    expect(source(w, "At the foot")).toBe("Always, with your own logo");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
    expect(saveButton(w).disabled).toBe(true);
  });

  it("shows the pictures the business uploaded, with Powered by at the foot", async () => {
    const w = await open(yours());
    const logo = row(w, "Logo");
    expect(logo.get(".border[data-bs-theme=light] img").attributes()).toMatchObject({
      src: "/brand/logo-1a.png",
      alt: "Your logo",
    });
    expect(logo.findAll("button").map((b) => b.text())).toEqual(["Replace", "Use BillCycle's logo", "Reset"]);
    expect(source(w, "Logo")).toBe("Changed by Sam Ortiz, Nov 2 · default BillCycle's logo Reset");
    const dark = row(w, "Logo for dark grounds");
    expect(dark.get(".border[data-bs-theme=dark] img").attributes("src")).toBe("/brand/logo_dark-2b.png");
    expect(source(w, "Logo for dark grounds")).toBe("Changed by Sam Ortiz, Nov 2 · default none Reset");
    expect(row(w, "Icon").get("img").attributes("src")).toBe("/brand/icon-3c.png");
    expect(row(w, "Icon").get("button").text()).toBe("Replace");
    const foot = row(w, "At the foot");
    expect(foot.get("p").text()).toBe(
      "Shown at the foot of the portal, documents and emails, because your own logo is in use. It links to BillCycle on GitHub.",
    );
    expect(foot.get("a > .bc-logo").attributes("title")).toBe("Powered by BillCycle");
    expect(foot.text()).not.toContain("Not shown");
  });

  it("uploads a picture chosen, shows it, and saves it", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(uploaded(21, "logo"));
    await choose(w, "Logo", png());
    const [path, init] = fetchMock.mock.calls[1]!;
    expect(path).toBe("/api/v1/admin/settings/branding/files");
    expect(init!.method).toBe("POST");
    const form = init!.body as FormData;
    expect(form.get("purpose")).toBe("logo");
    expect((form.get("file") as File).name).toBe("fjord-works.png");

    const logo = row(w, "Logo");
    expect(logo.classes()).toContain("dirty");
    expect(logo.get("img").attributes("src")).toMatch(/^data:image\/png;base64,/);
    expect(source(w, "Logo")).toBe("Not saved yet · was BillCycle's logo");
    expect(row(w, "At the foot").get("p").text()).toContain("because your own logo is in use");
    expect(bar(w)).toBe("1 unsaved change");

    fetchMock.mockResolvedValueOnce(saved({ logo: 21 }, { ...none, logo: "/brand/logo-9f.png" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(patched(2)).toEqual({ method: "PATCH", path: "/api/v1/admin/settings/branding", body: { logo: 21 } });
    expect(toasts()).toEqual(["Saved."]);
    expect(row(w, "Logo").classes()).not.toContain("dirty");
    expect(source(w, "Logo")).toBe("Changed by Sam Ortiz, Dec 7 · default BillCycle's logo Reset");
  });

  it("shows a picture saved from where the server serves it, and keeps it when a save could not say where", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(uploaded(22, "icon"));
    await choose(w, "Icon", png("icon.png"));
    fetchMock.mockResolvedValueOnce(saved({ icon: 22 }, null));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Icon").get("img").attributes("src")).toMatch(/^data:image\/png;base64,/);
    // Read again, the page has only the server's word for where it is.
    wrapper?.unmount();
    const again = await open(view({ icon: 22 }, { ...none, icon: "/brand/icon-4d.png" }));
    expect(row(again, "Icon").get("img").attributes("src")).toBe("/brand/icon-4d.png");
  });

  it("says why a picture was refused, beside its row", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(
      json(
        {
          code: "validation_failed",
          error: "A logo must be at least 400 pixels wide; this one is 200.",
          details: { field: "file" },
        },
        422,
      ),
    );
    await choose(w, "Logo", png());
    expect(row(w, "Logo").get(".invalid-feedback").text()).toBe(
      "A logo must be at least 400 pixels wide; this one is 200.",
    );
    expect(row(w, "Logo").classes()).not.toContain("dirty");

    await choose(w, "Logo for dark grounds", new File(["<html>"], "logo.svg", { type: "image/svg+xml" }));
    expect(row(w, "Logo for dark grounds").get(".invalid-feedback").text()).toBe(
      "The file is not an SVG that can be read. Try it again as a PNG.",
    );
    expect(fetchMock).toHaveBeenCalledTimes(2);

    // Discarding the changes takes what was said away too.
    await row(w, "Accent colour").get("input").setValue("#197F64");
    await w.get(".bc-savebar").get("button.btn-outline-secondary").trigger("click");
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect((row(w, "Accent colour").get("input").element as HTMLInputElement).value).toBe("#2F5BFF");
  });

  it("goes back to BillCycle's logo, and puts a default back with Reset", async () => {
    const w = await open(yours());
    await row(w, "Logo").get("button.btn-link").trigger("click");
    expect(source(w, "Logo")).toBe("Not saved yet · was your logo");
    expect(row(w, "Logo").find(".bc-upload").exists()).toBe(true);
    expect(row(w, "At the foot").text()).toContain("Not shown");
    await row(w, "Icon").get(".src button").trigger("click");
    expect(source(w, "Icon")).toBe("Not saved yet · was your icon");
    expect(row(w, "Icon").find(".bc-logo.icon").exists()).toBe(true);
    await row(w, "Logo for dark grounds").get(".src button").trigger("click");
    expect(source(w, "Logo for dark grounds")).toBe("Not saved yet · was your light version");
    expect(bar(w)).toBe("3 unsaved changes");

    fetchMock.mockResolvedValueOnce(saved({ logo: 0, logo_dark: 0, icon: 0 }, none));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(patched(1).body).toEqual({ logo: 0, logo_dark: 0, icon: 0 });
  });

  it("replaces the pictures it has, each in its place, and saves them together", async () => {
    const w = await open(yours());
    fetchMock.mockResolvedValueOnce(uploaded(31, "logo"));
    await choose(w, "Logo", png());
    expect(row(w, "Logo").get(".border[data-bs-theme=light] img").attributes("src")).toMatch(
      /^data:image\/png;base64,/,
    );
    expect(source(w, "Logo")).toBe("Not saved yet · was your logo");
    fetchMock.mockResolvedValueOnce(uploaded(32, "logo_dark"));
    await choose(w, "Logo for dark grounds", png("fjord-works-light.png"));
    expect((fetchMock.mock.calls[2]![1]!.body as FormData).get("purpose")).toBe("logo_dark");
    expect(row(w, "Logo for dark grounds").get(".border[data-bs-theme=dark] img").attributes("src")).toMatch(
      /^data:image\/png;base64,/,
    );
    fetchMock.mockResolvedValueOnce(saved({ logo: 31, logo_dark: 32, icon: 13 }, own));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(patched(3).body).toEqual({ logo: 31, logo_dark: 32 });
  });

  it("puts BillCycle's logo and colour back with Reset", async () => {
    const w = await open(view({ logo: 11, accent: "#197F64" }, own));
    expect(source(w, "Accent colour")).toBe("Changed by Sam Ortiz, Nov 2 · default #2F5BFF, signal blue Reset");
    await row(w, "Logo").get(".src button").trigger("click");
    expect(row(w, "Logo").find(".bc-logo svg").exists()).toBe(true);
    await row(w, "Accent colour").get(".src button").trigger("click");
    expect((row(w, "Accent colour").get("input").element as HTMLInputElement).value).toBe("#2F5BFF");
    expect(source(w, "Accent colour")).toBe("Not saved yet · was #197F64");
    fetchMock.mockResolvedValueOnce(saved({ logo: 0, accent: "#2F5BFF" }, none));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(patched(1).body).toEqual({ logo: 0, accent: "#2F5BFF" });
  });

  it("holds Save for a colour too faint on light pages, and offers the nearest shade that passes", async () => {
    const w = await open();
    const input = row(w, "Accent colour").get("input");
    await input.setValue("#20C997");
    expect(row(w, "Accent colour").get("p").text()).toBe("Typed in from a brand guide.");
    expect(input.classes()).toContain("is-invalid");
    expect(source(w, "Accent colour")).toBe("Not saved yet · was #2F5BFF, signal blue");
    expect(lines(w)).toEqual(["On light pages, #20C997 2.1:1 Too faint", "On dark pages, #20C997 8.2:1 Passes"]);
    const alert = w.get('[role="alert"]');
    expect(alert.get(".flex-grow-1").text().replace(/\s+/g, " ")).toBe(
      "Too faint on light pages. White on #20C997 is 2.1:1. The nearest shade that passes is #197F64, at 4.9:1.",
    );
    expect(alert.get("button").text()).toBe("Use #197F64");
    expect(alert.get(".bc-swatch").attributes("style")).toContain("--c: #197F64");
    expect(bar(w)).toBe("1 unsaved change · pick a colour that passes the contrast check");
    expect(saveButton(w).disabled).toBe(true);
    await w.get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await alert.get("button").trigger("click");
    expect((input.element as HTMLInputElement).value).toBe("#197F64");
    expect(lines(w)).toEqual([
      "On light pages, #197F64 4.9:1 Passes",
      "On dark pages, #3C927B, a lighter shade 4.6:1 Passes",
    ]);
    expect(w.find('[role="alert"]').exists()).toBe(false);
    expect(saveButton(w).disabled).toBe(false);
    fetchMock.mockResolvedValueOnce(saved({ accent: "#197F64" }, none));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(patched(1).body).toEqual({ accent: "#197F64" });
  });

  it("holds Save for a colour it cannot read, and writes one as the server keeps it", async () => {
    const w = await open();
    const input = row(w, "Accent colour").get("input");
    await input.setValue("#2F5B");
    expect(row(w, "Contrast check").get("[data-test=contrast]").text()).toBe(
      "Write the colour as # and six hex digits, such as #2F5BFF.",
    );
    expect(row(w, "Accent colour").get(".bc-swatch").attributes("style")).toContain("--c: transparent");
    expect(bar(w)).toBe("1 unsaved change · write the colour as # and six hex digits");
    // The previews keep the colour saved.
    expect(row(w, "Contrast check").get(".btn-primary").attributes("style")).toContain("--bs-btn-bg: #2F5BFF");

    await input.setValue(" #7a1fa2 ");
    await input.trigger("change");
    expect((input.element as HTMLInputElement).value).toBe("#7A1FA2");
    expect(lines(w)).toEqual([
      "On light pages, #7A1FA2 8.2:1 Passes",
      "On dark pages, #A96DC3, a lighter shade 4.7:1 Passes",
    ]);
  });

  it("says a refusal beside the setting the server names, or above the bar", async () => {
    const w = await open(yours());
    await row(w, "Accent colour").get("input").setValue("#197F64");
    const refused = (setting: string) =>
      json({ code: "validation_failed", error: "That picture is gone.", details: { setting } }, 422);
    fetchMock.mockResolvedValueOnce(refused("accent"));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Accent colour").get(".invalid-feedback").text()).toBe("That picture is gone.");
    fetchMock.mockResolvedValueOnce(refused("elsewhere"));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get(".bc-set-pad .alert-danger").text()).toBe("That picture is gone.");
  });

  it("lets a role that may only look see the branding, not change it", async () => {
    const w = await open(yours(), sam);
    expect(w.get("fieldset").attributes()).toHaveProperty("disabled");
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    await w.get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("says what failed when the settings cannot be read", async () => {
    useAdminSessionStore().me = sam;
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: Blank }] });
    wrapper = mount(BrandingView, {
      global: { plugins: [router], stubs: { SettingsPage: { template: "<div><slot /></div>" } } },
    });
    await flushPromises();
    expect(wrapper.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
  });
});
