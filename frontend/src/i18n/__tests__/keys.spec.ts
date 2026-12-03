// SPDX-License-Identifier: Apache-2.0
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { en } from "@/content/locales/en";
import { usStates } from "@/content/places";
import type { ComingUp } from "@/features/emails/api";
import { periods } from "@/features/invoices/api";
import { kinds, type TaxBy } from "@/features/products/api";
import { billings, statuses as projectStatuses } from "@/features/projects/api";
import type { Device } from "@/features/profile/api";
import { AGES } from "@/features/reports/ages";
import { periods as reportPeriods, reports } from "@/features/reports/api";
import type { Area } from "@/features/team/api";
import { roles, type Permission } from "@/stores/adminSession";
import { modes } from "@/stores/theme";
import { KINDS, RECORDS } from "@/utils/customFields";

// Every device, area, permission, way of taxing and kind of thing coming up the API names, as the pages type them. Each
// list is checked against its type both ways: a name that is not one fails to compile, and so does a name added to the
// type and not here (Every).
const devices = ["computer", "phone", "tablet"] as const satisfies readonly Device[];
const taxBys = ["location", "one_rate"] as const satisfies readonly TaxBy[];
const comingKinds = [
  "invoice",
  "reminder",
  "overdue",
  "runs",
  "quote_reminder",
  "autopay_try",
  "autopay_before",
] as const satisfies readonly ComingUp["kind"][];
const areas = ["customers", "documents", "money", "work", "records", "settings"] as const satisfies readonly Area[];
const permissions = [
  "customers.read",
  "customers.edit",
  "customers.sign_ins",
  "customers.view_as",
  "documents.write",
  "quotes.send",
  "invoices.send",
  "invoices.void",
  "payments.record",
  "payments.charge",
  "autopay.turn_on",
  "payments.refund",
  "time.log",
  "time.edit_others",
  "projects.manage",
  "time.invoice",
  "products.edit",
  "records.read",
  "records.resend",
  "settings.read",
  "settings.billing",
  "settings.payments",
  "settings.providers",
  "settings.team",
  "staff.reset_passwords",
  "staff.make_admins",
  "settings.server",
] as const satisfies readonly Permission[];
type Every<T, L extends readonly T[]> = [Exclude<T, L[number]>] extends [never] ? true : false;
const everyName: [
  Every<Device, typeof devices>,
  Every<Area, typeof areas>,
  Every<Permission, typeof permissions>,
  Every<TaxBy, typeof taxBys>,
  Every<ComingUp["kind"], typeof comingKinds>,
] = [true, true, true, true, true];

// Every word is reached by a key, and a key with no words behind it shows the key itself on the page ("notFound.title")
// with nothing but a console warning to say so. This finds such a key before anybody sees it: every key written in the
// source, and every key a route gives as its title, must name words in English, the language every other falls back
// to. The words themselves, in content/locales, are what is looked in, not where keys are used.
//
// The source is read from the disk, not imported as text (?raw). V8 names a file imported so by the file itself, and
// the measure of what the tests reach would take one that no other test loads for a file with nothing in it to reach.
const src = join(import.meta.dirname, "../..");
const sources = readdirSync(src, { recursive: true, encoding: "utf8" })
  .filter((file) => /\.(ts|vue)$/.test(file) && !/(^|\/)__tests__\/|^content\/locales\//.test(file))
  .map((file) => ({ file, text: readFileSync(join(src, file), "utf8") }));

function words(key: string): unknown {
  return key.split(".").reduce<unknown>((at, part) => (at as Record<string, unknown> | undefined)?.[part], en);
}

// A key is written as t("…") wherever words are shown, as the keypath of words with parts put in them (<I18nT>), and
// as a route's title in router/. A keypath bound to what the code works out (:keypath) is not a key, and its family is
// listed below.
const written = /\bt\(\s*["']([^"']+)["']|(?<!:)\bkeypath="([^"]+)"/g;
const titled = /\btitle:\s*["']([^"']+)["']/g;
const patterns = (file: string): RegExp[] => (file.startsWith("router/") ? [written, titled] : [written]);

