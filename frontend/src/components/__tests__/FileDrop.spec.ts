// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import FileDrop from "@/components/FileDrop.vue";

const logo = new File(["\x89PNG"], "logo.png", { type: "image/png" });

// choose sets file in the page's file input, as the browser's chooser does, and says it changed.
async function choose(wrapper: ReturnType<typeof mount>, file: File): Promise<void> {
  const input = wrapper.get('input[type="file"]');
  Object.defineProperty(input.element, "files", { value: [file], configurable: true });
  await input.trigger("change");
}

describe("a file dropped or chosen", () => {
  it("is a box saying what to drop, and what it takes", () => {
    const box = mount(FileDrop, {
      props: { accept: "image/png,image/svg+xml", what: "your logo", hint: "SVG, or PNG at least 400 pixels wide" },
    });
    expect(box.findAll(".bc-upload > span").map((line) => line.text())).toEqual([
      "Drop your logo here, or choose a file",
      "SVG, or PNG at least 400 pixels wide",
    ]);
    expect(box.get('input[type="file"]').attributes("accept")).toBe("image/png,image/svg+xml");
  });

  it("hands on a file chosen, and lets the same one be chosen again", async () => {
    const box = mount(FileDrop, { props: { accept: "image/png" } });
    await choose(box, logo);
    expect(box.emitted("choose")).toEqual([[logo]]);
    expect((box.get('input[type="file"]').element as HTMLInputElement).value).toBe("");
  });

  it("hands on a file dropped on the box, and shows it held over it", async () => {
    const box = mount(FileDrop, { props: { accept: "image/png" } });
    await box.get(".bc-upload").trigger("dragover");
    expect(box.get(".bc-upload").classes()).toContain("over");
    await box.get(".bc-upload").trigger("dragleave");
    expect(box.get(".bc-upload").classes()).not.toContain("over");
    await box.get(".bc-upload").trigger("drop", { dataTransfer: { files: [logo] } });
    expect(box.emitted("choose")).toEqual([[logo]]);
  });

  it("opens the chooser from its link, or from a button in its place", async () => {
    let opened = 0;
    const box = mount(FileDrop, { props: { accept: "image/png" }, attachTo: document.body });
    box.get('input[type="file"]').element.addEventListener("click", () => (opened += 1));
    await box.get(".bc-upload .btn-link").trigger("click");
    const button = mount(FileDrop, { props: { accept: "image/png", button: "Add an icon", icon: "upload" } });
    button.get('input[type="file"]').element.addEventListener("click", () => (opened += 1));
    expect(button.get("button").text()).toBe("Add an icon");
    expect(button.find(".bi-upload").exists()).toBe(true);
    await button.get("button").trigger("click");
    await button.get("button").trigger("drop", { dataTransfer: { files: [logo] } });
    expect(opened).toBe(2);
    expect(button.emitted("choose")).toEqual([[logo]]);
    box.unmount();
  });

  it("says other words in its slot, which open the chooser", async () => {
    let opened = 0;
    const box = mount(FileDrop, {
      props: { accept: "image/png" },
      slots: {
        default: `<template #default="{ open }"><i class="bi bi-upload"></i><button type="button" @click="open">Attach the email</button></template>`,
      },
    });
    box.get('input[type="file"]').element.addEventListener("click", () => (opened += 1));
    expect(box.find(".bi-cloud-arrow-up").exists()).toBe(false);
    expect(box.get(".bc-upload").text()).toBe("Attach the email");
    await box.get(".bc-upload button").trigger("click");
    expect(opened).toBe(1);
  });

  it("opens no chooser while it is turned off, whatever its slot's button says", async () => {
    let opened = 0;
    const box = mount(FileDrop, {
      props: { accept: "image/png", disabled: true },
      slots: {
        default: `<template #default="{ open }"><button type="button" @click="open">Attach the email</button></template>`,
      },
    });
    box.get('input[type="file"]').element.addEventListener("click", () => (opened += 1));
    await box.get(".bc-upload button").trigger("click");
    await box.get(".bc-upload").trigger("drop", { dataTransfer: { files: [logo] } });
    expect(opened).toBe(0);
    expect(box.emitted("choose")).toBeUndefined();
  });

  it("lets a file be held over its button, which the browser otherwise refuses", () => {
    const button = mount(FileDrop, { props: { accept: "image/png", button: "Replace" } });
    const held = new Event("dragover", { bubbles: true, cancelable: true });
    button.get("button").element.dispatchEvent(held);
    expect(held.defaultPrevented).toBe(true);
  });

  it("takes nothing while it uploads, and says so", async () => {
    const box = mount(FileDrop, { props: { accept: "image/png", busy: true } });
    expect(box.text()).toContain("Uploading…");
    await box.get(".bc-upload").trigger("drop", { dataTransfer: { files: [logo] } });
    const button = mount(FileDrop, { props: { accept: "image/png", button: "Replace", busy: true } });
    let opened = 0;
    button.get('input[type="file"]').element.addEventListener("click", () => (opened += 1));
    expect(button.get("button").attributes("disabled")).toBeDefined();
    expect(button.find(".spinner-border").exists()).toBe(true);
    await choose(button, logo);
    expect(box.emitted("choose")).toBeUndefined();
    expect(opened).toBe(0);
  });

  it("chooses nothing when the chooser is closed without a file", async () => {
    const box = mount(FileDrop, { props: { accept: "image/png" } });
    await box.get('input[type="file"]').trigger("change");
    expect(box.emitted("choose")).toBeUndefined();
  });

  it("gives a class it is given to the box, or the button, rather than the input", () => {
    const box = mount(FileDrop, { props: { accept: "image/png" }, attrs: { class: "py-2" } });
    expect(box.get(".bc-upload").classes()).toContain("py-2");
    expect(box.get('input[type="file"]').classes()).toEqual(["d-none"]);
    const button = mount(FileDrop, { props: { accept: "image/png", button: "Replace" }, attrs: { class: "ms-2" } });
    expect(button.get("button").classes()).toContain("ms-2");
  });
});
