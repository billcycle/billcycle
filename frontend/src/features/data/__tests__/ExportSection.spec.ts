// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Export, Exports } from "@/features/data/api";
import ExportSection from "@/features/data/components/ExportSection.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { setBusinessZone } from "@/utils/dates";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ now: new Date(2026, 11, 9, 10), toFake: ["Date", "setTimeout", "clearTimeout"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// admin may change the server's settings, and typed the password lately.
const admin: Staff = {
  ...sam,
  permissions: [...sam.permissions, "settings.server"],
  recent_until: "2026-12-31T00:00:00Z",
};

// at is a moment of December 2026 as the server sends it, made where the test runs, so that it is written the same
// wherever that is: at(9, 15, 10) is Dec 9, 3:10 PM.
const at = (day: number, hours: number, minutes = 0): string => new Date(2026, 11, day, hours, minutes).toISOString();

// anExport is an export of everything made this morning and kept until tomorrow morning; over changes what differs.
const anExport = (over: Partial<Export> = {}): Export => ({
  id: 3,
  kind: "everything",
  from_on: "",
  until_on: "",
  status: "made",
  progress: { done: 120, total: 120 },
  file_name: "billcycle-export-2026-12-09.zip",
  byte_count: 2_400_000,
  started_by: "Alex Rivera",
  created_at: at(9, 9, 48),
  made_at: at(9, 9, 50),
  expires_at: at(10, 9, 50),
  downloads: 0,
  problem: "",
  ...over,
});
const making = (over: Partial<Export> = {}): Export =>
  anExport({
    id: 9,
    status: "making",
    progress: { done: 0, total: 0 },
    file_name: "",
    byte_count: 0,
    started_by: "Sam Ortiz",
    created_at: at(9, 10),
    made_at: null,
    expires_at: null,
    ...over,
  });
const listed = (...items: Export[]): Exports => ({ items, today: "2026-12-09" });

async function open(answers: Answers, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers);
  wrapper = mount(ExportSection, { attachTo: document.body });
  await flushPromises();
  return wrapper;
}

const row = (w: VueWrapper, name: string) => w.get(`[data-test=${name}]`);
const source = (w: VueWrapper, name: string) => row(w, name).get(".src").text();
const line = (w: VueWrapper, name: string) => row(w, name).get("[data-test=export-line]").text();
// items are the earlier exports, each as what it is of and the lines under it, its icon, and its Download.
const items = (w: VueWrapper) =>
  row(w, "earlier-exports")
    .findAll("li")
    .map((li) => ({
      lines: li.findAll(".min-w-0 > div").map((d) => d.text()),
      icon: li
        .get("i.bi")
        .classes()
        .find((c) => c.startsWith("bi-")),
      download: li.find("a[download]").exists() ? li.get("a[download]").attributes("href") : "",
    }));

