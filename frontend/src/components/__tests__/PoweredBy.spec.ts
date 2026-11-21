// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import PoweredBy from "@/components/PoweredBy.vue";

describe("Powered by BillCycle", () => {
  it("opens the project's page on GitHub in a tab of its own, and never says where it was pressed", () => {
    const link = mount(PoweredBy).get("a");
    expect(link.attributes()).toMatchObject({
      href: "https://github.com/billcycle/billcycle",
      target: "_blank",
      rel: "noopener noreferrer",
      "aria-label": "Powered by BillCycle, on GitHub (opens in a new tab)",
    });
    expect(link.get(".bc-logo").attributes("title")).toBe("Powered by BillCycle");
    expect(link.find("svg").exists()).toBe(true);
  });
});
