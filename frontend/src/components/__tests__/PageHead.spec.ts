// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import PageHead from "@/components/PageHead.vue";

describe("the head of a page", () => {
  it("has the title, the line under it and what can be done from it", () => {
    const wrapper = mount(PageHead, {
      props: { title: "Customers", sub: "2 customers" },
      slots: { actions: "<button>New customer</button>" },
    });
    expect(wrapper.find("h1").text()).toBe("Customers");
    expect(wrapper.find(".bc-sub").text()).toBe("2 customers");
    expect(wrapper.find(".bc-acts button").text()).toBe("New customer");
  });

  it("draws a title that is more than words in its slot", () => {
    const wrapper = mount(PageHead, {
      props: { title: "Harbor & Pine Dental" },
      slots: { title: '<span class="bc-org">HP</span><span>Harbor &amp; Pine Dental</span>' },
    });
    expect(wrapper.find("h1 .bc-org").text()).toBe("HP");
    expect(wrapper.find("h1").text()).toBe("HPHarbor & Pine Dental");
    expect(wrapper.find(".bc-sub").exists()).toBe(false);
    expect(wrapper.find(".bc-acts").exists()).toBe(false);
  });

  it("is a level down for a section of a page in sections", () => {
    const wrapper = mount(PageHead, { props: { title: "General", section: true } });
    expect(wrapper.find("h2").text()).toBe("General");
    expect(wrapper.find("h1").exists()).toBe(false);
    expect(wrapper.classes()).toContain("mb-3");
  });
});
