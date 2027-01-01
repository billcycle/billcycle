// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import adminHtml from "../../../admin.html?raw";
import indexHtml from "../../../index.html?raw";

import { app } from "@/content/app";
import { useThemeStore } from "@/stores/theme";

// The system's preference, as the test sets it, and who listens for it to change.
let systemDark = false;
let listeners: (() => void)[] = [];

beforeEach(() => {
  systemDark = false;
  listeners = [];
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: systemDark,
    media: query,
    addEventListener: (_: string, listener: () => void) => listeners.push(listener),
  }));
  localStorage.clear();
  document.head.innerHTML = '<meta name="theme-color" content="" data-light="#f3f4f7" data-dark="#0e1017">';
  document.documentElement.removeAttribute("data-bs-theme");
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const drawn = (): string | null => document.documentElement.getAttribute("data-bs-theme");
const bar = (): string | null => document.querySelector('meta[name="theme-color"]')?.getAttribute("content") ?? null;

describe("the colour mode", () => {
  it("is System until a choice is made, and System follows the system", () => {
    systemDark = true;
    const theme = useThemeStore();
    theme.init();
    expect([theme.mode, drawn(), bar()]).toEqual(["auto", "dark", "#0e1017"]);
  });

  it("is what this browser chose last time", () => {
    localStorage.setItem(app.themeKey, "dark");
    const theme = useThemeStore();
    theme.init();
    expect([theme.mode, drawn()]).toEqual(["dark", "dark"]);
  });

  it("is System in a browser that keeps nothing, where a choice still applies to the page", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("The operation is insecure.", "SecurityError");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("The quota has been exceeded.", "QuotaExceededError");
    });
    const theme = useThemeStore();
    theme.init();
    expect([theme.mode, drawn()]).toEqual(["auto", "light"]);
    theme.setMode("dark");
    expect([theme.mode, drawn()]).toEqual(["dark", "dark"]);
  });

  it("applies a choice at once, and keeps it in this browser", () => {
    const theme = useThemeStore();
    theme.init();
    theme.setMode("dark");
    expect([drawn(), bar(), localStorage.getItem(app.themeKey)]).toEqual(["dark", "#0e1017", "dark"]);
    theme.setMode("light");
    expect([drawn(), bar(), localStorage.getItem(app.themeKey)]).toEqual(["light", "#f3f4f7", "light"]);
  });

  it("follows the system as it changes only while it is System", () => {
    const theme = useThemeStore();
    theme.init();
    systemDark = true;
    listeners.forEach((heard) => heard());
    expect(drawn()).toBe("dark");

    theme.setMode("light");
    systemDark = false;
    listeners.forEach((heard) => heard());
    systemDark = true;
    listeners.forEach((heard) => heard());
    expect(drawn(), "a chosen mode stays when the system changes").toBe("light");
  });

  it("is kept under the key that both pages read before the first paint", () => {
    for (const page of [indexHtml, adminHtml]) {
      expect(page).toContain(`localStorage.getItem("${app.themeKey}")`);
    }
  });

  // Admin's page draws in the mode the site's does, from the same script and the same two colours for the browser's bar.
  it("is applied before the first paint the same way on both pages", () => {
    const script = (page: string) => /<script>([\s\S]*?)<\/script>/.exec(page)?.[1];
    const bar = (page: string) => /<meta name="theme-color"[^>]*>/.exec(page)?.[0];
    expect(script(adminHtml)).toBeDefined();
    expect(script(adminHtml)).toBe(script(indexHtml));
    expect(bar(adminHtml)).toBeDefined();
    expect(bar(adminHtml)).toBe(bar(indexHtml));
  });
});
