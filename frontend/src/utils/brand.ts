// SPDX-License-Identifier: Apache-2.0
// The business's look in the site's page: the accent's colours, which the site's stylesheet points Bootstrap's primary
// colour at (styles/accent.scss), and its icon in the browser's tab. The server writes both into the page as it sends
// it (api/ui), so that the first paint is the business's; Vite's dev server does not, so the page writes the same once
// the business's facts come (main.ts). Admin's page never does: admin keeps BillCycle's look.
import { valid, type Accent } from "@/utils/contrast";

// brandStyle is the accent as custom properties for the light scheme and the dark one, written exactly as the server
// writes them (services/brand/style.go): both are held to one table of cases (services/brand/testdata/contrast.json).
export function brandStyle(a: Accent): string {
  const properties = (c: string, on: string): string => {
    const rgb = [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16)).join(",");
    return `--bc-brand:${c};--bc-brand-rgb:${rgb};--bc-brand-on:${on}`;
  };
  return (
    `:root,[data-bs-theme=light]{${properties(a.light, a.on_light)}}` +
    `[data-bs-theme=dark]{${properties(a.dark, a.on_dark)}}`
  );
}

// The look showBrand writes: the accent, and the icon, "" for BillCycle's.
export interface Look {
  accent: Accent;
  icon: string;
}

// showBrand writes the business's look into the page: the accent's style, in the one the server wrote or a new one,
// and its own icon in place of the page's. A colour that is not one is left as it was rather than written into a rule.
export function showBrand(look: Look, doc: Document = document): void {
  const a = look.accent;
  if ([a.light, a.on_light, a.dark, a.on_dark].every(valid)) {
    let style = doc.getElementById("bc-brand");
    if (!style) {
      style = doc.createElement("style");
      style.id = "bc-brand";
      doc.head.append(style);
    }
    style.textContent = brandStyle(a);
  }
  if (look.icon) {
    for (const link of doc.head.querySelectorAll('link[rel="icon"], link[rel="apple-touch-icon"]')) {
      link.remove();
    }
    for (const rel of ["icon", "apple-touch-icon"]) {
      const link = doc.createElement("link");
      link.rel = rel;
      link.href = look.icon;
      if (rel === "icon") {
        link.type = "image/png";
      }
      doc.head.append(link);
    }
  }
}
