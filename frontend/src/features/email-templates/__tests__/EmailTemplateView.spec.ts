// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import type { Template, Templates } from "@/features/email-templates/api";
import EmailTemplateView from "@/features/email-templates/EmailTemplateView.vue";
import { LANGUAGES } from "@/i18n/languages";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import {
  DRAWN_HTML,
  DRAWN_SUBJECT,
  NOW,
  PREVIEWED,
  at,
  copperline,
  drawn,
  osprey,
  overdue,
  samEdited,
} from "./templates";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // The preview waits a moment after the typing stops, which the tests pass over at once.
  vi.useFakeTimers({ now: NOW, toFake: ["Date", "setTimeout", "clearTimeout"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };

// settings are those the editor reads, as first start leaves them: reminders 3 days before the due date and 3, 7 and 14
// days after it; autopay's email 3 days before a charge, and a card's customer asked 30 days before it runs out.
function settings(values: Record<string, unknown> = {}): unknown {
  const setting = (name: string, value: unknown, choices: string[] | null = null) => ({
    name,
    kind: "text",
    value: name in values ? values[name] : value,
    default: value,
    secret: false,
    set: false,
    recent: false,
    choices,
    required: false,
    pinned: "",
    changed: null,
  });
  return {
    sections: [
      {
        name: "late_fees",
        settings: [setting("remind_before", true), setting("remind_before_days", 3), setting("remind_after", "3,7,14")],
      },
      {
        name: "autopay",
        settings: [setting("email_before", true), setting("email_before_days", 3), setting("expiry_reminder", 30)],
      },
    ],
    health: { mail: "ok" },
  };
}

const KIND = "/admin/email-templates/overdue";
const PREVIEW = `POST ${KIND}/previews`;
const answers = (more: Answers = {}): Answers => ({
  "GET /admin/settings": settings(),
  "GET /admin/email-templates": drawn(),
  [`GET ${KIND}`]: overdue(),
  [`GET ${KIND}/samples`]: { items: [copperline, osprey] },
  [PREVIEW]: PREVIEWED,
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(more: Answers = {}, me: Staff = admin, kind = "overdue"): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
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
        "templates",
        "mail",
        "signin",
        "team",
        "roles",
        "server",
      ].map((name) => ({ path: `/settings/${name}`, name: `admin-settings-${name}`, component: Blank })),
      { path: "/settings/templates/:kind", name: "admin-settings-template", component: EmailTemplateView },
      { path: "/profile", name: "admin-profile", component: Blank },
    ],
  });
  await router.push(`/settings/templates/${kind}`);
  wrapper = mount(EmailTemplateView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// settle passes over the moment the preview waits after the typing stops, and lets it be written.
async function settle(): Promise<void> {
  vi.advanceTimersByTime(400);
  await flushPromises();
}

const said = (w: VueWrapper, selector: string): string => w.get(selector).text().replace(/\s+/g, " ").trim();
const html = (w: VueWrapper) => w.get<HTMLTextAreaElement>("textarea");
const subject = (w: VueWrapper) => w.get<HTMLInputElement>("input.font-monospace");
const tryRow = (w: VueWrapper) => w.get(".bc-set-pad.border-top.d-flex");
const button = (w: VueWrapper, words: string) => w.findAll("button").find((b) => b.text() === words)!;
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message, t.icon]);
const refusal = (field: string, message: string) => () =>
  json({ error: message, code: "validation_failed", details: { field, line: 3, problem: "no such thing" } }, 422);

