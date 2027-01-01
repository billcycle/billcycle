// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import { answer, held, sent } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { json } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const setting = (name: string, value: Value | null, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: "text",
  value,
  default: "",
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});

// settings are a mail server with its password saved, beside the business's name, and everything the server says with
// them: 14 payments through PayPal this year, and two customers' autopay that charges a PayPal account.
const settings: Settings = {
  sections: [
    { name: "general", settings: [setting("business_name", "Fjord Works")] },
    {
      name: "mail",
      settings: [
        setting("smtp_host", "smtp.example.com"),
        setting("smtp_password", null, { default: null, secret: true, set: true }),
      ],
    },
  ],
  health: { mail: "ok" },
  debug_ends_at: "2026-12-26T18:00:00Z",
  in_use: { currencies: { USD: 40 }, languages: { en: 40 }, terms: { "30": 40 } },
  stripe: {
    webhook_url: "https://billing.example.com/webhooks/stripe",
    events: [],
    last_event_at: null,
    wallets: null,
  },
  paypal: {
    webhook_url: "https://billing.example.com/webhooks/paypal",
    events: [],
    last_event_at: null,
    payments: 14,
    ready: true,
    saving: true,
    autopay: 2,
  },
  online: true,
  paying: {
    site: "billing.example.com",
    methods: ["card"],
    fee_percent: 0,
    fee_fixed: 0,
    paypal_fee_percent: 0,
    paypal_fee_fixed: 0,
    online_only: false,
  },
  expiring: [
    {
      id: 7,
      customer: { slug: "atlas-fabrication", name: "Atlas Fabrication" },
      brand: "visa",
      last4: "4242",
      exp_month: 1,
      exp_year: 2027,
      ends_on: "2027-01-31",
    },
  ],
  last_code: {
    by: "Sam Ortiz",
    customer: { slug: "atlas-fabrication", name: "Atlas Fabrication" },
    at: "2026-12-05T15:42:00Z",
  },
  charge_days: { issued: 19, due: 3 },
  bank_autopay: 4,
  late_fee_figures: { count: 1, totals: [{ currency: "USD", total: 2500 }], example: null },
  pictures: { logo: "/files/logo.png", logo_dark: "", icon: "" },
};

// said is what the server says beside the settings, as a page reads it from the form.
const said = (form: ReturnType<typeof useSettingsForm>) => ({
  health: form.health.value,
  debug: form.debugEndsAt.value,
  inUse: form.inUse.value,
  stripe: form.stripe.value,
  paypal: form.paypal.value,
  online: form.online.value,
  paying: form.paying.value,
  expiring: form.expiring.value,
  lastCode: form.lastCode.value,
  chargeDays: form.chargeDays.value,
  bankAutopay: form.bankAutopay.value,
  fees: form.lateFeeFigures.value,
  pictures: form.pictures.value,
});
const everything = {
  health: settings.health,
  debug: settings.debug_ends_at,
  inUse: settings.in_use,
  stripe: settings.stripe,
  paypal: settings.paypal,
  online: true,
  paying: settings.paying,
  expiring: settings.expiring,
  lastCode: settings.last_code,
  chargeDays: settings.charge_days,
  bankAutopay: settings.bank_autopay,
  fees: settings.late_fee_figures,
  pictures: settings.pictures,
};

