// SPDX-License-Identifier: Apache-2.0
import { fileURLToPath } from "node:url";

import { configDefaults, defineConfig, mergeConfig } from "vitest/config";

import viteConfig from "./vite.config.ts";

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
        thresholds: { statements: 96.9, branches: 93.1, functions: 94.6, lines: 96.8 },
      },
    },
  }),
);