describe("Settings › Email templates, one template", () => {
  it("opens the template as drawn, beside its preview from the last sending", async () => {
    const w = await open();
    expect(said(w, ".bc-head h2")).toBe("Email templates");
    expect(said(w, ".bc-head .bc-sub")).toBe("All templates · Overdue reminder · edited by Sam Ortiz, Nov 19");
    expect(w.get(".bc-head .bc-sub a").attributes("href")).toBe("/settings/templates");
    expect(said(w, ".bc-sec-head h2")).toBe("Overdue reminder");
    expect(said(w, ".bc-sec-head p")).toBe("Sent 3, 7 and 14 days after the due date, as set under Late fees.");
    expect(w.get(".bc-sec-head p a").attributes("href")).toBe("/settings/late-fees");
    // English alone, and who changed it.
    const languages = w.get(".btn-group[role='group']");
    expect(languages.attributes("aria-label")).toBe("Language");
    expect(
      languages.findAll("button").map((b) => [b.text(), b.classes("active"), b.attributes("aria-pressed")]),
    ).toEqual([["English (edited)", true, "true"]]);
    expect(said(w, ".bc-set-pad .form-text")).toBe("English: edited by Sam Ortiz, Nov 19.");
    expect(w.findAll("label").map((l) => l.text())).toEqual(["Subject", "HTML"]);
    expect(subject(w).element.value).toBe(DRAWN_SUBJECT);
    expect(html(w).element.value).toBe(DRAWN_HTML);
    expect(html(w).attributes("rows")).toBe("18");
    expect(html(w).classes()).toEqual(expect.arrayContaining(["font-monospace", "small"]));
    expect(said(w, `#${html(w).attributes("aria-describedby")}`)).toBe(
      "The whole email: its layout, colours and words. Checked before saving: every variable must be one BillCycle knows, and the link to pay must be there.",
    );
    // The variables, the custom field among them, and a list as its section.
    const variables = w.findAll("button.font-monospace");
    expect(variables.map((b) => b.text())).toEqual([
      "{{contact.first_name}}",
      "{{customer.name}}",
      "{{invoice.number}}",
      "{{invoice.title}}",
      "{{invoice.due_date}}",
      "{{invoice.balance}}",
      "{{invoice.pay_url}}",
      "{{late_fee.notice}}",
      "{{business.name}}",
      "{{business.logo_url}}",
      "{{brand.accent}}",
      "{{invoice.po_number}}",
      "{{#autopay.invoices}}",
    ]);
    expect(variables[0]!.attributes("title")).toBe("What contact.first_name holds.");
    expect(w.text()).toContain("Click one to put it where the cursor is. Custom fields are listed too.");
    // The preview, from the last sending.
    expect(w.text()).toContain("Live preview");
    const preview = w.get("select");
    expect(preview.attributes("aria-label")).toBe("Preview with");
    expect(preview.findAll("option").map((o) => o.text())).toEqual([
      "INV-2026-0358 · Copperline Logistics",
      "INV-2026-0281 · Osprey Charter Services",
    ]);
    expect(w.findAll(".bc-mail-head dt").map((d) => d.text())).toEqual(["To", "Subject"]);
    expect(w.findAll(".bc-mail-head dd").map((d) => d.text())).toEqual([
      "ap@copperline.example",
      "Overdue: invoice was due Nov 14",
    ]);
    expect(w.get("iframe").attributes("srcdoc")).toBe(PREVIEWED.html);
    expect(sent(fetchMock, PREVIEW)).toEqual({ language: "en", subject: DRAWN_SUBJECT, html: DRAWN_HTML, sample: 358 });
    // Send a test, Reset, and the bar.
    expect(
      tryRow(w)
        .findAll("button")
        .map((b) => [b.text(), b.attributes("disabled")]),
    ).toEqual([
      ["Send a test to me", undefined],
      ["Reset to BillCycle's", undefined],
    ]);
    expect(said(w, ".bc-set-pad.border-top .small")).toBe(
      "Sends to sam@harborpine.example, filled in from INV-2026-0358, in English. Nothing is saved.",
    );
    expect(said(w, ".bc-savebar .grow")).toBe(
      "Saved, it goes out with the next overdue reminder in English. Every change is logged under Activity.",
    );
    expect(w.get(".bc-savebar .btn-primary").attributes("disabled")).toBeDefined();
    // The side nav says where this is, and the settings were read once, for the nav and the days.
    expect(w.get(".bc-sidenav a[href='/settings/templates']").attributes("aria-current")).toBe("page");
    expect(asked(fetchMock).filter((a) => a === "GET /admin/settings")).toHaveLength(1);
    expect(asked(fetchMock)).toContain(`GET ${KIND}?language=en`);
  });

  it("writes the preview again a moment after the typing stops, saying under its part what the server refused", async () => {
    const w = await open();
    const nope = `${DRAWN_HTML}{{invoice.nope}}`;
    answer(
      fetchMock,
      answers({ [PREVIEW]: refusal("html", "The HTML, line 3: there is no variable {{invoice.nope}}.") }),
    );
    await html(w).setValue(nope);
    expect(asked(fetchMock).filter((a) => a === PREVIEW)).toHaveLength(1);
    await settle();
    expect(sent(fetchMock, PREVIEW)).toEqual({ language: "en", subject: DRAWN_SUBJECT, html: nope, sample: 358 });
    expect(html(w).classes()).toContain("is-invalid");
    expect(said(w, "textarea + .invalid-feedback")).toBe("The HTML, line 3: there is no variable {{invoice.nope}}.");
    expect(html(w).attributes("aria-describedby")).toContain(w.get("textarea + .invalid-feedback").attributes("id"));
    // The last preview that could be written stays, and the change waits to be saved.
    expect(w.get("iframe").attributes("srcdoc")).toBe(PREVIEWED.html);
    expect(said(w, ".bc-savebar .grow")).toBe("1 unsaved change");
    // The subject's refusal is said under the subject.
    answer(fetchMock, answers({ [PREVIEW]: refusal("subject", "The subject: it is empty.") }));
    await subject(w).setValue("");
    await settle();
    expect(subject(w).classes()).toContain("is-invalid");
    expect(said(w, "input + .invalid-feedback")).toBe("The subject: it is empty.");
    expect(html(w).classes()).not.toContain("is-invalid");
    expect(said(w, ".bc-savebar .grow")).toBe("2 unsaved changes");
    // Fixed, the preview is written again, and the refusal goes.
    answer(fetchMock, answers({ [PREVIEW]: { subject: "Overdue", html: "<p>Fixed</p>" } }));
    await subject(w).setValue("Overdue");
    await settle();
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect(w.get("iframe").attributes("srcdoc")).toBe("<p>Fixed</p>");
    expect(w.findAll(".bc-mail-head dd")[1]!.text()).toBe("Overdue");
  });

  it("keeps only the answer to the last preview asked for", async () => {
    const w = await open();
    let reply: (r: Response) => void = () => undefined;
    const slow = new Promise<Response>((resolve) => (reply = resolve));
    fetchMock.mockImplementationOnce(() => slow);
    await html(w).setValue("<p>first</p>{{brand.powered_by}}");
    await settle();
    answer(fetchMock, answers({ [PREVIEW]: { subject: "Second", html: "<p>second</p>" } }));
    await html(w).setValue("<p>second</p>{{brand.powered_by}}");
    await settle();
    reply(json({ subject: "First", html: "<p>first</p>" }));
    await flushPromises();
    expect(w.get("iframe").attributes("srcdoc")).toBe("<p>second</p>");
    // So does a refusal that comes late.
    const late = new Promise<Response>((resolve) => (reply = resolve));
    fetchMock.mockImplementationOnce(() => late);
    await html(w).setValue("<p>third</p>");
    await settle();
    answer(fetchMock, answers({ [PREVIEW]: { subject: "Fourth", html: "<p>fourth</p>" } }));
    await html(w).setValue("<p>fourth</p>");
    await settle();
    reply(refusal("html", "The HTML: too late.")());
    await flushPromises();
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect(w.get("iframe").attributes("srcdoc")).toBe("<p>fourth</p>");
  });

  it("puts a variable where the cursor is, in the HTML or the subject, and a list in as its section", async () => {
    const w = await open();
    const area = html(w).element;
    const start = DRAWN_HTML.indexOf("Hello ");
    area.focus();
    await html(w).trigger("focus");
    area.setSelectionRange(start + "Hello ".length, start + "Hello {{contact.first_name}}".length);
    await button(w, "{{customer.name}}").trigger("click");
    expect(area.value).toBe(DRAWN_HTML.replace("Hello {{contact.first_name}}", "Hello {{customer.name}}"));
    await flushPromises();
    expect(document.activeElement).toBe(area);
    expect(area.selectionStart).toBe(start + "Hello {{customer.name}}".length);
    // A list goes around what is selected, with the cursor inside it.
    area.setSelectionRange(0, 0);
    await button(w, "{{#autopay.invoices}}").trigger("click");
    expect(area.value.startsWith("{{#autopay.invoices}}{{/autopay.invoices}}<!DOCTYPE html>")).toBe(true);
    await flushPromises();
    expect(area.selectionStart).toBe("{{#autopay.invoices}}".length);
    // In the subject once the cursor was there.
    const input = subject(w).element;
    await subject(w).trigger("focus");
    input.setSelectionRange(input.value.length, input.value.length);
    await button(w, "{{invoice.number}}").trigger("click");
    expect(input.value).toBe(`${DRAWN_SUBJECT}{{invoice.number}}`);
    // Each is previewed once the moment passes.
    await settle();
    expect(sent(fetchMock, PREVIEW)).toMatchObject({ subject: `${DRAWN_SUBJECT}{{invoice.number}}` });
    expect(said(w, ".bc-savebar .grow")).toBe("2 unsaved changes");
  });

  it("writes the preview from the sending chosen, and says so beside Send a test", async () => {
    const w = await open();
    answer(fetchMock, answers({ [PREVIEW]: { subject: "Overdue: invoice was due Nov 1", html: "<p>Osprey</p>" } }));
    await w.get("select").setValue("281");
    await flushPromises();
    expect(sent(fetchMock, PREVIEW)).toMatchObject({ sample: 281 });
    expect(w.findAll(".bc-mail-head dd").map((d) => d.text())).toEqual([
      "billing@osprey.example, ops@osprey.example",
      "Overdue: invoice was due Nov 1",
    ]);
    expect(said(w, ".bc-set-pad.border-top .small")).toContain("filled in from INV-2026-0281, in English.");
  });

  it("offers sendings of the same invoice with their days, and others by their customer and when they went", async () => {
    const again = { ...copperline, id: 359, at: at(11, 23, 8) };
    const invite = { id: 400, at: at(12, 4, 11, 15), to: ["sam@lumen.example"], customer: "", number: "" };
    const w = await open({ [`GET ${KIND}/samples`]: { items: [invite, copperline, again] } });
    expect(
      w
        .get("select")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual([
      "sam@lumen.example · Dec 4, 11:15 AM",
      "INV-2026-0358 · Copperline Logistics · Nov 30",
      "INV-2026-0358 · Copperline Logistics · Nov 23",
    ]);
    expect(said(w, ".bc-set-pad.border-top .small")).toContain("filled in from the email sent Dec 4, 11:15 AM, in");
  });

  it("shows each variable by its name for a kind never sent", async () => {
    const w = await open({ [`GET ${KIND}/samples`]: { items: [] } });
    const preview = w.get("select");
    expect(preview.attributes("disabled")).toBeDefined();
    expect(preview.findAll("option").map((o) => o.text())).toEqual(["Each variable by its name"]);
    expect(sent(fetchMock, PREVIEW)).toMatchObject({ sample: 0 });
    expect(w.findAll(".bc-mail-head dt").map((d) => d.text())).toEqual(["Subject"]);
    expect(said(w, ".bc-set-pad.border-top .small")).toBe(
      "Sends to sam@harborpine.example, with each variable by its name, in English. Nothing is saved.",
    );
  });

  it("saves the template, and says what the server refused under its part", async () => {
    const w = await open();
    const typed = DRAWN_HTML.replace("Hello", "Hi");
    await html(w).setValue(typed);
    expect(said(w, ".bc-savebar .grow")).toBe("1 unsaved change");
    answer(
      fetchMock,
      answers({ [`PUT ${KIND}/en`]: refusal("html", "The HTML: the link to pay, {{invoice.pay_url}}, is missing.") }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, `PUT ${KIND}/en`)).toEqual({ subject: DRAWN_SUBJECT, html: typed });
    expect(said(w, "textarea + .invalid-feedback")).toBe("The HTML: the link to pay, {{invoice.pay_url}}, is missing.");
    // Saved, the template stands as the server answered, and the bar says when it goes out.
    const saved = overdue({ html: typed, edited: { language: "en", by: "Sam Ortiz", at: at(12, 6, 11), broken: "" } });
    answer(fetchMock, answers({ [`PUT ${KIND}/en`]: saved }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(html(w).element.value).toBe(typed);
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect(said(w, ".bc-head .bc-sub")).toBe("All templates · Overdue reminder · edited by Sam Ortiz, Dec 6");
    expect(said(w, ".bc-savebar .grow")).toContain("Saved, it goes out with the next overdue reminder in English.");
    expect(toasts()).toEqual([["success", "Saved.", undefined]]);
    // Nothing changed, a save does nothing.
    const puts = asked(fetchMock).filter((a) => a === `PUT ${KIND}/en`).length;
    await w.get("form").trigger("submit");
    expect(asked(fetchMock).filter((a) => a === `PUT ${KIND}/en`)).toHaveLength(puts);
  });

  it("says which template was saved once the page has been left", async () => {
    const late = held();
    const w = await open({ [`PUT ${KIND}/en`]: late.answer });
    await html(w).setValue(DRAWN_HTML.replace("Hello", "Hi"));
    await w.get("form").trigger("submit");
    w.unmount();
    await late.give(overdue());
    expect(notices()).toEqual(["Overdue reminder Saved."]);
  });

  it("says above the bar why a save failed for any other reason, and Discard puts the template back", async () => {
    const w = await open();
    await html(w).setValue("<p>changed</p>");
    answer(fetchMock, answers({ [`PUT ${KIND}/en`]: () => json({ error: "The database is not answering." }, 503) }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(said(w, ".bc-set-pad .alert-danger")).toBe("The database is not answering.");
    await button(w, "Discard").trigger("click");
    await flushPromises();
    expect(html(w).element.value).toBe(DRAWN_HTML);
    expect(said(w, ".bc-savebar .grow")).toContain("Saved, it goes out with");
    expect(sent(fetchMock, PREVIEW)).toMatchObject({ html: DRAWN_HTML });
  });

  it("puts BillCycle's own back with Reset, which waits while BillCycle's own is what goes", async () => {
    const w = await open();
    const own = overdue({
      subject: "Overdue: {{invoice.number}}",
      html: "<p>Ours</p>{{brand.powered_by}}",
      edited: null,
    });
    answer(fetchMock, answers({ [`DELETE ${KIND}/en`]: own }));
    await button(w, "Reset to BillCycle's").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`DELETE ${KIND}/en`);
    expect(html(w).element.value).toBe(own.html);
    expect(subject(w).element.value).toBe(own.subject);
    expect(toasts()).toEqual([["success", "Reset to BillCycle's own.", undefined]]);
    expect(button(w, "Reset to BillCycle's").attributes("disabled")).toBeDefined();
    expect(said(w, ".bc-head .bc-sub")).toBe("All templates · Overdue reminder");
    expect(said(w, ".bc-set-pad .form-text")).toBe("English: BillCycle's own, until it is changed.");
    expect(said(w, ".bc-savebar .grow")).toBe(
      "Every change here is saved when you press Save, and logged under Activity.",
    );
  });

  it("says above the bar why a reset failed", async () => {
    const w = await open({
      [`DELETE ${KIND}/en`]: () => json({ error: "BillCycle's own template is sent for this email already." }, 404),
    });
    await button(w, "Reset to BillCycle's").trigger("click");
    await flushPromises();
    expect(said(w, ".bc-set-pad .alert-danger")).toBe("BillCycle's own template is sent for this email already.");
    expect(html(w).element.value).toBe(DRAWN_HTML);
  });

  it("sends the template as it stands as a test, and says how it went", async () => {
    const w = await open();
    await html(w).setValue("<p>unsaved</p>");
    answer(fetchMock, answers({ [`POST ${KIND}/tests`]: { to: "sam@harborpine.example", sent: true, problem: "" } }));
    await button(w, "Send a test to me").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `POST ${KIND}/tests`)).toEqual({
      language: "en",
      subject: DRAWN_SUBJECT,
      html: "<p>unsaved</p>",
      sample: 358,
    });
    expect(toasts()).toEqual([
      ["success", "Test sent to sam@harborpine.example, filled in from INV-2026-0358, in English.", "send-check"],
    ]);
    useToastsStore().items = [];
    // The mail server refused it.
    answer(
      fetchMock,
      answers({ [`POST ${KIND}/tests`]: { to: "sam@harborpine.example", sent: false, problem: "550 mailbox full" } }),
    );
    await button(w, "Send a test to me").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "The test was not sent: 550 mailbox full", undefined]]);
    useToastsStore().items = [];
    // Email has nowhere to go.
    answer(
      fetchMock,
      answers({
        [`POST ${KIND}/tests`]: () =>
          json({ error: "Email has nowhere to go yet: set up Sending mail first.", code: "conflict" }, 409),
      }),
    );
    await button(w, "Send a test to me").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "Email has nowhere to go yet: set up Sending mail first.", undefined]]);
    // The template refused, under its part.
    answer(fetchMock, answers({ [`POST ${KIND}/tests`]: refusal("html", "The HTML, line 1: it is not closed.") }));
    await button(w, "Send a test to me").trigger("click");
    await flushPromises();
    expect(said(w, "textarea + .invalid-feedback")).toBe("The HTML, line 1: it is not closed.");
  });

  it("says a saved template no longer works, as BillCycle's own goes out in its place", async () => {
    const broken = { language: "en", by: "Sam Ortiz", at: at(11, 19, 10), broken: "html, line 3: no {{invoice.gone}}" };
    const w = await open({ [`GET ${KIND}`]: overdue({ edited: broken }) });
    expect(said(w, ".bc-set-pad .form-text")).toBe(
      "English: edited by Sam Ortiz, Nov 19. No longer works: BillCycle's own is sent until it is fixed.",
    );
    expect(said(w, ".bc-set-pad .form-text .text-danger")).toBe(
      "No longer works: BillCycle's own is sent until it is fixed.",
    );
  });

  it("says where to add an address for whoever has none to send a test to", async () => {
    const w = await open({}, { ...admin, email: "" });
    expect(button(w, "Send a test to me").attributes("disabled")).toBeDefined();
    expect(said(w, ".bc-set-pad.border-top .small")).toBe(
      "You have no email address to send a test to: add one under Profile.",
    );
    expect(w.get(".bc-set-pad.border-top .small a").attributes("href")).toBe("/profile");
  });

  it("lets whoever may only look read the template and preview it, without changing it", async () => {
    const w = await open({}, viewer);
    expect(html(w).attributes("disabled")).toBeUndefined();
    expect((html(w).element.closest("fieldset") as HTMLFieldSetElement).disabled).toBe(true);
    expect(
      tryRow(w)
        .findAll("button")
        .every((b) => b.attributes("disabled") !== undefined),
    ).toBe(true);
    expect(w.get("select").attributes("disabled")).toBeUndefined();
    expect(said(w, ".bc-savebar")).toBe("Your role can look at these settings, not change them.");
    await w.get("form").trigger("submit");
    expect(asked(fetchMock).some((a) => a.startsWith("PUT"))).toBe(false);
  });

  // The password reset's template, which an Admin alone changes, as its link lets whoever has it in.
  const RESET = "/admin/email-templates/password_reset";
  const resetEmail = (more: Partial<Template> = {}): Template =>
    overdue({
      kind: "password_reset",
      customer: false,
      permission: "staff.reset_passwords",
      html: '<a href="{{reset.url}}">Choose a new password</a>',
      required: ["reset.url"],
      ...more,
    });
  const resetAnswers = (more: Answers = {}): Answers => ({
    [`GET ${RESET}`]: resetEmail(),
    [`GET ${RESET}/samples`]: { items: [] },
    [`POST ${RESET}/previews`]: PREVIEWED,
    ...more,
  });
  const asksAgain = () => json({ error: "For this, type your password again.", code: "recent_sign_in_required" }, 403);

  it("lets Billing, who changes every other template, only read and preview the password reset's", async () => {
    const billing: Staff = { ...sam, role: "billing", permissions: ["settings.read", "settings.billing"] };
    const w = await open(resetAnswers(), billing, "password_reset");
    expect((html(w).element.closest("fieldset") as HTMLFieldSetElement).disabled).toBe(true);
    expect(button(w, "Send a test to me").attributes("disabled")).toBeDefined();
    expect(button(w, "Reset to BillCycle's").attributes("disabled")).toBeDefined();
    expect(said(w, ".bc-savebar")).toBe("Your role can look at these settings, not change them.");
    expect(w.get("iframe").attributes("srcdoc")).toBe(PREVIEWED.html);
  });

  const typed = '<a href="{{reset.url}}">Yours</a>';
  const pressed = (words: string) => (w: VueWrapper) => button(w, words).trigger("click");
  it.each([
    {
      does: "sends the test",
      request: `POST ${RESET}/tests`,
      asks: pressed("Send a test to me"),
      done: { to: "sam@harborpine.example", sent: true, problem: "" },
      says: "Test sent to sam@harborpine.example, with each variable by its name, in English.",
    },
    {
      does: "saves it",
      request: `PUT ${RESET}/en`,
      asks: (w: VueWrapper) => w.get("form").trigger("submit"),
      done: resetEmail({ html: typed }),
      says: "Saved.",
    },
    {
      does: "resets it",
      request: `DELETE ${RESET}/en`,
      asks: pressed("Reset to BillCycle's"),
      done: resetEmail({ edited: null }),
      says: "Reset to BillCycle's own.",
    },
  ])("asks an Admin for their password again, and $does once it is typed", async ({ request, asks, done, says }) => {
    const w = await open(resetAnswers({ [request]: asksAgain }), admin, "password_reset");
    const session = useAdminSessionStore();
    await html(w).setValue(typed);
    await asks(w);
    await flushPromises();
    expect(session.confirming).toBe(true);
    expect(toasts()).toEqual([]);
    answer(fetchMock, answers(resetAnswers({ [request]: done })));
    session.answered(true);
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === request)).toHaveLength(2);
    expect(toasts().map((said) => said[1])).toEqual([says]);
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("saves nothing when the password is put aside, and keeps what was typed", async () => {
    const w = await open(resetAnswers({ [`PUT ${RESET}/en`]: asksAgain }), admin, "password_reset");
    await html(w).setValue(typed);
    await w.get("form").trigger("submit");
    await flushPromises();
    useAdminSessionStore().answered(false);
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === `PUT ${RESET}/en`)).toHaveLength(1);
    expect(said(w, ".bc-set-pad .alert-danger")).toBe("For this, type your password again.");
    expect(html(w).element.value).toBe(typed);
    expect(said(w, ".bc-savebar .grow")).toBe("1 unsaved change");
  });

  it("says why the template could not be opened, or its preview written", async () => {
    let w = await open({
      [`GET ${KIND}`]: () => json({ error: 'There is no email "overdue".', code: "not_found" }, 404),
    });
    expect(said(w, ".alert-danger")).toBe('There is no email "overdue".');
    expect(w.find("form").exists()).toBe(false);
    wrapper?.unmount();
    w = await open({ [PREVIEW]: () => json({ error: "There is no overdue email 358.", code: "not_found" }, 404) });
    expect(said(w, ".bc-set-pad.py-4 .alert-danger")).toBe("There is no overdue email 358.");
  });

  // written is the list where staff write the overdue reminder in these languages, having changed these of them.
  const written = (languages: string[], changed: string[] = ["en"]): Templates => ({
    items: [
      { kind: "overdue", customer: true, last_sent: null, edited: changed.map((l) => ({ ...samEdited, language: l })) },
    ],
    languages,
  });
  const buttons = (w: VueWrapper) => w.get(".btn-group").findAll("button");

  it("opens each language's template by its name, once there are languages beside English", async () => {
    const two = { "GET /admin/email-templates": written(["en", "fr"]) };
    const w = await open(two);
    expect(buttons(w).map((b) => [b.text(), b.classes("active")])).toEqual([
      ["English (edited)", true],
      ["Français", false],
    ]);
    expect(said(w, ".bc-set-pad .form-text")).toBe(
      "English: edited by Sam Ortiz, Nov 19. The other languages send BillCycle's own until they are changed.",
    );
    await buttons(w)[0]!.trigger("click");
    expect(asked(fetchMock).filter((a) => a.startsWith(`GET ${KIND}?`))).toHaveLength(1);
    const french = overdue({ language: "fr", html: "<p>Bonjour</p>", edited: null });
    answer(fetchMock, answers({ ...two, [`GET ${KIND}?language=fr`]: french }));
    await buttons(w)[1]!.trigger("click");
    await flushPromises();
    expect(html(w).element.value).toBe("<p>Bonjour</p>");
    expect(w.get(".btn-group .active").text()).toBe("Français");
    expect(sent(fetchMock, PREVIEW)).toMatchObject({ language: "fr" });
    // One that cannot be opened says why above the bar, and goes once one can.
    answer(
      fetchMock,
      answers({ ...two, [`GET ${KIND}?language=en`]: () => json({ error: "The database is not answering." }, 503) }),
    );
    await buttons(w)[0]!.trigger("click");
    await flushPromises();
    expect(said(w, ".bc-set-pad .alert-danger")).toBe("The database is not answering.");
    answer(fetchMock, answers({ ...two, [`GET ${KIND}?language=en`]: overdue() }));
    await buttons(w)[0]!.trigger("click");
    await flushPromises();
    expect(w.find(".bc-set-pad .alert-danger").exists()).toBe(false);
  });

  it("opens no other language while something typed waits to be saved, and marks one saved or reset", async () => {
    const french = overdue({ language: "fr", html: "<p>Bonjour</p>", edited: null });
    const changed = overdue({ language: "fr", html: "<p>Salut</p>", edited: { ...samEdited, language: "fr" } });
    const w = await open({
      "GET /admin/email-templates": written(["en", "fr"]),
      [`GET ${KIND}`]: french,
      [`PUT ${KIND}/fr`]: changed,
      [`DELETE ${KIND}/fr`]: french,
    });
    expect(buttons(w).map((b) => b.text())).toEqual(["English (edited)", "Français"]);
    await html(w).setValue("<p>Salut</p>");
    expect(buttons(w).every((b) => b.attributes("disabled") !== undefined)).toBe(true);
    expect(said(w, ".bc-set-pad .form-text")).toBe(
      "Français: BillCycle's own, until it is changed. The other languages send BillCycle's own until they are changed. " +
        "Save or discard your changes to open another language.",
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(buttons(w).map((b) => [b.text(), b.attributes("disabled")])).toEqual([
      ["English (edited)", undefined],
      ["Français (edited)", undefined],
    ]);
    await button(w, "Reset to BillCycle's").trigger("click");
    await flushPromises();
    expect(buttons(w).map((b) => b.text())).toEqual(["English (edited)", "Français"]);
  });

  it("offers more than five languages in a list, each marked once changed", async () => {
    const all = Object.keys(LANGUAGES);
    const list = { "GET /admin/email-templates": written(all, ["en", "de"]) };
    const w = await open(list);
    const select = () => w.get<HTMLSelectElement>(".bc-set-pad select[aria-label='Language']");
    expect(w.find(".btn-group").exists()).toBe(false);
    expect(select().element.value).toBe("en");
    expect(
      select()
        .findAll("option")
        .map((o) => [o.text(), o.attributes("lang")]),
    ).toEqual(
      all.map((code) => {
        const name = LANGUAGES[code as keyof typeof LANGUAGES];
        return code === "en" || code === "de" ? [`${name} (edited)`, undefined] : [name, code];
      }),
    );
    const spanish = overdue({ language: "es", html: "<p>Hola</p>", edited: null });
    answer(fetchMock, answers({ ...list, [`GET ${KIND}?language=es`]: spanish }));
    await select().setValue("es");
    await flushPromises();
    expect([select().element.value, html(w).element.value]).toEqual(["es", "<p>Hola</p>"]);
    // One that cannot be opened leaves the list at the one open.
    answer(
      fetchMock,
      answers({ ...list, [`GET ${KIND}?language=ko`]: () => json({ error: "The database is not answering." }, 503) }),
    );
    await select().setValue("ko");
    await flushPromises();
    expect(select().element.value).toBe("es");
    expect(said(w, ".bc-set-pad .alert-danger")).toBe("The database is not answering.");
    // Nothing typed is lost to another.
    await html(w).setValue("<p>Buenas</p>");
    expect(select().attributes("disabled")).toBeDefined();
  });
});

