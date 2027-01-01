// SPDX-License-Identifier: Apache-2.0
import { fileURLToPath } from "node:url";

import { configDefaults, defineConfig, mergeConfig } from "vitest/config";

import viteConfig from "./vite.config.ts";

// The interface shows a moment as the computer's clock has it, and the tests name the day they see. So they run in one
// time zone on every computer. It is behind UTC: a day that is taken for UTC's shows there as the day before, and is
// found.
process.env.TZ = "America/New_York";

// The tests run on the build's own configuration, so the @ alias and the Vue plugin are the ones the interface is built
// with.
export default defineConfig((env) =>
  mergeConfig(viteConfig(env), {
    test: {
      environment: "jsdom",
      setupFiles: ["./src/__tests__/setup.ts"],
      // The end-to-end tests are Playwright's.
      exclude: [...configDefaults.exclude, "e2e/**"],
      root: fileURLToPath(new URL("./", import.meta.url)),
      // npm test measures how much of src/ the tests reach, the files that no test loads among them, and fails below
      // these floors, as make cover-check does for the Go code. Each is just under where the suite stands: raise them
      // as it grows, and never lower one. The summary is all a run says; README.md says how to see which lines no test
      // reaches.
      coverage: {
        provider: "v8",
        include: ["src/**/*.{ts,vue}"],
        exclude: ["src/**/__tests__/**", "src/**/*.d.ts"],
        reporter: ["text-summary"],
        thresholds: { statements: 99.5, branches: 95.9, functions: 99.6, lines: 99.4 },
      },
    },
  }),
);
