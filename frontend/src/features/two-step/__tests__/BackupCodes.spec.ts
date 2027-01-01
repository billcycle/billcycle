// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import BackupCodes from "@/features/two-step/components/BackupCodes.vue";
import { useBusinessStore, type Business } from "@/stores/business";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.restoreAllMocks();
  vi.useRealTimers();
  Reflect.deleteProperty(navigator, "clipboard");
  document.documentElement.classList.remove("bc-printing-codes");
});

const codes = ["7kq2-m9xd", "p4tn-8hwe", "c3vz-6rja"];

function open(business = "Harbor & Pine") {
  useBusinessStore().facts = { name: business } as Business;
  wrapper = mount(BackupCodes, { props: { codes, username: "sortiz" }, attachTo: document.body });
  return wrapper;
}

const button = (w: VueWrapper, words: string) => w.findAll("button").find((b) => b.text() === words)!;

describe("backup codes", () => {
  beforeEach(() => {
    // jsdom has no files to make: the test sees what would have been in one.
    URL.createObjectURL = vi.fn(() => "blob:codes");
    URL.revokeObjectURL = vi.fn();
  });

  it("lists the codes in two columns, as drawn", () => {
    const w = open();
    const list = w.get("ul");
    expect(list.classes()).toEqual(
      expect.arrayContaining(["bc-work-codes", "list-unstyled", "bc-mono", "border", "rounded", "bg-body-tertiary"]),
    );
    expect(list.attributes("aria-label")).toBe("Your backup codes");
    expect(list.findAll("li").map((li) => li.text())).toEqual(codes);
    // There is no clipboard on a page that is not served over HTTPS, and so no Copy.
    expect(w.findAll("button").map((b) => b.text())).toEqual(["Download", "Print"]);
  });

  it("downloads them as a file that says whose they are and what for", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout"] });
    const clicked = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      expect([this.href, this.download, this.isConnected]).toEqual(["blob:codes", "backup-codes-sortiz.txt", true]);
    });
    const w = open();
    await button(w, "Download").trigger("click");
    expect(clicked).toHaveBeenCalledOnce();
    const file = vi.mocked(URL.createObjectURL).mock.calls[0]![0] as Blob;
    expect(file.type).toBe("text/plain;charset=utf-8");
    expect(await file.text()).toBe(
      [
        "Backup codes for sortiz",
        "Two-step sign-in to Harbor & Pine",
        "Each works once, in place of a code from your authenticator app.",
        "",
        ...codes,
        "",
      ].join("\n"),
    );
    expect(document.querySelector("a[download]")).toBeNull();
    vi.advanceTimersByTime(1000);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:codes");
  });

  it("names BillCycle in the file for a business with no name yet", async () => {
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
    const w = open("");
    await button(w, "Download").trigger("click");
    const file = vi.mocked(URL.createObjectURL).mock.calls[0]![0] as Blob;
    expect((await file.text()).split("\n")[1]).toBe("Two-step sign-in to BillCycle");
  });

  it("prints them alone, on a page of their own, until the printing is over", async () => {
    let during: [boolean, string] = [false, ""];
    const print = vi.spyOn(window, "print").mockImplementation(() => {
      const page = document.querySelector("body > .bc-work-print");
      during = [document.documentElement.classList.contains("bc-printing-codes"), page?.textContent ?? ""];
    });
    const w = open();
    await button(w, "Print").trigger("click");
    await flushPromises();
    expect(print).toHaveBeenCalledOnce();
    expect(during[0]).toBe(true);
    expect(during[1]).toContain("Backup codes for sortiz");
    expect(during[1]).toContain("Two-step sign-in to Harbor & Pine");
    expect(during[1]).toContain("7kq2-m9xdp4tn-8hwec3vz-6rja");
    window.dispatchEvent(new Event("afterprint"));
    await flushPromises();
    expect(document.documentElement.classList.contains("bc-printing-codes")).toBe(false);
    expect(document.querySelector(".bc-work-print")).toBeNull();
  });

  it("copies them, one to a line, and says so for a moment", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout"] });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const w = open();
    await button(w, "Copy").trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith(codes.join("\n"));
    expect(button(w, "Copied").find(".bi-check-lg").exists()).toBe(true);
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(button(w, "Copy").exists()).toBe(true);

    // A browser that says no leaves the codes to select.
    writeText.mockRejectedValueOnce(new Error("denied"));
    await button(w, "Copy").trigger("click");
    await flushPromises();
    expect(button(w, "Copy").exists()).toBe(true);
  });
});
