// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import ProjectsView from "@/features/projects/ProjectsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { choices, list, move, nothing, openedMove } from "./projects";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const manager: Staff = { ...sam, permissions: ["customers.read", "projects.manage", "time.log"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
// One who logs time but does not manage projects.
const logger: Staff = { ...sam, role: "staff", permissions: ["customers.read", "time.log"] };
// owner is an Admin, who may import too.
const owner: Staff = { ...manager, role: "admin", permissions: [...manager.permissions, "settings.server"] };

const Blank = { template: "<p>page</p>" };
const makeRouter = (): Router =>
  createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/projects", name: "admin-projects", component: ProjectsView },
      { path: "/projects/new", name: "admin-project-new", component: ProjectsView },
      { path: "/projects/:id(\\d+)", name: "admin-project", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/time", name: "admin-time", component: Blank },
      { path: "/reports/:report", name: "admin-reports", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
    ],
  });

async function open(at = "/projects", answers: Answers = {}, me: Staff = manager): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/projects": list(),
    "GET /admin/projects/choices": choices(),
    "GET /admin/custom-fields": { items: [] },
    ...answers,
  });
  const router = makeRouter();
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

const text = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
const lists = () => asked(fetchMock).filter((a) => a.startsWith("GET /admin/projects?"));
const rows = () =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr
      .findAll("td")
      .map((td) => text(td))
      .join(" | "),
  );
