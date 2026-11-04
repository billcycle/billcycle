// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { watch } from "vue";

import { billCycle, northeast } from "@/__tests__/brand";
import { json } from "@/__tests__/staff";
import { type Business, firstStart, useBusinessStore } from "@/stores/business";
import { timeOfDay } from "@/utils/dates";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const larkspur: Business = {
  name: "Larkspur Studio",
  email: "accounts@larkspur.example",
  phone: "(802) 555-0188",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};

describe("the business's facts", () => {
  it("are asked for once for the page, at the path its entry point names", async () => {
    fetchMock.mockResolvedValue(json(larkspur));
    const business = useBusinessStore();
    business.init("/admin/business");
    await Promise.all([business.load(), business.load()]);
    await business.load();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/business");
    expect(business.facts).toEqual(larkspur);
  });

  it("say what the portal allows as first start leaves it, until the server has said otherwise", async () => {
    const strict = { ...firstStart, pay: false, passwords: false, link_for: "10m", links_for: "720h" };
    fetchMock.mockResolvedValue(json({ ...larkspur, portal: strict }));
    const business = useBusinessStore();
    business.init("/business", true);
    expect(business.portal).toEqual(firstStart);
    expect(firstStart).toMatchObject({ pay: true, link_for: "15m", stay_for: "720h", links_for: "2160h" });
    await business.load();
    expect(business.portal).toEqual(strict);
  });

  it("are not asked for at all until an entry point names where", async () => {
    const business = useBusinessStore();
    await business.load();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(business.facts).toBeNull();
  });

  it("are asked for again by the next foot to want them, after an answer that never came", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce(json(larkspur));
    const business = useBusinessStore();
    business.init("/business");
    await business.load();
    expect(business.facts).toBeNull();
    await business.load();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(business.facts).toEqual(larkspur);
  });

  it("are asked for again once they have been changed", async () => {
    fetchMock.mockResolvedValueOnce(json({ ...larkspur, name: "" })).mockResolvedValueOnce(json(larkspur));
    const business = useBusinessStore();
    business.init("/business");
    await business.load();
    expect(business.facts?.name).toBe("");
    await business.refresh();
    expect(business.facts?.name).toBe("Larkspur Studio");
  });

  it("say the time zone every time is written in, from the moment they come and again once it is changed", async () => {
    const moment = "2026-12-08T03:30:00Z";
    const browsers = timeOfDay(moment);
    fetchMock
      .mockResolvedValueOnce(json({ ...larkspur, time_zone: "America/New_York" }))
      .mockResolvedValueOnce(json({ ...larkspur, time_zone: "Asia/Kolkata" }));
    const business = useBusinessStore();
    business.init("/business");
    expect(timeOfDay(moment)).toBe(browsers);
    // What waits on the same answer writes its times in the business's zone, though nothing has been drawn since.
    const heard: string[] = [];
    watch(
      () => business.facts?.name,
      () => heard.push(timeOfDay(moment)),
      { flush: "sync" },
    );
    await business.load();
    expect(heard).toEqual(["10:30 PM"]);
    await business.refresh();
    expect(timeOfDay(moment)).toBe("9:00 AM");
  });

  it("keep the newer answer when an older one arrives after it", async () => {
    let older: (r: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (older = resolve))).mockResolvedValueOnce(json(larkspur));
    const business = useBusinessStore();
    business.init("/business");
    const first = business.load();
    await business.refresh();
    older(json({ ...larkspur, name: "Before the change" }));
    await first;
    expect(business.facts?.name).toBe("Larkspur Studio");
  });
});

describe("how the business looks", () => {
  it.each([
    { page: "the site's page", branded: true, brand: northeast, own: northeast },
    { page: "admin's page", branded: false, brand: northeast, own: null },
    { page: "the site's page before the business has a logo", branded: true, brand: billCycle, own: null },
    { page: "the site's page when the server could not say", branded: true, brand: null, own: null },
  ])("is the business's own on $page, or BillCycle's", async ({ branded, brand, own }) => {
    fetchMock.mockResolvedValue(json({ ...larkspur, brand }));
    const business = useBusinessStore();
    business.init("/business", branded);
    expect(business.own).toBeNull();
    await business.load();
    expect(business.own).toEqual(own);
  });
});
