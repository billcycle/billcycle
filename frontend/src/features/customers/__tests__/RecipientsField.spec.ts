// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent, h, ref } from "vue";

import RecipientsField from "@/features/customers/components/RecipientsField.vue";

// Draws the field over a list of addresses, as the form does, and gives back the list as it changes.
function field(start: string[] = []) {
  const addresses = ref([...start]);
  const wrapper = mount(
    defineComponent({
      setup: () => () =>
        h(RecipientsField, {
          id: "to",
          placeholder: "Add a recipient",
          invalid: false,
          modelValue: addresses.value,
          "onUpdate:modelValue": (v: string[]) => (addresses.value = v),
        }),
    }),
    { attachTo: document.body },
  );
  return { wrapper, addresses, box: wrapper.find("input") };
}

describe("who a customer's invoices go to", () => {
  it("shows each address as a chip that can be taken off", async () => {
    const { wrapper, addresses } = field(["billing@harborpine.example", "dana@harborpine.example"]);
    const chips = wrapper.findAll(".badge");
    expect(chips.map((c) => c.text())).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    const close = chips[0]!.find("button");
    expect(close.attributes("aria-label")).toBe("Take off billing@harborpine.example");
    await close.trigger("click");
    expect(addresses.value).toEqual(["dana@harborpine.example"]);
    expect(document.activeElement).toBe(wrapper.find("input").element);
    wrapper.unmount();
  });

  it.each([
    ["Enter", "Enter"],
    ["a comma", ","],
    ["a semicolon", ";"],
    ["a space", " "],
  ])("puts an address in when %s ends it", async (_, key) => {
    const { wrapper, addresses, box } = field();
    await box.setValue("dana@harborpine.example");
    const event = new KeyboardEvent("keydown", { key, cancelable: true });
    box.element.dispatchEvent(event);
    await wrapper.vm.$nextTick();
    expect(addresses.value).toEqual(["dana@harborpine.example"]);
    expect(event.defaultPrevented).toBe(true);
    expect((box.element as HTMLInputElement).value).toBe("");
    wrapper.unmount();
  });

  it("lets Enter in an empty box send the form", async () => {
    const { wrapper, addresses, box } = field(["billing@harborpine.example"]);
    const event = new KeyboardEvent("keydown", { key: "Enter", cancelable: true });
    box.element.dispatchEvent(event);
    expect(event.defaultPrevented).toBe(false);
    expect(addresses.value).toEqual(["billing@harborpine.example"]);
    wrapper.unmount();
  });

  it("puts in what was typed when the field is left, once whatever its case", async () => {
    const { wrapper, addresses, box } = field(["dana@harborpine.example"]);
    await box.setValue("Dana@HarborPine.example");
    await box.trigger("blur");
    expect(addresses.value).toEqual(["dana@harborpine.example"]);
    await box.setValue("front@harborpine.example");
    await box.trigger("blur");
    expect(addresses.value).toEqual(["dana@harborpine.example", "front@harborpine.example"]);
    await box.trigger("blur");
    expect(addresses.value).toHaveLength(2);
    wrapper.unmount();
  });

  it("takes the last address off with Backspace in the empty box, and nothing when something is typed", async () => {
    const { wrapper, addresses, box } = field(["billing@harborpine.example", "dana@harborpine.example"]);
    await box.setValue("fr");
    await box.trigger("keydown", { key: "Backspace" });
    expect(addresses.value).toHaveLength(2);
    await box.setValue("");
    await box.trigger("keydown", { key: "Backspace" });
    expect(addresses.value).toEqual(["billing@harborpine.example"]);
    await box.trigger("keydown", { key: "a" });
    expect(addresses.value).toEqual(["billing@harborpine.example"]);
    wrapper.unmount();
  });

  it("splits several pasted at once into chips, and leaves one pasted alone to the box", async () => {
    const { wrapper, addresses, box } = field();
    const paste = (text: string): ClipboardEvent => {
      const event = new Event("paste", { cancelable: true }) as ClipboardEvent;
      Object.defineProperty(event, "clipboardData", { value: { getData: () => text } });
      box.element.dispatchEvent(event);
      return event;
    };
    expect(paste("dana@harborpine.example").defaultPrevented).toBe(false);
    expect(addresses.value).toEqual([]);
    expect(
      paste("dana@harborpine.example, front@harborpine.example;\nbilling@harborpine.example").defaultPrevented,
    ).toBe(true);
    await wrapper.vm.$nextTick();
    expect(addresses.value).toEqual([
      "dana@harborpine.example",
      "front@harborpine.example",
      "billing@harborpine.example",
    ]);
    const empty = new Event("paste", { cancelable: true });
    box.element.dispatchEvent(empty);
    expect(empty.defaultPrevented).toBe(false);
    wrapper.unmount();
  });

  it("goes to the box when the space beside the chips is clicked, and is marked when refused", async () => {
    const addresses = ref<string[]>([]);
    const wrapper = mount(RecipientsField, {
      props: {
        id: "to",
        placeholder: "Add a recipient",
        invalid: true,
        describedby: "help",
        modelValue: addresses.value,
      },
      attachTo: document.body,
    });
    expect(wrapper.classes()).toContain("is-invalid");
    // The chips are named as a customer's form names them, unless the field is named otherwise.
    expect(wrapper.attributes("aria-label")).toBe("Send invoices to");
    await wrapper.setProps({ label: "Send to" });
    expect(wrapper.attributes("aria-label")).toBe("Send to");
    expect(wrapper.find("input").attributes("aria-describedby")).toBe("help");
    expect(wrapper.find("input").attributes("placeholder")).toBe("Add a recipient");
    await wrapper.trigger("click");
    expect(document.activeElement).toBe(wrapper.find("input").element);
    wrapper.unmount();
  });
});