// tiles are the figures, each as its parts: what it counts, the figure, and the lines under it.
const tiles = () =>
  wrapper!.findAll(".bc-kpi").map((k) =>
    k
      .findAll(":scope > div")
      .map((d) => text(d))
      .join(" | "),
  );
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// once is when the window next finishes opening or closing, which Bootstrap takes a moment over and says on the window,
// whence it reaches the page. Ask for it before what opens or closes the window.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => document.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("Projects", () => {
  it("lists every project with the figures over them, the tabs counting each", async () => {
    await open();
    expect(lists()).toEqual(["GET /admin/projects?limit=50&offset=0"]);
    expect(wrapper!.find("h1").text()).toBe("Projects");
    expect(wrapper!.find(".bc-head .bc-sub").text()).toBe("4 projects · 3 active");
    expect(wrapper!.findAll(".bc-tabs .nav-link").map(text)).toEqual(["All 4", "Active 3", "Done 1"]);
    expect(wrapper!.find(".bc-tabs .active").text()).toContain("All");
    expect(tiles()).toEqual([
      "Time not invoiced | $1,031.25 | 8.25 h · none of it on a draft",
      "Milestones to invoice | $12,000.00 | Next on Dec 18",
      "Logged this week | 46.75 h | 32.75 h billable (70%)",
      "Active projects | 3 | 1 internal, not billed",
    ]);
    // The figure of the milestones opens the project whose milestone is next; the hours this week, Time.
    expect(wrapper!.findAll("a.bc-kpi-link").map((a) => a.attributes("href"))).toEqual(["/projects/2", "/time"]);
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual([
      "Project",
      "Billing",
      "Hours",
      "To invoice",
      "Due",
      "Lead",
      "Status",
    ]);
    // The hours logged of a budget, over a bar of them, amber once past it; with no budget, the hours alone.
    expect(rows()).toEqual([
      "KLOffice move, network and phonesKestrel Law | By the hour, $125.00 | 9.25 of 24 h | $1,031.258.25 h not invoiced | Feb 26, 2027 | PNPriya Nair | Active",
      "CVClient portalCopper & Vine | Fixed price, $12,000.00 | 71 of 80 h | $12,000.003 milestones | Mar 31, 2027 | SOSam Ortiz | Active",
      "Backup rotationInternal | Internal, not billed | 22 hNo budget | — | — | — | Active",
      "HPRecords archiveHarbor & Pine Dental · done | By the hour, $125.00 | 40.5 of 24 h · 16.5 h over | $0.00All invoiced | Oct 30 | PNPriya Nair | Done",
    ]);
    const bars = wrapper!.findAll("tbody .progress");
    expect(bars.map((b) => b.attributes("aria-valuenow"))).toEqual(["39", "89", "100"]);
    expect(bars.map((b) => b.attributes("aria-label"))).toEqual(Array(3).fill("Hours used of the budget"));
    expect(bars.map((b) => b.find(".progress-bar").classes("bg-warning"))).toEqual([false, false, true]);
    expect(bars[2]!.find(".progress-bar").attributes("style")).toContain("width: 100%");
    expect(wrapper!.find("tbody tr:nth-child(4) .text-warning-emphasis").text()).toBe("· 16.5 h over");
    expect(wrapper!.find("tbody tr:nth-child(3) .bc-org .bi-house-gear").exists()).toBe(true);
    // Time, then New project.
    expect(wrapper!.findAll(".bc-head a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["Time", "/time"],
      ["New project", "/projects/new"],
    ]);
    expect(wrapper!.find("tbody a").attributes("href")).toBe("/projects/4");
    expect(useTitleStore().crumb).toBe("Projects");
  });

  it("opens a project from anywhere on its row", async () => {
    const router = await open();
    await wrapper!.findAll("tbody tr")[1]!.find("td:nth-child(2)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/projects/2");
  });

  it("opens it once from its name, which is the link the keyboard takes", async () => {
    const router = await open();
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[1]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/projects/2");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("says under what is to invoice that time of it is on a draft, and nothing where none is billable", async () => {
    await open("/projects", {
      "GET /admin/projects": list({
        items: [
          { ...move, drafted_minutes: 60 },
          { ...move, id: 6, to_invoice: 0, unbilled_minutes: 0 },
        ],
      }),
    });
    expect(wrapper!.findAll("tbody td:nth-child(4)").map(text)).toEqual(["$1,031.25On a draft", "$0.00"]);
  });

  it("narrows the list to a tab, a customer and a lead, in the address, starting at the first page", async () => {
    const router = await open();
    await wrapper!.findAll(".bc-tabs .nav-link")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "active" });
    expect(lists().at(-1)).toBe("GET /admin/projects?status=active&limit=50&offset=0");
    expect(wrapper!.find(".bc-tabs .active").text()).toContain("Active");

    const [customer, lead] = wrapper!.findAll("select");
    expect(customer!.findAll("option").map((o) => o.text())).toEqual([
      "All customers",
      "Copper & Vine",
      "Harbor & Pine Dental",
      "Kestrel Law",
    ]);
    expect(lead!.findAll("option").map((o) => o.text())).toEqual(["Anyone leading", "Priya Nair", "Sam Ortiz"]);
    await customer!.setValue("kestrel-law");
    await flushPromises();
    expect(lists().at(-1)).toBe("GET /admin/projects?status=active&customer=kestrel-law&limit=50&offset=0");
    await lead!.setValue("3");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "active", customer: "kestrel-law", lead: "3" });
    expect(lists().at(-1)).toBe("GET /admin/projects?status=active&customer=kestrel-law&lead=3&limit=50&offset=0");
    // All keeps the filters.
    await wrapper!.findAll(".bc-tabs .nav-link")[0]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ customer: "kestrel-law", lead: "3" });
    await lead!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ customer: "kestrel-law" });
    await customer!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(lists().at(-1)).toBe("GET /admin/projects?limit=50&offset=0");
  });

  it("offers a customer or a lead the address names that the filters no longer do", async () => {
    await open("/projects?customer=gone-co&lead=9&status=nonsense");
    expect(lists()).toEqual(["GET /admin/projects?customer=gone-co&lead=9&limit=50&offset=0"]);
    const [customer, lead] = wrapper!.findAll("select");
    expect((customer!.element as HTMLSelectElement).value).toBe("gone-co");
    expect((lead!.element as HTMLSelectElement).value).toBe("9");
  });

  it("puts the words typed in the address a moment after typing stops", async () => {
    const router = await open();
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    answer(fetchMock, {
      "GET /admin/projects": list(),
      "GET /admin/projects?q=move&limit=50&offset=0": list({ items: [move], total: 1 }),
      "GET /admin/projects?q=nothing&limit=50&offset=0": list({ items: [], total: 0 }),
    });
    await wrapper!.find("input[type=search]").setValue(" move ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "move" });
    expect(rows()).toHaveLength(1);
    await wrapper!.find("input[type=search]").setValue("nothing");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(wrapper!.find("tbody").text()).toBe("No project matches “nothing”.");
    await wrapper!.find("input[type=search]").setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    // Back to an address with words in it puts them in the box.
    await router.push("/projects?q=portal");
    await flushPromises();
    expect((wrapper!.find("input[type=search]").element as HTMLInputElement).value).toBe("portal");
  });

  it("says there is no project here when the filters find none, and pages a long list", async () => {
    const router = await open("/projects?customer=kestrel-law", {
      "GET /admin/projects": list({ items: [], total: 0 }),
    });
    expect(wrapper!.find("tbody").text()).toBe("No project here. Try other filters.");
    answer(fetchMock, { "GET /admin/projects": list({ total: 120 }) });
    await router.push("/projects?customer=kestrel-law&status=done");
    await flushPromises();
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    await wrapper!.findAll(".pagination .page-link").at(-1)!.trigger("click");
    await flushPromises();
    expect(lists().at(-1)).toBe("GET /admin/projects?status=done&customer=kestrel-law&limit=50&offset=50");
    await router.push("/projects?status=active");
    await flushPromises();
    expect(lists().at(-1)).toBe("GET /admin/projects?status=active&limit=50&offset=0");
  });

  it("says each other currency apart under the figure, and none scheduled with no milestone dated", async () => {
    await open("/projects", {
      "GET /admin/projects": list({
        figures: {
          currency: "USD",
          all: 2,
          active: 2,
          internal: 0,
          to_invoice: [
            { currency: "CAD", amount: 500000 },
            { currency: "EUR", amount: 120000 },
          ],
          next: null,
          time: {
            minutes: 90,
            amounts: [{ currency: "CAD", amount: 18750 }],
            drafted: [{ currency: "CAD", amount: 0 }],
          },
          week_minutes: 0,
          week_billable: 0,
        },
      }),
    });
    expect(tiles().slice(0, 3)).toEqual([
      "Time not invoiced | $0.00 | 1.5 h · none of it on a draft | + CA$187.50",
      "Milestones to invoice | $0.00 | None scheduled | + CA$5,000.00 | + €1,200.00",
      "Logged this week | 0 h | 0 h billable (0%)",
    ]);
    expect(wrapper!.findAll("a.bc-kpi-link").map((a) => a.attributes("href"))).toEqual(["/time"]);
  });

  it.each([
    [103125, "8.25 h · all of it on a draft"],
    [50000, "8.25 h · $500.00 of it on a draft"],
  ])("says how much of the time not invoiced is on a draft, of %d cents' worth", async (drafted, sub) => {
    const { figures } = list();
    await open("/projects", {
      "GET /admin/projects": list({
        figures: { ...figures, time: { ...figures.time, drafted: [{ currency: "USD", amount: drafted }] } },
      }),
    });
    expect(tiles()[0]).toBe(`Time not invoiced | $1,031.25 | ${sub}`);
  });

  it("says what a project is when there is none yet, with New project for those who manage them", async () => {
    await open("/projects", { "GET /admin/projects": nothing() });
    expect(wrapper!.find(".bc-head .bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.find("table").exists()).toBe(false);
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.find(".bc-empty h2").text()).toBe("No projects yet");
    expect(wrapper!.find(".bc-empty p").text()).toBe(
      "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone.",
    );
    expect(wrapper!.find(".bc-empty a").text()).toBe("New project");
    expect(wrapper!.find(".bc-empty a").attributes("href")).toBe("/projects/new");
  });

  it("offers an Admin the import from another system beside New project while there is none", async () => {
    await open("/projects", { "GET /admin/projects": nothing() }, owner);
    expect(wrapper!.find(".bc-empty p").text()).toBe(
      "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone. " +
        "Projects and tasks from another system come across when you import.",
    );
    expect(wrapper!.findAll(".bc-empty a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["New project", "/projects/new"],
      ["Import from another system", "/settings/data/import"],
    ]);
    expect(wrapper!.get("a[href='/settings/data/import']").classes()).toContain("btn-outline-secondary");
    wrapper!.unmount();
    wrapper = null;
    await open("/projects", {}, owner);
    expect(wrapper!.find("a[href='/settings/data/import']").exists()).toBe(false);
  });

  it("has no New project for a role that may not manage projects", async () => {
    await open("/projects", {}, viewer);
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(document.body.querySelector(".modal")).toBeNull();
    wrapper!.unmount();
    wrapper = null;
    await open("/projects", { "GET /admin/projects": nothing() }, viewer);
    expect(wrapper!.find(".bc-empty a").exists()).toBe(false);
  });

  it("has no Time for a role that manages projects but logs no time, and offers the import alone to one that may", async () => {
    await open("/projects", {}, { ...manager, permissions: ["customers.read", "projects.manage"] });
    expect(wrapper!.findAll(".bc-head a").map(text)).toEqual(["New project"]);
    wrapper!.unmount();
    wrapper = null;
    const importer: Staff = { ...viewer, permissions: ["customers.read", "settings.server"] };
    await open("/projects", { "GET /admin/projects": nothing() }, importer);
    expect(wrapper!.findAll(".bc-empty a").map(text)).toEqual(["Import from another system"]);
  });

  it("has Time for the roles that log time, and opens it from the hours this week; for none other", async () => {
    await open("/projects", {}, logger);
    expect(wrapper!.findAll(".bc-head a").map((a) => [a.text(), a.attributes("href")])).toEqual([["Time", "/time"]]);
    expect(wrapper!.findAll("a.bc-kpi-link").map((a) => a.attributes("href"))).toEqual(["/projects/2", "/time"]);
    wrapper!.unmount();
    wrapper = null;
    await open("/projects", {}, viewer);
    expect(wrapper!.findAll("a.bc-kpi-link").map((a) => a.attributes("href"))).toEqual(["/projects/2"]);
    expect(tiles()[2]).toBe("Logged this week | 46.75 h | 32.75 h billable (70%)");
  });

  it("opens Reports' Time from the time not invoiced, for the roles that read the records", async () => {
    await open("/projects", {}, { ...manager, permissions: [...manager.permissions, "records.read"] });
    expect(wrapper!.findAll("a.bc-kpi-link").map((a) => a.attributes("href"))).toEqual([
      "/reports/time",
      "/projects/2",
      "/time",
    ]);
  });

  it("says why the list could not be read", async () => {
    await open("/projects", {
      "GET /admin/projects": () => json({ code: "internal_error", message: "internal error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(true);
  });

  it("opens New project over the list at its address, back to the list as it was when closed", async () => {
    const opened = once("shown.bs.modal");
    const router = await open("/projects/new?status=active");
    await opened;
    expect(win().find(".modal-title").text()).toBe("New project");
    expect(useTitleStore().own).toBe("New project");
    const hidden = once("hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/projects?status=active");
  });

  // Closed by its own button it goes back to the list, unless Back has gone there first.
  it.each([
    ["Back", false],
    ["Cancel and Back at once", true],
  ])("closes New project at %s, staying on the list", async (_how, cancelled) => {
    const router = await open("/projects?status=active");
    const opened = once("shown.bs.modal");
    await wrapper!.find(".bc-head .btn-primary").trigger("click");
    await opened;
    expect(router.currentRoute.value.fullPath).toBe("/projects/new?status=active");
    const push = vi.spyOn(router, "push");
    const hidden = once("hidden.bs.modal");
    if (cancelled) {
      await win().find(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    }
    router.back();
    await hidden;
    expect(router.currentRoute.value.fullPath).toBe("/projects?status=active");
    expect(push).not.toHaveBeenCalled();
    expect(win().classes()).not.toContain("show");
  });

  it("opens the project started from the window, saying so", async () => {
    const router = await open("/projects", {
      "POST /admin/projects": () => json({ ...openedMove, id: 9, name: "Office move" }, 201),
      "GET /admin/projects/choices?customer=kestrel-law": choices(true),
    });
    const opened = once("shown.bs.modal");
    await wrapper!.find(".bc-head a[href='/projects/new']").trigger("click");
    await opened;
    expect(router.currentRoute.value.name).toBe("admin-project-new");
    await win().find("select").setValue("kestrel-law");
    await flushPromises();
    await win().findAll("select").at(-1)!.setValue("QUO-2026-0089");
    await flushPromises();
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/projects/9");
    expect(useToastsStore().items.map((x) => x.message)).toEqual(["Started Office move."]);
  });
});
