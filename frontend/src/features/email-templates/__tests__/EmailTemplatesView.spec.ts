// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import EmailTemplatesView from "@/features/email-templates/EmailTemplatesView.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

import { NOW, drawn, samEdited } from "./templates";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ now: NOW, toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };
async function open(answers: Answers): Promise<VueWrapper> {
  useAdminSessionStore().me = sam;
  answer(fetchMock, { "GET /admin/settings": { health: {} }, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...[
        "general",
        "branding",
        "invoicing",
        "taxes",
        "payments",
        "autopay",
        "late-fees",
        "custom-fields",
        "portal",
        "mail",
        "signin",
        "team",
        "roles",
        "server",
      ].map((name) => ({ path: `/settings/${name}`, name: `admin-settings-${name}`, component: Blank })),
      { path: "/settings/templates", name: "admin-settings-templates", component: EmailTemplatesView },
      { path: "/settings/templates/:kind", name: "admin-settings-template", component: Blank },
    ],
  });
  await router.push("/settings/templates");
  wrapper = mount(EmailTemplatesView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// rows are each section's rows as text: the name with Edited beside it, then the line under it.
const rows = (w: VueWrapper, section: number): string[][] =>
  w
    .findAll("section.card")
    [section]!.findAll("li")
    .map((li) => [li.get(".fw-semibold").text().replace(/\s+/g, " "), ...li.findAll(".small").map((s) => s.text())]);

describe("Settings › Email templates", () => {
  it("lists every email customers get, as drawn, with when it goes, when it last went and who changed it", async () => {
    const w = await open({ "GET /admin/email-templates": drawn() });
    expect(w.get(".bc-head h2").text()).toBe("Email templates");
    expect(w.get(".bc-head .bc-sub").text()).toBe(
      "Every email BillCycle sends, as HTML you can change, in each language, with a live preview and a test send.",
    );
    const [customers, staff] = w.findAll("section.card");
    expect(customers!.get(".bc-sec-head h2").text()).toBe("Emails customers get");
    expect(customers!.get(".bc-sec-head p").text()).toBe(
      "27 emails. Each one's HTML is yours to change, with one version for each language a customer can be offered (English). A customer gets the one in their language; until a version is changed, BillCycle's own is sent.",
    );
    expect(rows(w, 0)).toEqual([
      [
        "New invoice",
        "When an invoice is sent, by hand or by the subscription run, to everyone the customer's invoices go to · Last sent Dec 3, 3:22 PM",
      ],
      ["Reminder before the due date", "As set under Late fees · Last sent today, 7:00 AM"],
      [
        "Overdue reminder Edited",
        "As set under Late fees · Last sent Nov 30, 8:00 AM · English edited by Sam Ortiz, Nov 19",
      ],
      ["Late fee added", "When a late fee is added · Last sent Nov 28, 8:00 AM"],
      ["Receipt", "When a payment succeeds · Last sent yesterday, 9:12 AM"],
      ["Bank payment started", "When a bank payment starts to clear · Last sent Dec 4, 4:40 PM"],
      ["Bank payment returned", "When the bank returns a bank payment · Not sent yet"],
      ["Before an autopay charge", "As set under Autopay · Not sent yet"],
      [
        "Autopay failed Edited",
        "After each failed try · Last sent yesterday, 2:02 PM · English edited by Sam Ortiz, Nov 19",
      ],
      ["Another card asked for", "When staff ask for another card or bank account for autopay · Not sent yet"],
      ["Card expiring", "As set under Autopay · Not sent yet"],
      ["Autopay turned on", "When autopay is turned on for a subscription · Last sent yesterday, 10:43 AM"],
      ["Support code", "When staff ask to turn autopay on for the customer · Last sent yesterday, 10:38 AM"],
      ["Link to turn on autopay", "When staff send the customer a link to turn autopay on · Not sent yet"],
      ["Payment method asked for", "When staff ask the customer to add a payment method · Not sent yet"],
      ["PayPal account removed", "When the PayPal account autopay charges is removed in PayPal · Not sent yet"],
      [
        "Autopay paused",
        "When autopay next runs, after Settings stops it charging the customer's bank account or PayPal account · Not sent yet",
      ],
      ["Subscription cancelled", "When the customer cancels a subscription · Last sent Dec 4, 7:12 PM"],
      ["Subscription run skipped", "When staff skip a run and ask for the customer to be told · Not sent yet"],
      ["Subscription ended", "When staff end a subscription and ask for the customer to be told · Not sent yet"],
      ["Subscription amount changed", "When what a subscription bills changes · Not sent yet"],
      ["New quote", "When a quote is sent · Last sent Dec 1, 9:00 AM"],
      ["Quote reminder", "In the week before a quote runs out, or when staff remind the customer of it · Not sent yet"],
      ["Quote approved", "To the customer, when they approve · Last sent Dec 3, 10:05 AM"],
      ["Credit note", "When a credit note is issued · Last sent Dec 2, 2:30 PM"],
      ["Portal invitation", "When a customer or a person is added · Last sent Dec 4, 11:15 AM"],
      ["Sign-in link", "When a customer asks for one · Last sent today, 9:31 AM"],
    ]);
    // Staff's emails say who they go to, and no Last sent.
    expect(staff!.get(".bc-sec-head h2").text()).toBe("Emails staff get");
    expect(staff!.find(".bc-sec-head p").exists()).toBe(false);
    expect(rows(w, 1)).toEqual([
      ["A quote was decided", "To Admins and Billing, when a customer approves or declines"],
      ["Autopay stopped", "To Admins and Billing, after the last try fails"],
      ["A subscription was cancelled", "To the address set under Customer portal, when a customer cancels"],
      ["A change was asked for", "To Admins and Billing, when a customer asks for a change to a subscription"],
      ["A project's budget is 80% used", "To its lead, when its hours pass 80% of its budget"],
      ["Password reset", "To a staff member who asks, for a local account"],
    ]);
    // Edited is the drawn chip.
    expect(customers!.findAll(".badge").map((b) => [b.text(), b.classes("bg-primary-subtle")])).toEqual([
      ["Edited", true],
      ["Edited", true],
    ]);
    // Each Edit opens its email's editor, named for whoever cannot see the row.
    const edit = customers!.findAll("a.btn")[2]!;
    expect(edit.text()).toBe("Edit");
    expect(edit.attributes("href")).toBe("/settings/templates/overdue");
    expect(edit.attributes("aria-label")).toBe("Edit Overdue reminder");
    expect(edit.classes()).toEqual(expect.arrayContaining(["btn-outline-secondary", "btn-sm", "flex-none"]));
    // The page is Customers' Email templates in the side nav.
    const nav = w.get(".bc-sidenav a[href='/settings/templates']");
    expect(nav.text()).toBe("Email templates");
    expect(nav.attributes("aria-current")).toBe("page");
    expect(nav.find(".bi-envelope-paper").exists()).toBe(true);
  });

  it("says when a template no longer works, as BillCycle's own goes out in its place, and a staff email edited", async () => {
    const list = drawn();
    list.items[2] = { ...list.items[2]!, edited: [{ ...samEdited, broken: "html, line 3: no {{invoice.gone}}" }] };
    list.items[32] = { ...list.items[32]!, edited: [samEdited] };
    const w = await open({ "GET /admin/email-templates": list });
    expect(rows(w, 0)[2]).toEqual([
      "Overdue reminder Edited",
      "As set under Late fees · Last sent Nov 30, 8:00 AM · English edited by Sam Ortiz, Nov 19",
      "No longer works: BillCycle's own is sent until it is fixed.",
    ]);
    expect(w.findAll("section.card")[0]!.findAll("li")[2]!.get(".text-danger").text()).toBe(
      "No longer works: BillCycle's own is sent until it is fixed.",
    );
    expect(rows(w, 1)[5]).toEqual([
      "Password reset Edited",
      "To a staff member who asks, for a local account · English edited by Sam Ortiz, Nov 19",
    ]);
  });

  it("names a kind and a language it has no words for by themselves", async () => {
    const w = await open({
      "GET /admin/email-templates": {
        items: [
          { kind: "no_such_email", customer: true, last_sent: null, edited: [{ ...samEdited, language: "tlh" }] },
        ],
        languages: ["en", "tlh"],
      },
    });
    expect(w.get(".bc-sec-head p").text()).toContain("a customer can be offered (English and tlh).");
    expect(rows(w, 0)).toEqual([["no_such_email Edited", "Not sent yet · tlh edited by Sam Ortiz, Nov 19"]]);
  });

  it("says why the list could not be read", async () => {
    const w = await open({
      "GET /admin/email-templates": () => json({ error: "The database is not answering." }, 503),
    });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("section.card").exists()).toBe(false);
  });
});
