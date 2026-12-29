// SPDX-License-Identifier: Apache-2.0
import { defineConfig, devices } from "@playwright/test";

import { ADDRESS } from "./e2e/server";

// The pages of the interface, in real browsers, against the real server with the interface built into it, on a port of
// its own (e2e/server.ts). The server is started once for all of them (e2e/global-setup.ts) on a database that is thrown
// away afterwards. `make e2e` builds the binary first; `npm run e2e` needs it built.
export default defineConfig({
  testDir: "./e2e",
  globalSetup: "./e2e/global-setup.ts",
  fullyParallel: true,
  // The longest take 12 s on four fast cores, and GitHub's machines are slower; so is what is written to their disks.
  timeout: 60_000,
  expect: { timeout: 10_000 },
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  // GitHub's reporter writes a failure as an annotation on the line that failed, which only GitHub Actions shows.
  reporter: process.env.GITHUB_ACTIONS ? "github" : "list",
  use: {
    baseURL: ADDRESS,
    // Money and dates are written in the browser's own locale. One for every machine the tests run on, so that what a
    // test reads is the same everywhere.
    locale: "en-US",
    trace: "retain-on-failure",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    // Firefox runs with reduced motion, which some people ask their system for, and Chromium with none asked, so that
    // windows are opened both ways. One takes the focus once it has opened, and on a busy machine Firefox could lose to
    // that what a test typed while it was opening.
    { name: "firefox", use: { ...devices["Desktop Firefox"], contextOptions: { reducedMotion: "reduce" } } },
  ],
});