describe("one section of the settings as a form", () => {
  it("has nothing to say until the settings are read, says why they could not be, and all of it once they are", async () => {
    const form = onPage(() => useSettingsForm("mail")).made;
    const nothing = {
      health: null,
      debug: null,
      inUse: null,
      stripe: null,
      paypal: null,
      online: false,
      paying: null,
      expiring: [],
      lastCode: null,
      chargeDays: null,
      bankAutopay: null,
      fees: null,
      pictures: null,
    };
    expect(form.ready.value).toBe(false);
    expect(said(form)).toEqual(nothing);
    expect(form.other("general", "business_name")).toBeNull();
    expect(form.dirty.value).toEqual([]);

    answer(fetchMock, { "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    await form.load();
    expect(form.loadError.value).toBe("The database is not answering.");
    expect(form.ready.value).toBe(false);
    expect(said(form)).toEqual(nothing);

    answer(fetchMock, { "GET /admin/settings": settings });
    await form.load();
    expect(form.loadError.value).toBe("");
    expect(form.ready.value).toBe(true);
    expect(said(form)).toEqual(everything);
    expect(form.values).toEqual({ smtp_host: "smtp.example.com", smtp_password: null });
    expect(form.other("general", "business_name")?.value).toBe("Fjord Works");
    expect(form.other("general", "phone")).toBeNull();
  });

  it("keeps what the page had of what a save could not read again", async () => {
    const form = onPage(() => useSettingsForm("mail")).made;
    answer(fetchMock, {
      "GET /admin/settings": settings,
      "PATCH /admin/settings/mail": {
        changed: ["smtp_host"],
        cleared: ["smtp_password"],
        settings: {
          ...settings,
          sections: [{ name: "mail", settings: [setting("smtp_host", "mail.example.com")] }],
          health: null,
          in_use: null,
          expiring: null,
          last_code: null,
          charge_days: null,
          bank_autopay: null,
          late_fee_figures: null,
          pictures: null,
          paypal: { ...settings.paypal, payments: null, autopay: null },
        },
      },
    });
    await form.load();
    form.values.smtp_host = "mail.example.com";
    expect(await form.save()).toBe(true);
    expect(sent(fetchMock, "PATCH /admin/settings/mail")).toEqual({ smtp_host: "mail.example.com" });
    expect(form.settings.value.smtp_host?.value).toBe("mail.example.com");
    expect(form.cleared.value).toEqual(["smtp_password"]);
    expect(said(form)).toEqual(everything);
  });

  // mail is the settings with the mail server as it stands: whom it is from and how long it is kept trying, and its
  // password, none saved until it is set.
  const mail = (host: string, from: string, minutes: number, set: boolean): Settings => ({
    ...settings,
    sections: [
      {
        name: "mail",
        settings: [
          setting("smtp_host", host),
          setting("from_name", from),
          setting("retry_for", minutes, { kind: "integer" }),
          setting("smtp_password", null, { default: null, secret: true, set }),
        ],
      },
    ],
  });
  const saved = (now: Settings) => ({ changed: [], cleared: [], settings: now });
  // hours is a length typed as hours and minutes, and kept in minutes, as the page's box writes it and reads it.
  const hours = {
    write: (v: Value | null | undefined): string =>
      `${Math.floor(Number(v ?? 0) / 60)}:${String(Number(v ?? 0) % 60).padStart(2, "0")}`,
    read: (typed: string): Value => {
      const [, h, m] = /^(\d+):(\d\d?)$/.exec(typed) ?? [];
      return m === undefined ? typed : Number(h) * 60 + Number(m);
    },
  };

  it("keeps what is typed while a save is on its way, as a change still to save, and takes the rest as saved", async () => {
    const late = held();
    answer(fetchMock, { "GET /admin/settings": mail("", "", 5, false), "PATCH /admin/settings/mail": late.answer });
    const { form, box } = onPage(() => {
      const made = useSettingsForm("mail");
      return { form: made, box: made.boxOf("retry_for", hours.write, hours.read) };
    }).made;
    await form.load();
    Object.assign(form.values, { smtp_host: " mail.example.com ", smtp_password: "first" });
    box.value = "01:30";
    const saving = form.save();
    Object.assign(form.values, { from_name: "Billing", smtp_password: "second" });
    box.value = "1:3";
    await late.give(saved(mail("mail.example.com", "", 90, true)));
    expect(await saving).toBe(true);
    expect(form.values).toEqual({
      smtp_host: "mail.example.com",
      from_name: "Billing",
      retry_for: 63,
      smtp_password: "second",
    });
    expect(box.value).toBe("1:3");
    expect(form.changes.value).toEqual({ from_name: "Billing", retry_for: 63, smtp_password: "second" });
    form.discard();
    expect(form.values).toEqual({
      smtp_host: "mail.example.com",
      from_name: "",
      retry_for: 90,
      smtp_password: null,
    });
    expect(box.value).toBe("1:30");
  });

  it("puts back what is discarded while a save is on its way as that save leaves it", async () => {
    const late = held();
    answer(fetchMock, { "GET /admin/settings": mail("", "", 5, false), "PATCH /admin/settings/mail": late.answer });
    const form = onPage(() => useSettingsForm("mail")).made;
    await form.load();
    form.values.smtp_password = "typed";
    const saving = form.save();
    form.discard();
    expect(form.values.smtp_password).toBe("");
    await late.give(saved(mail("", "", 5, true)));
    expect(await saving).toBe(true);
    // Left empty, the password just saved would be a change: taken away by the next save.
    expect(form.values.smtp_password).toBeNull();
    expect(form.dirty.value).toEqual([]);
  });

  it("keeps what is typed while the settings are read again, and what a save answered before that read did", async () => {
    const reads = [held(), held()];
    const [second, third] = reads;
    answer(fetchMock, {
      "GET /admin/settings": mail("mail.example.com", "", 5, true),
      "PATCH /admin/settings/mail": saved(mail("mail.example.com", "Billing", 5, true)),
    });
    const form = onPage(() => useSettingsForm("mail")).made;
    await form.load();
    answer(fetchMock, {
      "GET /admin/settings": () => reads.shift()!.answer(),
      "PATCH /admin/settings/mail": saved(mail("smtp.example.com", "Billing", 5, true)),
    });
    void form.load();
    form.values.from_name = "Billing";
    await second!.give(mail("smtp.example.com", "", 5, true));
    expect(form.values).toMatchObject({ smtp_host: "smtp.example.com", from_name: "Billing" });
    expect(form.dirty.value).toEqual(["from_name"]);

    void form.load();
    expect(await form.save()).toBe(true);
    await third!.give(mail("smtp.example.com", "", 5, true));
    expect(form.settings.value.from_name?.value).toBe("Billing");
    expect(form.dirty.value).toEqual([]);
  });

  it("says why a save was refused, in a notice as well once the page has been left or what would say it has gone", async () => {
    const refusal = () =>
      json(
        { error: "mail.example.com is not answering.", code: "unavailable", details: { setting: "smtp_host" } },
        503,
      );
    const answers = [held(), held(), held()];
    const [seen, unseen, gone] = answers;
    const { made: form, leave } = onPage(() => useSettingsForm("mail"));
    answer(fetchMock, {
      "GET /admin/settings": settings,
      "PATCH /admin/settings/mail": () => answers.shift()!.answer(),
    });
    await form.load();
    form.values.smtp_host = "mail.example.com";
    const first = form.save();
    await seen!.give(refusal());
    expect(await first).toBe(false);
    expect(form.refused).toEqual({ setting: "smtp_host", message: "mail.example.com is not answering.", line: 0 });
    expect(notices()).toEqual([]);

    const second = form.save(false);
    await unseen!.give(refusal());
    expect(await second).toBe(false);
    expect(notices()).toEqual(["mail.example.com is not answering."]);

    const third = form.save();
    leave();
    await gone!.give(refusal());
    expect(await third).toBe(false);
    expect(notices()).toHaveLength(2);
  });

  it("holds in a box what is typed, and in its setting what that reads as, until the setting is changed otherwise", async () => {
    const minutes = (n: number) => ({
      ...settings,
      sections: [{ name: "mail", settings: [setting("retry_every", n, { kind: "integer", default: 10 })] }],
    });
    answer(fetchMock, {
      "GET /admin/settings": minutes(5),
      "PATCH /admin/settings/mail": { changed: ["retry_every"], cleared: [], settings: minutes(90) },
    });
    const { form, box } = onPage(() => {
      const made = useSettingsForm("mail");
      return { form: made, box: made.boxOf("retry_every", hours.write, hours.read) };
    }).made;
    expect(box.value).toBe("0:00");
    await form.load();
    expect(box.value).toBe("0:05");

    // What is typed on the way to a length reads as nothing yet: it is held as typed, and would be sent so.
    for (const [typed, kept] of [
      ["", ""],
      ["1", "1"],
      ["1:", "1:"],
      ["1:3", 63],
      ["1:30", 90],
    ] as const) {
      box.value = typed;
      await nextTick();
      expect(box.value).toBe(typed);
      expect(form.changes.value).toEqual({ retry_every: kept });
    }

    form.reset("retry_every");
    await nextTick();
    expect(box.value).toBe("0:10");
    box.value = "0:5";
    form.discard();
    expect(box.value).toBe("0:05");
    box.value = "01:30";
    expect(await form.save()).toBe(true);
    expect(sent(fetchMock, "PATCH /admin/settings/mail")).toEqual({ retry_every: 90 });
    expect(box.value).toBe("1:30");
  });

  it("puts a setting's default back, and leaves alone a secret, which has none, and what is no setting", async () => {
    const form = onPage(() => useSettingsForm("mail")).made;
    answer(fetchMock, { "GET /admin/settings": settings });
    await form.load();
    for (const name of ["smtp_host", "smtp_password", "smtp_fax"]) {
      form.reset(name);
    }
    expect(form.values).toEqual({ smtp_host: "", smtp_password: null });
    expect(form.dirty.value).toEqual(["smtp_host"]);
    form.discard();
    expect(form.values.smtp_host).toBe("smtp.example.com");
  });
});