describe("what the section says of when the email goes", () => {
  const sub = async (kind: string, values: Record<string, unknown> = {}, settled: unknown = undefined) => {
    const path = `/admin/email-templates/${kind}`;
    const w = await open(
      {
        "GET /admin/settings": settled === undefined ? settings(values) : settled,
        [`GET ${path}`]: overdue({ kind, required: ["brand.powered_by"] }),
        [`GET ${path}/samples`]: { items: [] },
        [`POST ${path}/previews`]: PREVIEWED,
      },
      admin,
      kind,
    );
    const words = said(w, ".bc-sec-head p");
    const link = w.find(".bc-sec-head p a");
    const help = said(w, `#${html(w).attributes("aria-describedby")}`);
    w.unmount();
    wrapper = null;
    return { words, to: link.exists() ? link.attributes("href") : "", help };
  };

  it("says the days set under Late fees and Autopay & retries, leading there, or that none goes", async () => {
    expect(await sub("overdue", { remind_after: "1" })).toMatchObject({
      words: "Sent 1 day after the due date, as set under Late fees.",
      to: "/settings/late-fees",
    });
    expect((await sub("overdue", { remind_after: "" })).words).toBe(
      "None is sent: no reminder goes after the due date, as set under Late fees.",
    );
    expect(await sub("reminder")).toMatchObject({
      words: "Sent 3 days before the due date, as set under Late fees.",
      to: "/settings/late-fees",
    });
    expect((await sub("reminder", { remind_before: false })).words).toBe(
      "None is sent: no reminder goes before the due date, as set under Late fees.",
    );
    expect(await sub("autopay_before")).toMatchObject({
      words: "Sent 3 days before each autopay charge, as set under Autopay & retries.",
      to: "/settings/autopay",
    });
    expect((await sub("autopay_before", { email_before: false })).words).toBe(
      "None is sent: no email goes before an autopay charge, as set under Autopay & retries.",
    );
    expect((await sub("card_expiring")).words).toBe(
      "Sent 30 days before a saved card runs out, as set under Autopay & retries.",
    );
    expect((await sub("card_expiring", { expiry_reminder: 0 })).words).toBe(
      "None is sent: nobody is asked for a new card, as set under Autopay & retries.",
    );
  });

  it("says when any other goes as the list does, and so does one whose settings could not be read", async () => {
    expect(await sub("receipt")).toEqual({
      words: "When a payment succeeds",
      to: "",
      help: "The whole email: its layout, colours and words. Checked before saving: every variable must be one BillCycle knows.",
    });
    const unread = () => json({ error: "The database is not answering." }, 503);
    expect((await sub("overdue", {}, unread)).words).toBe("As set under Late fees");
  });
});
