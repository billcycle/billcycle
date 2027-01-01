// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import MailFrame from "@/components/MailFrame.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

describe("an email in a frame of its own", () => {
  it("opens its links in tabs of their own, and leaves words that lead nowhere as words", async () => {
    const html =
      '<!DOCTYPE html><html><body><a name="top">Fjord Works</a><a href="">Read more</a>' +
      '<a href="#">View invoice</a><a href="https://fjord.example">fjord.example</a></body></html>';
    wrapper = mount(MailFrame, { props: { html, title: "New invoice" }, attachTo: document.body });
    const frame = wrapper.get<HTMLIFrameElement>("iframe");
    expect([frame.attributes("title"), frame.element.srcdoc]).toEqual(["New invoice", html]);
    // jsdom does not write a frame's srcdoc into it, as a browser does before it says the frame has loaded.
    const doc = frame.element.contentDocument!;
    doc.open();
    doc.write(html);
    doc.close();
    await frame.trigger("load");
    expect(
      [...doc.querySelectorAll("a")].map((a) => [a.textContent, a.getAttribute("href"), a.getAttribute("target")]),
    ).toEqual([
      ["Fjord Works", null, null],
      ["Read more", "", null],
      ["View invoice", null, null],
      ["fjord.example", "https://fjord.example", "_blank"],
    ]);
  });
});