describe("Settings › Import & export › Export", () => {
  it("is drawn as it is before any export: this year so far for the accountant, and none earlier", async () => {
    const w = await open({ "GET /admin/exports": listed() });
    expect(w.get("h2").text()).toBe("Export");
    expect(w.get(".bc-sec-head p").text()).toBe(
      "Your records and their files, for your own copy, your accountant, or another system.",
    );
    expect(w.findAll(".bc-set h3 > span:first-child").map((h) => h.text())).toEqual([
      "Everything",
      "For your accountant",
      "Earlier exports",
    ]);

    const everything = row(w, "export-everything");
    expect(everything.get("p").text()).toBe(
      "A ZIP of CSV files, one for each kind of record, the PDF of every invoice, quote, receipt and credit note, and " +
        "the files uploaded. Settings, email templates, the activity trail and the emails sent stay out.",
    );
    expect(everything.get("h3 .bc-recent").text()).toBe("Asks you to sign in again");
    const start = everything.get("button");
    expect(start.text()).toBe("Export everything");
    expect(start.classes()).toEqual(
      expect.arrayContaining(["btn", "btn-outline-secondary", "d-inline-flex", "align-items-center", "gap-2"]),
    );
    expect(start.find(".bi-file-earmark-zip").exists()).toBe(true);
    expect(source(w, "export-everything")).toBe("Only Admins");

    const accountant = row(w, "export-accountant");
    expect(accountant.get("p").text()).toBe("Invoices, payments, credit notes and refunds over a period, as CSV.");
    expect(accountant.find("h3 .bc-recent").exists()).toBe(false);
    const days = accountant.findAll<HTMLInputElement>("input[type=date]");
    expect(days.map((d) => [d.attributes("aria-label"), d.element.value])).toEqual([
      ["From", "2026-01-01"],
      ["Until", "2026-12-09"],
    ]);
    const period = accountant.get("button");
    expect(period.text()).toBe("Export the period");
    expect(period.classes()).toEqual(expect.arrayContaining(["btn-outline-secondary", "btn-sm"]));
    expect(period.find(".bi-filetype-csv").exists()).toBe(true);
    expect(source(w, "export-accountant")).toBe("This year so far, unless you change it");

    expect(row(w, "earlier-exports").find("li").exists()).toBe(false);
    expect(row(w, "earlier-exports").get("fieldset").text()).toBe("None yet");
    expect(source(w, "earlier-exports")).toBe("Each is logged under Activity");
  });

  it("lists the earlier exports: kept with Download, expired, and failed with why", async () => {
    const w = await open({
      "GET /admin/exports": listed(
        making({ id: 12 }),
        anExport({ id: 11 }),
        anExport({ id: 10, created_at: at(8, 15, 10), made_at: at(8, 15, 12), expires_at: at(9, 15, 12) }),
        anExport({
          id: 8,
          kind: "accountant",
          from_on: "2026-11-01",
          until_on: "2026-11-30",
          status: "expired",
          started_by: "Sam Ortiz",
          created_at: at(1, 9),
        }),
        anExport({ id: 7, kind: "accountant", from_on: "2025-11-01", until_on: "2025-11-30", status: "expired" }),
        anExport({ id: 6, kind: "accountant", from_on: "2025-01-01", until_on: "2025-12-31", status: "expired" }),
        anExport({ id: 5, kind: "accountant", from_on: "2026-01-01", until_on: "2026-12-08", status: "expired" }),
        anExport({ id: 4, kind: "accountant", from_on: "2026-02-01", until_on: "2026-02-27", status: "expired" }),
        anExport({
          id: 2,
          status: "failed",
          made_at: null,
          expires_at: null,
          problem: "BillCycle stopped while it was being made. Start it again.",
        }),
      ),
    });
    expect(items(w)).toEqual([
      {
        lines: ["Everything", "Dec 9, 2026 · Alex Rivera · until tomorrow, 9:50 AM"],
        icon: "bi-file-earmark-zip",
        download: "/api/v1/admin/exports/11/file",
      },
      {
        lines: ["Everything", "Dec 8, 2026 · Alex Rivera · until 3:12 PM"],
        icon: "bi-file-earmark-zip",
        download: "/api/v1/admin/exports/10/file",
      },
      {
        lines: ["For your accountant, November", "Dec 1, 2026 · Sam Ortiz · expired"],
        icon: "bi-filetype-csv",
        download: "",
      },
      {
        lines: ["For your accountant, November 2025", "Dec 9, 2026 · Alex Rivera · expired"],
        icon: "bi-filetype-csv",
        download: "",
      },
      {
        lines: ["For your accountant, 2025", "Dec 9, 2026 · Alex Rivera · expired"],
        icon: "bi-filetype-csv",
        download: "",
      },
      {
        lines: ["For your accountant, Jan 1 to Dec 8", "Dec 9, 2026 · Alex Rivera · expired"],
        icon: "bi-filetype-csv",
        download: "",
      },
      {
        lines: ["For your accountant, Feb 1 to Feb 27", "Dec 9, 2026 · Alex Rivera · expired"],
        icon: "bi-filetype-csv",
        download: "",
      },
      {
        lines: [
          "Everything",
          "Dec 9, 2026 · Alex Rivera · failed",
          "BillCycle stopped while it was being made. Start it again.",
        ],
        icon: "bi-file-earmark-zip",
        download: "",
      },
    ]);
    expect(row(w, "earlier-exports").get("li a[download]").text()).toBe("Download");
  });

  it("exports everything, and follows it with its bar until it is made", async () => {
    let now = listed();
    const w = await open({
      "GET /admin/exports": () => json(now),
      "POST /admin/exports/everything": () => {
        now = listed(making());
        return json(now.items[0], 201);
      },
    });
    await row(w, "export-everything").get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/exports/everything");

    // Before the server has counted what there is to do, the bar moves with no value.
    const bar = () => row(w, "export-everything").get("[role=progressbar]");
    expect(bar().attributes("aria-label")).toBe("Making the export");
    expect(bar().attributes("aria-valuenow")).toBeUndefined();
    expect(bar().get(".progress-bar").classes()).toContain("progress-bar-animated");
    expect(line(w, "export-everything")).toBe("Making it… It is kept for 24 hours.");
    expect(source(w, "export-everything")).toBe("Started by Sam Ortiz just now");
    expect(row(w, "export-everything").find("button").exists()).toBe(false);

    // Once it counts, it says how far it has come, and after a while how long it has to go.
    now = listed(making({ progress: { done: 10, total: 100 } }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(line(w, "export-everything")).toBe("Making it: 10%. It is kept for 24 hours.");
    expect(bar().attributes("aria-valuenow")).toBe("10");
    expect(bar().get(".progress-bar").classes()).not.toContain("progress-bar-animated");
    await vi.advanceTimersByTimeAsync(3000);
    now = listed(making({ progress: { done: 30, total: 100 } }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(line(w, "export-everything")).toBe("Making it: 30%, about 15 seconds left. It is kept for 24 hours.");
    now = listed(making({ progress: { done: 64, total: 100 } }));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(source(w, "export-everything")).toBe("Started by Sam Ortiz 1 minute ago");

    // Made, it is listed with Download, and the button is back.
    now = listed(anExport({ id: 9, started_by: "Sam Ortiz", created_at: at(9, 10) }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(row(w, "export-everything").find("[role=progressbar]").exists()).toBe(false);
    expect(row(w, "export-everything").get("button").text()).toBe("Export everything");
    expect(source(w, "export-everything")).toBe("Only Admins");
    expect(items(w).map((i) => i.download)).toEqual(["/api/v1/admin/exports/9/file"]);

    // And the page asks no more.
    const calls = fetchMock.mock.calls.length;
    await vi.advanceTimersByTimeAsync(5000);
    expect(fetchMock.mock.calls.length).toBe(calls);
  });

  it("says when one was started an hour ago or more", async () => {
    const w = await open({ "GET /admin/exports": listed(making({ created_at: at(9, 8, 30) })) });
    expect(source(w, "export-everything")).toBe("Started by Sam Ortiz 1 hour ago");
  });

  it("asks for the password before exporting everything, when it was not typed lately", async () => {
    const w = await open(
      {
        "GET /admin/exports": listed(),
        "POST /admin/exports/everything": () => json(making(), 201),
      },
      { ...admin, recent_until: at(9, 9) },
    );
    const session = useAdminSessionStore();
    await row(w, "export-everything").get("button").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await flushPromises();
    expect(asked(fetchMock)).not.toContain("POST /admin/exports/everything");

    await row(w, "export-everything").get("button").trigger("click");
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/exports/everything");
  });

  it("shows the export another is making, under the refusal that names them", async () => {
    let now = listed();
    const refusal = "Alex Rivera is making an export of everything already. Download it once it is made.";
    const w = await open({
      "GET /admin/exports": () => json(now),
      "POST /admin/exports/everything": () => {
        now = listed(making({ started_by: "Alex Rivera", progress: { done: 64, total: 100 } }));
        return json({ code: "conflict", error: refusal }, 409);
      },
    });
    await row(w, "export-everything").get("button").trigger("click");
    await flushPromises();
    expect(line(w, "export-everything")).toBe("Making it: 64%. It is kept for 24 hours.");
    expect(row(w, "export-everything").get(".alert-danger").text()).toBe(refusal);
    expect(source(w, "export-everything")).toBe("Started by Alex Rivera just now");

    // Once it is made, the refusal is said no more.
    now = listed(anExport({ id: 9 }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(row(w, "export-everything").find(".alert-danger").exists()).toBe(false);
    expect(row(w, "export-everything").get("button").text()).toBe("Export everything");
  });

  it("exports a period for the accountant, and says under its box what was refused", async () => {
    let now = listed();
    let answerPeriod = (): Response =>
      json(
        {
          code: "validation_failed",
          error: "Until is before From: a period ends on or after the day it starts.",
          details: { field: "until" },
        },
        422,
      );
    const w = await open({
      "GET /admin/exports": () => json(now),
      "POST /admin/exports/accountant": () => answerPeriod(),
    });
    const accountant = () => row(w, "export-accountant");
    const [from, until] = accountant().findAll("input[type=date]");
    await from!.setValue("2026-12-01");
    await until!.setValue("2026-11-30");
    await accountant().get("button").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/exports/accountant")).toEqual({ from: "2026-12-01", until: "2026-11-30" });
    expect(accountant().get("input[aria-label=Until]").classes()).toContain("is-invalid");
    expect(accountant().get("input[aria-label=From]").classes()).not.toContain("is-invalid");
    expect(accountant().get(".invalid-feedback").text()).toBe(
      "Until is before From: a period ends on or after the day it starts.",
    );
    expect(accountant().find(".alert-danger").exists()).toBe(false);

    // A refusal of no box in particular is said under the button.
    answerPeriod = () => json({ code: "internal_error", error: "internal error" }, 500);
    await accountant().get("button").trigger("click");
    await flushPromises();
    expect(accountant().find(".is-invalid").exists()).toBe(false);
    expect(accountant().get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");

    // Asked for, it is followed with its bar in place of the period.
    answerPeriod = () => {
      now = listed(
        making({ kind: "accountant", from_on: "2026-11-01", until_on: "2026-11-30", created_at: at(9, 9, 57) }),
      );
      return json(now.items[0], 201);
    };
    await from!.setValue("2026-11-01");
    await accountant().get("button").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/exports/accountant")).toEqual({ from: "2026-11-01", until: "2026-11-30" });
    expect(accountant().find("input").exists()).toBe(false);
    expect(accountant().find(".alert-danger").exists()).toBe(false);
    expect(line(w, "export-accountant")).toBe("Making it… It is kept for 24 hours.");
    expect(source(w, "export-accountant")).toBe("Started by Sam Ortiz 3 minutes ago");
    // The export of everything is not being made meanwhile.
    expect(row(w, "export-everything").get("button").text()).toBe("Export everything");

    now = listed(anExport({ id: 9, kind: "accountant", from_on: "2026-11-01", until_on: "2026-11-30" }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(
      accountant()
        .findAll<HTMLInputElement>("input")
        .map((i) => i.element.value),
    ).toEqual(["2026-11-01", "2026-11-30"]);
    expect(items(w)[0]!.lines[0]).toBe("For your accountant, November");
  });

  it("says the refusal for another period being made under its bar, and no more once it is made", async () => {
    let now = listed();
    const refusal =
      "Alex Rivera is making an export for your accountant already, of 11/01/2026 to 11/30/2026. Start yours once it is made.";
    const w = await open({
      "GET /admin/exports": () => json(now),
      "POST /admin/exports/accountant": () => {
        now = listed(making({ kind: "accountant", from_on: "2026-11-01", until_on: "2026-11-30" }));
        return json({ code: "conflict", error: refusal }, 409);
      },
    });
    await row(w, "export-accountant").get("button").trigger("click");
    await flushPromises();
    expect(row(w, "export-accountant").find("[role=progressbar]").exists()).toBe(true);
    expect(row(w, "export-accountant").get(".alert-danger").text()).toBe(refusal);

    now = listed();
    await vi.advanceTimersByTimeAsync(1000);
    expect(row(w, "export-accountant").find(".alert-danger").exists()).toBe(false);
  });

  it("follows one being made wherever the list has it, after ten made since", async () => {
    const since = Array.from({ length: 10 }, (_, i) =>
      anExport({
        id: 30 - i,
        kind: "accountant",
        from_on: "2026-11-01",
        until_on: "2026-11-30",
        created_at: at(9, 9, 59 - i),
      }),
    );
    const w = await open({ "GET /admin/exports": listed(...since, making({ created_at: at(9, 9) })) });
    expect(row(w, "export-everything").find("[role=progressbar]").exists()).toBe(true);
    expect(source(w, "export-everything")).toBe("Started by Sam Ortiz 1 hour ago");
    expect(items(w)).toHaveLength(10);
  });

  it("takes Download away as an export's day ends, by the page's clock, and reads the list again once", async () => {
    const made = anExport({ id: 10, created_at: at(8, 10, 30), made_at: at(8, 10, 31), expires_at: at(9, 10, 31) });
    const w = await open({ "GET /admin/exports": listed(made) });
    expect(items(w)).toEqual([
      {
        lines: ["Everything", "Dec 8, 2026 · Alex Rivera · until 10:31 AM"],
        icon: "bi-file-earmark-zip",
        download: "/api/v1/admin/exports/10/file",
      },
    ]);
    const reads = fetchMock.mock.calls.length;
    // The server's answer may still say it is made: the page's own clock says its day is over.
    await vi.advanceTimersByTimeAsync(31 * 60_000);
    expect(items(w)).toEqual([
      { lines: ["Everything", "Dec 8, 2026 · Alex Rivera · expired"], icon: "bi-file-earmark-zip", download: "" },
    ]);
    expect(fetchMock.mock.calls.length).toBe(reads + 1);
    await vi.advanceTimersByTimeAsync(60 * 60_000);
    expect(fetchMock.mock.calls.length).toBe(reads + 1);
  });

  it("dates them by the business's time zone, and names a period by the year it is there", async () => {
    // The new year is hours old by UTC, and still to come in New York.
    vi.setSystemTime(new Date("2027-01-01T03:00:00Z"));
    setBusinessZone("America/New_York");
    const w = await open({
      "GET /admin/exports": {
        items: [
          anExport({ made_at: "2027-01-01T02:50:00Z", expires_at: "2027-01-02T02:50:00Z" }),
          anExport({ id: 2, kind: "accountant", from_on: "2026-11-01", until_on: "2026-11-30", status: "expired" }),
        ].map((e) => ({ ...e, created_at: "2027-01-01T02:48:00Z" })),
        today: "2026-12-31",
      },
    });
    expect(items(w).map((i) => i.lines)).toEqual([
      ["Everything", "Dec 31, 2026 · Alex Rivera · until tomorrow, 9:50 PM"],
      ["For your accountant, November", "Dec 31, 2026 · Alex Rivera · expired"],
    ]);
  });

  it("says a read that fails though the list is there, and no more once one goes well", async () => {
    let failing = false;
    const w = await open({
      "GET /admin/exports": () =>
        failing ? json({ code: "internal_error", error: "internal error" }, 500) : json(listed(making())),
    });
    expect(w.find(".alert-danger").exists()).toBe(false);
    failing = true;
    await vi.advanceTimersByTimeAsync(1000);
    expect(w.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(row(w, "export-everything").find("[role=progressbar]").exists()).toBe(true);
    failing = false;
    await vi.advanceTimersByTimeAsync(1000);
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(row(w, "export-everything").find("[role=progressbar]").exists()).toBe(true);
  });

  it("says what went wrong when the exports cannot be read", async () => {
    const w = await open({
      "GET /admin/exports": () => json({ code: "internal_error", error: "internal error" }, 500),
    });
    expect(w.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(w.find(".bc-set").exists()).toBe(false);
  });
});