// The words of an entry worked out in code, in a composable or a page's script, hand <I18nT> their keypath as a
// property: a key alone (keypath: "…"), or a choice between whole keys (keypath: done ? "…" : "…"), which may start on
// the next line. Every quoted key in what follows keypath: on its line is read; one built with ${} is not a key, and
// its family is listed below.
const handed = /\bkeypath:\s*([^\n]*)/g;
const quoted = /["']([A-Za-z]\w*(?:\.\w+)+)["']/g;

describe("the words", () => {
  const keys = new Map<string, string>();
  const fromCode = new Set<string>();
  for (const { file, text } of sources) {
    for (const pattern of patterns(file)) {
      for (const match of text.matchAll(pattern)) {
        keys.set((match[1] ?? match[2])!, file);
      }
    }
    for (const property of text.matchAll(handed)) {
      for (const match of property[1]!.matchAll(quoted)) {
        keys.set(match[1]!, file);
        fromCode.add(match[1]!);
      }
    }
  }

  it("are found in the source, so this test is reading it", () => {
    expect(keys.size).toBeGreaterThan(5);
  });

  // The keypaths credit notes' words hand their entries, alone and as a choice, are among those read: so is every
  // other one handed as a property.
  it("are found in the keypaths code hands <I18nT>", () => {
    expect([...fromCode]).toEqual(
      expect.arrayContaining([
        "creditNotes.view.sentAgain",
        "creditNotes.view.givenBackVoid",
        "creditNotes.view.givenBack",
        "creditNotes.view.appliedItselfPart",
      ]),
    );
  });

  it.each([...keys])("%s, used in %s, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // A key put together in the code cannot be read off the page, so each such family is listed here with what fills it.
  it.each(modes)("theme.%s, which the colour choice puts together, has words in English", (mode) => {
    expect(typeof words(`theme.${mode}`)).toBe("string");
  });

  it("lists every device, area, permission, way of taxing and kind of thing coming up there is", () => {
    expect(everyName).toEqual([true, true, true, true, true]);
  });

  it.each(roles)("each family a role puts together has words in English for %s", (role) => {
    for (const family of ["roles", "team.roleOptions", "rolesPage.about"]) {
      expect(typeof words(`${family}.${role}`), `${family}.${role}`).toBe("string");
    }
  });

  it.each(devices)("each family a device puts together has words in English for %s", (device) => {
    for (const family of ["devices", "thisDevice", "yourDevice"]) {
      expect(typeof words(`${family}.${device}`), `${family}.${device}`).toBe("string");
    }
  });

  it.each(areas)("areas.%s, which Roles puts together, has words in English", (area) => {
    expect(typeof words(`areas.${area}`)).toBe("string");
  });

  it.each(permissions)("permissions.%s, which Roles puts together, has words in English", (permission) => {
    expect(typeof words(`permissions.${permission}`)).toBe("string");
  });

  it.each(["starttls", "tls", "none"])(
    "setup.securities.%s, which setup's port puts together, has words in English",
    (security) => {
      expect(typeof words(`setup.securities.${security}`)).toBe("string");
    },
  );

  it.each(billings)("projects' families a way of billing puts together have words in English for %s", (billing) => {
    for (const family of ["projects.window.billings", "projects.window.helps"]) {
      expect(typeof words(`${family}.${billing}`), `${family}.${billing}`).toBe("string");
    }
  });

  it.each(projectStatuses)("projects.statuses.%s, which a project's badge puts together, has words in English", (s) => {
    expect(typeof words(`projects.statuses.${s}`)).toBe("string");
  });

  // Settings › Custom fields says a field's record and type by the names the server gives them
  // (services/customfields.Records and Kinds), and a customer's form what a yes requires of each record.
  it.each(RECORDS)("each family a record puts together has words in English for %s", (on) => {
    for (const family of ["customFields.on", "customFields.records", "customFields.needs"]) {
      expect(typeof words(`${family}.${on}`), `${family}.${on}`).toBe("string");
    }
  });

  it.each(KINDS)("customFields.kinds.%s, which a field's type puts together, has words in English", (kind) => {
    expect(typeof words(`customFields.kinds.${kind}`)).toBe("string");
  });

  it.each(["sqlite", "postgres", "mysql", "mariadb"])(
    "server.engines.%s, which setup and Settings › Server put together, has words in English",
    (engine) => {
      expect(typeof words(`server.engines.${engine}`)).toBe("string");
    },
  );

  // What happened with a customer, by the action the server names (services/customers), and the fields a change names.
  it.each(["added", "changed", "archived", "restored", "note_added", "note_pinned", "note_unpinned", "other"])(
    "customers.entries.%s, which a customer's activity puts together, has words in English",
    (action) => {
      expect(typeof words(`customers.entries.${action}`)).toBe("string");
    },
  );

  it.each([
    "name",
    "contact",
    "email",
    "send_to",
    "phone",
    "tax_id",
    "address",
    "terms_days",
    "currency",
    "language",
    "tax_exempt",
    "exemption_certificate",
    "reminders",
    "late_fees",
    "quotes",
    "receipts",
  ])("customers.fields.%s, which a change on a customer's activity names, has words in English", (field) => {
    expect(typeof words(`customers.fields.${field}`)).toBe("string");
  });

  it.each(["name", "email", "both"])(
    "customers.alreadyMore.%s, which the notice of a customer already there puts together, has words in English",
    (same) => {
      expect(typeof words(`customers.alreadyMore.${same}`)).toBe("string");
    },
  );

  // A product's kind, by the list the price list offers, and the tax help in its window, by how the business is taxed.
  it.each(kinds)("products.kinds.%s, which the price list puts together, has words in English", (kind) => {
    expect(typeof words(`products.kinds.${kind}`)).toBe("string");
  });

  it.each(taxBys)("products.taxHelp.%s, which a product's window puts together, has words in English", (by) => {
    expect(typeof words(`products.taxHelp.${by}`)).toBe("string");
  });

  // Activity puts together the words for an entry's area, the line over a filtered list, how far back When goes, the
  // CSV's columns, a secret changed, a profile's details, and the settings sections an entry was made in, each by the
  // name the API or the page gives it. The words for each action and each setting are the server's to check, as it
  // knows them all (services/activity and services/settings).
  it.each([
    ...["sign_ins", "settings", "invoices", "autopay", "customers", "portal", "products", "other"].map(
      (area) => `activity.areas.${area}`,
    ),
    ...["sign_ins", "settings", "invoices", "autopay", "customers", "portal", "products"].map(
      (area) => `activity.matchedIn.${area}`,
    ),
    ...["last7", "last30", "thisYear"].map((when) => `activity.matchedWhen.${when}`),
    ...["last7", "last30", "thisYear", "anyTime"].map((when) => `activity.${when}`),
    ...["day", "time", "who", "what", "detail", "area", "from"].map((column) => `activity.csv.${column}`),
    ...["typed", "removed"].map((secret) => `activity.panel.${secret}`),
    ...["name", "email"].map((field) => `activity.profile.${field}`),
    ...["setup", "other"].map((words) => `activity.entries.${words}`),
    ...["registration", "locals"].map((field) => `activity.taxFields.${field}`),
    ...["name", "sku", "kind", "unit", "price", "taxable", "description"].map(
      (field) => `activity.productFields.${field}`,
    ),
    ...["general", "invoicing", "taxes", "autopay", "late_fees", "mail", "server", "team"].map(
      (section) => `settings.${section}`,
    ),
    ...["invoice", "quote"].map((kind) => `activity.numberKinds.${kind}`),
  ])("%s, which Activity puts together, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // Tax is said by the state a rate is in, by why a customer pays none, and each setting's value by its choice, as the
  // server names them (services/taxes and services/settings).
  it.each(usStates)("usStates.%s, which every page that names a state puts together, has words in English", (code) => {
    expect(typeof words(`usStates.${code}`)).toBe("string");
  });

  it.each([
    ...["state", "local"].map((kind) => `taxes.names.${kind}`),
    ...["exempt", "no_place", "not_registered", "no_tax", "no_rate"].map((none) => `taxes.none.${none}`),
    ...["location", "one_rate"].map((by) => `taxes.said.by.${by}`),
    ...["before_tax", "including_tax"].map((prices) => `taxes.said.prices.${prices}`),
    ...["total", "line"].map((rounding) => `taxes.said.rounding.${rounding}`),
    ...["their_rate", "our_rate"].map((rate) => `taxes.said.consumers.${rate}`),
    ...["paid", "issued"].flatMap((day) => [
      `taxes.said.counts.${day}`,
      `taxes.collected.${day}`,
      `taxes.collectedOn.${day}`,
    ]),
  ])("%s, which tax's words put together, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // What happened to an invoice, on its customer's page, by the action the server names (services/invoices): with its
  // title, and without; and what is said the same either way, only without.
  it.each(["draft_made", "draft_changed", "draft_deleted", "sent", "voided", "scheduled", "unscheduled", "not_sent"])(
    "customers.entries.invoices.%s and invoicesTitled, which a customer's activity puts together, have words in English",
    (action) => {
      expect(typeof words(`customers.entries.invoices.${action}`)).toBe("string");
      expect(typeof words(`customers.entries.invoicesTitled.${action}`)).toBe("string");
    },
  );

  it.each(["sent_again", "viewed", "link_renewed"])(
    "customers.entries.invoices.%s, which a customer's activity puts together, has words in English",
    (action) => {
      expect(typeof words(`customers.entries.invoices.${action}`)).toBe("string");
    },
  );

  // Invoices says the periods by the names the API gives them, an invoice's status by its name, and a draft's line
  // under its title with its title and without.
  it.each([
    ...periods.map((when) => `invoices.periods.${when}`),
    "invoices.statuses.draft",
    "invoices.draftSub",
    "invoices.draftSubUntitled",
  ])("%s, which Invoices puts together, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // Coming up, on Emails, says what will be sent by the kind the API names it (services/invoices).
  it.each(comingKinds)("emails.coming.%s, which Coming up puts together, has words in English", (kind) => {
    expect(typeof words(`emails.coming.${kind}`)).toBe("string");
  });

  // Invoices & quotes says the paper by the choices the server offers (services/settings).
  it.each(["letter", "a4"])(
    "invoicing.papers.%s, which Invoices & quotes puts together, has words in English",
    (paper) => {
      expect(typeof words(`invoicing.papers.${paper}`)).toBe("string");
    },
  );

  it.each([
    "currencyOne",
    "currencyOneNoName",
    "taxFromAddressIs",
    "taxOneRateIs",
    "taxRatesOf",
    "taxWorkedOut",
    "taxOnceFilled",
    "taxOneRateHelp",
  ])("customers.%s, which the customer form's currency or sales tax puts together, has words in English", (key) => {
    expect(typeof words(`customers.${key}`)).toBe("string");
  });

  // Reports puts together each report's name, its periods by the names the API gives them, a period at the end of a
  // line and in a total row, the ages of what is owed, and what a provider kept by the way it came.
  it.each([
    ...reports.map((report) => `reports.names.${report}`),
    ...reportPeriods.flatMap((p) => [`reports.periods.${p}`, `reports.when.${p}`, `reports.wholes.${p}`]),
    ...AGES.flatMap((age) => [`reports.ages.${age}`, `reports.agesShort.${age}`]),
    ...["card", "bank_account"].map((method) => `reports.methods.keptOn.${method}`),
    ...["paid", "issued"].flatMap((day) => [
      ...taxBys.map((by) => `reports.subs.tax.${day}.${by}`),
      ...["tax", "on", "head", "byQuarter", "invoices"].map((name) => `reports.tax.counted.${day}.${name}`),
    ]),
  ])("%s, which Reports puts together, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // How a payment came and the card it was paid with, by the names the server gives them (models and the payment
  // provider's brands), which every page that shows a payment puts together.
  it.each([
    ...["check", "transfer", "cash", "other", "card", "paypal", "bank_account"].map((m) => `payments.methods.${m}`),
    ...["visa", "mastercard", "amex", "discover", "diners", "jcb", "unionpay"].map((b) => `payments.cards.${b}`),
  ])("%s, which a payment's pages put together, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // A word nothing reaches was left behind by the page that said it. One is reached by its key written whole, wherever
  // that is, by a key with parts put in it (`payments.methods.${m}`), whatever the parts, or by a key written whole with
  // more put after it (`${key}NoName`).
  it("are each reached by the source", () => {
    const whole = new Set<string>();
    const built = new Set<string>();
    const endings = new Set<string>();
    for (const { text } of sources) {
      for (const match of text.matchAll(/["'`]([A-Za-z]\w*(?:\.\w+)+)["'`]/g)) {
        whole.add(match[1]!);
      }
      for (const match of text.matchAll(/`((?:[\w.]|\$\{(?:[^{}`]|`[^`]*`|\{[^{}]*\})*\})+)`/g)) {
        const [first, ...rest] = match[1]!.split(/\$\{(?:[^{}`]|`[^`]*`|\{[^{}]*\})*\}/);
        if (first!.includes(".") && rest.length > 0) {
          built.add([first!, ...rest].map((part) => part.replaceAll(".", "\\.")).join("[\\w.-]*"));
        } else if (first === "" && rest.length === 1 && rest[0]) {
          endings.add(rest[0]);
        }
      }
    }
    const shape = new RegExp(`^(?:${[...built].join("|")})$`);
    const reached = (key: string): boolean =>
      whole.has(key) ||
      shape.test(key) ||
      [...endings].some((end) => key.endsWith(end) && whole.has(key.slice(0, -end.length)));
    const leaves = (at: object, before: string): string[] =>
      Object.entries(at).flatMap(([name, said]: [string, unknown]) =>
        typeof said === "object" && said !== null ? leaves(said, `${before}${name}.`) : [`${before}${name}`],
      );
    expect(leaves(en, "").filter((key) => !reached(key))).toEqual([]);
  });
});
