// SPDX-License-Identifier: Apache-2.0
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, URL } from "node:url";

import vue from "@vitejs/plugin-vue";
import { defineConfig, type Plugin } from "vite";

// emptyOutDir wipes build/spa on every build, and that directory has to contain a tracked .gitkeep: //go:embed all:spa
// needs at least one file to embed, so a clean checkout without it does not compile at all. Restoring the file after
// the bundle is written keeps builds clean without breaking the checkout.
function keepEmbedDirectory(outDir: string): Plugin {
  return {
    name: "keep-embed-directory",
    apply: "build",
    closeBundle() {
      fs.mkdirSync(outDir, { recursive: true });
      fs.writeFileSync(path.join(outDir, ".gitkeep"), "");
    },
  };
}

// The interface is two pages, each an application of its own: the site's (index.html) and admin's (admin.html). The
// Go server sends admin's for /admin and every address under it, and Vite's own fallback sends index.html for any
// address it has no file for, so in development admin's addresses are given admin's page here, before that fallback. A
// request is taken for a page as that fallback takes one: a GET or HEAD that accepts HTML.
function adminPage(): Plugin {
  return {
    name: "admin-page",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const address = (req.url ?? "").split(/[?#]/, 1)[0] ?? "";
        const accept = req.headers.accept ?? "";
        const page = accept === "" || accept.includes("text/html") || accept.includes("*/*");
        if ((req.method === "GET" || req.method === "HEAD") && page && /^\/admin(\/|$)/.test(address)) {
          req.url = "/admin.html";
        }
        next();
      });
    },
  };
}

// Straight into the Go tree. //go:embed cannot reach outside its own package directory, so the built files have to
// land beside build/embed.go rather than in a dist/ here that something then copies: a copy step is a step that can be
// skipped, and skipping it produces a binary that builds cleanly and serves a 404.
const OUT_DIR = path.resolve(import.meta.dirname, "../build/spa");

// Where the Go server that the interface is developed against listens: 8080, its default. BILLCYCLE_DEV_API points the
// development server at another, for a second checkout or a port that is taken.
const SERVER = process.env.BILLCYCLE_DEV_API || "http://127.0.0.1:8080";

export default defineConfig(({ mode }) => ({
  base: "/",
  plugins: [vue(), keepEmbedDirectory(OUT_DIR), adminPage()],

  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },

  css: {
    preprocessorOptions: {
      scss: {
        // Bootstrap 5.3 is still written against the old Sass module system and emits several hundred deprecation
        // warnings on every build. They are upstream's to fix and there is nothing actionable here, so they are
        // silenced rather than left to bury a warning that does matter. Revisit when Bootstrap moves to @use.
        silenceDeprecations: ["import", "global-builtin", "color-functions", "if-function"],
        quietDeps: true,
      },
    },
  },

  build: {
    outDir: OUT_DIR,
    emptyOutDir: true,
    // Nothing is inlined into the script or the stylesheet: every imported file is one of its own under assets/, named
    // by its contents, so a browser keeps it for good and a change to the stylesheet does not fetch the fonts again.
    assetsInlineLimit: 0,
    sourcemap: mode !== "production",

    rolldownOptions: {
      // The two pages. What they share (Vue, the router, the stores, the stylesheet and its fonts) is built into files of
      // its own that both load, so a browser that has opened one has most of the other.
      input: {
        site: path.resolve(import.meta.dirname, "index.html"),
        admin: path.resolve(import.meta.dirname, "admin.html"),
      },
      output: {
        // Content-hashed names, which is what lets the Go side serve everything under assets/ with a one-year
        // immutable cache.
        entryFileNames: "assets/js/[hash].js",
        chunkFileNames: "assets/js/[hash].js",
        assetFileNames: (info) => {
          const name = info.names?.[0] ?? "";
          if (name.endsWith(".css")) return "assets/css/[hash][extname]";
          if (/\.(woff2?|ttf|eot)$/.test(name)) return "assets/fonts/[hash][extname]";
          if (/\.(png|jpe?g|gif|svg|webp|avif|ico)$/.test(name)) return "assets/img/[hash][extname]";
          return "assets/[hash][extname]";
        },
      },
    },
  },

  server: {
    // A port of its own, and no other: a server that quietly took the next free port would be one the Go server's links
    // and the proxy below know nothing of.
    host: "127.0.0.1",
    port: 18086,
    strictPort: true,
    // Same origin in development as in production, so there is no CORS to configure, the cookies are the page's own,
    // and the API client needs no base URL. These are the paths the Go server answers itself: the brand's pictures
    // among them.
    proxy: {
      "/api": SERVER,
      "/brand": SERVER,
      "/health": SERVER,
    },
  },
}));
