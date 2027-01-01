// SPDX-License-Identifier: Apache-2.0
// The calls the settings pages make, with what they answer (api/v1/admin/settings).

import { call, upload } from "@/api/http";
import type { SentPaying } from "@/features/invoices/api";
import type { PictureFor } from "@/utils/rasterize";

// What a setting is, as the API names its type. A duration is written as text, such as "10m".
export type Kind = "text" | "integer" | "number" | "boolean" | "duration";

// A setting's value, as the API sends it and takes it back.
export type Value = string | number | boolean;

// Setting is one setting (settingResponse).
export interface Setting {
  name: string;
  kind: Kind;
  // Null for a secret, which is never sent.
  value: Value | null;
  default: Value | null;
  // A secret is sealed on the server, such as the mail server's password; set is whether it holds one.
  secret: boolean;
  set: boolean;
  // Changed only with the password typed in the last fifteen minutes.
  recent: boolean;
  // What a setting that takes one of a fixed few may be; null for any other.
  choices: string[] | null;
  // Changed but never emptied: typed in at first start, it has no default to go back to.
  required: boolean;
  // The variable in the server's environment that decides it, or "".
  pinned: string;
  // Who changed it from its default, and when; null while it is at its default, or pinned.
  changed: { at: string; by: string } | null;
}

// Section is one section's settings, in the order the server declares them.
export interface Section {
  name: string;
  settings: Setting[];
}

// How a part of BillCycle stands: running, needing a look, or failing. A section that reports on something has a dot
// beside it in the side nav saying so.
export type Health = "ok" | "warn" | "danger";

// Settings are every section, in the order admin shows them (settingsResponse), and how the connected ones stand.
export interface Settings {
  sections: Section[];
  health: Record<string, Health>;
  // When debug logging goes back to the default level on its own; null when the level is not debug, or debug lasts
  // until it is changed.
  debug_ends_at: string | null;
  in_use: InUse;
  stripe: StripeInfo;
  paypal: PayPalInfo;
  // Whether payments are taken online now: without a provider, autopay charges nobody.
  online: boolean;
  // How an invoice sent now in the business's currency says it can be paid online, which Invoices & quotes shows as How
  // to pay; null while it could not be.
  paying: SentPaying | null;
  // The saved cards that stop working in the next two months, the soonest first, which Autopay & retries lists.
  expiring: ExpiringCard[];
  // The last time staff turned a customer's autopay on with a support code, which Autopay & retries says under its
  // switch; null before the first.
  last_code: LastCode | null;
  // How many customers autopay charges on each day now, which Autopay & retries says under When to charge; null after a
  // save that could not count them.
  charge_days: ChargeDays | null;
  // How many customers' autopay charges a bank account now, which Autopay & retries says under the switch that lets
  // it, as it says of PayPal accounts (PayPalInfo.autopay); null after a save that could not count them.
  bank_autopay: number | null;
  // The late fees added this year, and the invoice Late fees works its rule out on.
  late_fee_figures: LateFeeFigures;
  // Where the pictures Branding names are served.
  pictures: Pictures;
}

// Pictures are where the pictures Settings › Branding names are served, by setting (picturesResponse): "" for
// BillCycle's, or none.
export interface Pictures {
  logo: string;
  logo_dark: string;
  icon: string;
}

// UploadedFile is a picture uploaded for Settings › Branding and checked (fileResponse): it is kept once the setting
// that names it is saved, and a day later deleted if none is. bytes is its size as the server keeps it, a PNG drawn
// again, and width and height its size in pixels.
export interface UploadedFile {
  id: number;
  purpose: PictureFor;
  name: string;
  content_type: string;
  bytes: number;
  width: number;
  height: number;
}

// LateFeeFigures are what Settings › Late fees says of the fees added (lateFeeFiguresResponse): how many this year,
// and what they come to in each currency, the business's first, in its minor units; and the invoice it works the rule
// out on, null when there is none.
export interface LateFeeFigures {
  count: number;
  totals: { currency: string; total: number }[];
  example: LateFeeExample | null;
}

// LateFeeExample is the invoice Settings › Late fees works its rule out on (lateFeeExampleResponse): base is what a fee
// is a percent of, in minor units of its currency, and due_on the day it was due. fee is the latest fee standing on it,
// with the day it was added and the percent and smallest fee it was worked out by; null for an invoice no fee was added
// to, of which the page says what one would be.
export interface LateFeeExample {
  number: string;
  customer: { slug: string; name: string };
  currency: string;
  due_on: string;
  base: number;
  fee: { added_on: string; percent: number; smallest: number } | null;
}

// ChargeDays is how many customers on the lists autopay charges on the issue date now, and how many on the due date
// (chargeDaysResponse): the day each chose, or the one an Admin fixes for everyone. A customer whose autopay is paused
// is charged on neither until it has another method.
export interface ChargeDays {
  issued: number;
  due: number;
}

// LastCode is a customer's autopay turned on with a support code (lastCodeResponse): who took the code, for which
// customer, and when.
export interface LastCode {
  by: string;
  customer: { slug: string; name: string };
  at: string;
}

// PortalFacts is what Settings › Customer portal says beside its settings, read from what customers have done
// (portalFactsResponse): the customers on the lists by how far into the portal their people have come, each counted
// once, the archived in none; and the subscription a customer cancelled last, null before the first.
export interface PortalFacts {
  customers: { signed_in: number; invited: number; never: number };
  last_cancelled: LastCancelled | null;
  // When every link was last revoked, and by whom; null before the first.
  last_revoked: Revoked | null;
}

// Revoked is every link sent to customers revoked at once (revokedResponse): when, by whom, and how many stopped, the
// links to invoices, quotes and receipts, and the sign-in links not yet used.
export interface Revoked {
  at: string;
  by: string;
  links: number;
  sign_in_links: number;
}

// LastCancelled is a subscription its customer cancelled (lastCancelledResponse): which, whose, when, and the last day it
// runs to, or ran to once it has ended.
export interface LastCancelled {
  id: number;
  name: string;
  customer: { slug: string; name: string };
  at: string;
  ends_on: string;
  ended: boolean;
}

// ExpiringCard is a saved card that stops working soon, and whose it is (expiringResponse): its brand in the payment
// provider's word ("visa"), and ends_on the last day it works, the end of the month printed on it.
export interface ExpiringCard {
  id: number;
  customer: { slug: string; name: string };
  brand: string;
  last4: string;
  exp_month: number;
  exp_year: number;
  ends_on: string;
}

// StripeInfo is what Settings › Payments shows for pasting into Stripe (stripeResponse): where Stripe sends its payment
// events, and the events it must send there.
export interface StripeInfo {
  webhook_url: string;
  events: string[];
  // When Stripe's last event came, which says its events reach BillCycle; null before the first.
  last_event_at: string | null;
  // How Apple Pay and Google Pay stand; null until Stripe has been asked, and where there is nothing to ask it: no keys
  // in force, or an address that is not on the internet over HTTPS.
  wallets: Wallets | null;
}

// Wallets is how Apple Pay and Google Pay stand at the address customers pay at (walletsResponse): the address as Stripe
// has it, and what stands in the way of either, in words, "" when nothing does.
export interface Wallets {
  domain: string;
  problem: string;
}

// StripeCheck is what Stripe answered when keys were tried (stripeCheckResponse): the account they belong to, its ID
// and name "" for a restricted key, which may not read it, and what stands in the way of its payment events, in words;
// and how Apple Pay and Google Pay stand, looked at again with the keys in force, null for keys that are not saved.
export interface StripeCheck {
  account: { id: string; name: string; live: boolean };
  problems: string[];
  wallets: Wallets | null;
}

// PayPalInfo is what Settings › Payments shows for adding to the app in PayPal (paypalResponse): where PayPal sends its
// payment events, the events the app's webhook must send there, and when the last came, as Stripe's; and how many
// payments came through PayPal this year, which the page says once PayPal is connected, null when it could not be read
// after a save. Autopay & retries says of PayPal accounts whether payments are taken through PayPal now (ready), whether
// a customer billed in the business's currency can save one now, for autopay to charge (saving), which BillCycle's words
// for the agreement name while they can, and how many customers' autopay charges one now (autopay), null when it could
// not be read after a save.
export interface PayPalInfo {
  webhook_url: string;
  events: string[];
  last_event_at: string | null;
  payments: number | null;
  ready: boolean;
  saving: boolean;
  autopay: number | null;
}

// PayPalCheck is what PayPal answered when an app's keys were tried (paypalCheckResponse): the business's account, its
// name and address "" where PayPal doesn't say them, whether the keys are live, and whether PayPal lets the business save
// its customers' accounts; the ID PayPal gave the app's webhook at this server, "" for none; and what stands in the way of
// its payment events, in words.
export interface PayPalCheck {
  account: { name: string; email: string; live: boolean; vault: boolean };
  webhook_id: string;
  problems: string[];
}

// InUse is how many customers on the lists are billed in each currency and written to in each language, by its code,
// and are on each payment terms, by the days given to pay as text ("30"): General and Invoices & quotes say so under
// each, so that whoever changes them knows who they reach. A code or terms no customer has is not there.
export interface InUse {
  currencies: Record<string, number>;
  languages: Record<string, number>;
  terms: Record<string, number>;
}

// Saved is what a save changed, by the settings' own names, the secrets removed because the server they were typed for
// changed, and every setting as it now stands (savedResponse). How the sections stand, who each setting reaches, the
// cards that expire, the late fees' figures and where Branding's pictures are served are null when they could not be
// read after the save, which stands all the same: the page keeps those it had.
export interface Saved {
  changed: string[];
  cleared: string[];
  // The directory's servers that answered a save of Staff sign-in that tried them first.
  answered?: string[];
  settings: Omit<Settings, "health" | "in_use" | "expiring" | "late_fee_figures" | "pictures"> & {
    health: Settings["health"] | null;
    in_use: InUse | null;
    expiring: ExpiringCard[] | null;
    late_fee_figures: LateFeeFigures | null;
    pictures: Pictures | null;
  };
}

// The sections a page saves, by the names the API gives them.
export type SectionName =
  | "general"
  | "branding"
  | "invoicing"
  | "taxes"
  | "payments"
  | "stripe"
  | "paypal"
  | "autopay"
  | "late_fees"
  | "portal"
  | "mail"
  | "signin"
  | "server";

// What a page sends of a section: a setting's new value, or, for a secret, null to keep it and "" to remove it.
export type Changes = Record<string, Value | null>;

// Count is a count documents are numbered by, as it stands (countResponse, api/v1/admin/counters).
export interface Count {
  // The kind of document it numbers: invoice.
  kind: string;
  // The year it is in, in the business's time, which the next number is written with.
  year: number;
  // The place in the count the next document takes, which the page writes in the form the settings give.
  next: number;
  // How many numbers it has given this year, and how many a raise passed over.
  issued: number;
  skipped: number;
  // When it was last raised this year, and by whom: null and "" when it was not.
  raised_at: string | null;
  raised_by: string;
}

// MailTest is what came of a test of Sending mail (mailTestResponse): sent or not, an answer.
export interface MailTest {
  sent: boolean;
  // The server and port it went through; "" when it was written to the server's log (log).
  server: string;
  log: boolean;
  // What the server answered when it took it.
  reply: string;
  // Why it was not sent, and the setting to look at for it: "to" is the address it went to, "" none in particular.
  problem: string;
  setting: string;
  took_ms: number;
}

// ServerReport is how the server stands, for Settings › Server (serverResponse, api/v1/admin/server).
export interface ServerReport {
  // BillCycle's version, and when this server started.
  version: string;
  started_at: string;
  // When each part was asked.
  checked_at: string;
  database: {
    state: Health;
    // postgres, mysql, mariadb or sqlite, and its version number; both "" when it did not answer.
    engine: string;
    version: string;
    // Its host, or the name of SQLite's file.
    where: string;
    took_ms: number;
    // The tables, and columns as table.column, this version needs and does not find.
    missing: string[];
    // Why it did not answer; "" when it did.
    problem: string;
  };
  mail: {
    state: Health;
    // Held for want of a mail server, or an address to send from.
    held: boolean;
    // The trouble the mail worker is in, in the server's words; null and "" for none.
    failing_since: string | null;
    problem: string;
    // The last email a mail server took.
    last_sent_at: string | null;
    last_subject: string;
    // The emails waiting in the outbox.
    queued: number;
  };
  // How each payment provider's events stand, the card provider's first, for a row of Health each; [] when the
  // server takes no payments online.
  events: ServerEvents[];
  // The payment events that ran out of tries and wait for staff, every provider's, for the payment events worker's row.
  failed_events: number;
  workers: ServerWorker[];
  environment: {
    addr: string;
    public_url: string;
    // Admin's own listener and address, both "" while admin is beside the site.
    admin_addr: string;
    admin_url: string;
    // How the server runs, and whether it was built to, as a release is, rather than told to by APP_ENV.
    app_env: string;
    app_env_built_in: boolean;
    log_format: string;
    // sqlite, mysql or postgres, and where it is, without the user or the password.
    database_driver: string;
    database: string;
    // Whether SECRET_KEY is set; it is never shown.
    secret_key_set: boolean;
    trusted_proxies: string[];
    mail_sender: string;
    // stripe, or dev for the development stand-in for Stripe.
    billing_provider: string;
  };
  // How the directory that staff sign in with does, for its row of Health; null while it is off.
  directory: ServerDirectory | null;
  // The side nav's dots as of this report, as the settings answer has them.
  health: Record<string, Health>;
}

// ServerDirectory is how the directory does, asked as a sign-in asks it: its servers in turn, until one answers, takes
// the bind account and has the base DN (directoryResponse).
export interface ServerDirectory {
  // ok while the first server answers, warn while a backup answers in its place, danger while none does.
  state: Health;
  // The server that answered, as the settings give it, and how long it took; "" and 0 when none did.
  server: string;
  took_ms: number;
  // The steps that failed, one for each server that did not answer, in the order asked.
  failed: ServerDirectoryStep[];
  // Why the saved settings cannot be used at all; "" while they can.
  unusable: string;
  // When it was asked, and when it is asked again at the soonest.
  asked_at: string;
  next_at: string;
}

// ServerDirectoryStep is a step that failed: reach, bind or base, at a server, and why (directoryStepResponse).
export interface ServerDirectoryStep {
  name: "reach" | "bind" | "base";
  server: string;
  why: "not_answering" | "not_trusted" | "not_encrypted" | "refused" | "otherwise";
  detail: string;
}

// ServerEvents is how one payment provider's events stand, for its row of Health (eventsResponse).
export interface ServerEvents {
  state: Health;
  // stripe, or dev for the development stand-in.
  provider: string;
  // When its last event came; null before the first.
  last_at: string | null;
  // Its events that ran out of tries, waiting for staff.
  failed: number;
  // The trouble the hourly catch-up on it is in, asking the provider for its events; null and "" for none.
  catch_up_failing_since: string | null;
  catch_up_problem: string;
}

// ServerWorker is how one worker last fared. Its name is reminders, mail, payment_events, sending or cleanup.
export interface ServerWorker {
  name: string;
  every_seconds: number;
  // The time of day one that runs once a day does, where the business is ("06:00"); null for the others.
  runs_at: string | null;
  state: Health;
  last_run_at: string | null;
  failing_since: string | null;
  problem: string;
  // It has not run for far longer than it should.
  late: boolean;
  // How many things its last run did, for a worker that counts them: the invoices reminded, or the payment events tried.
  // Zero for the others.
  count: number;
  // The day autopay next tries a charge ("2026-12-14"), for its row; null when none is to come, and for the others.
  next_on: string | null;
}

export function getSettings(signal?: AbortSignal): Promise<Settings> {
  return call<Settings>("GET", "/admin/settings", undefined, signal);
}

// saveSection saves the settings given, by their own names; a setting left out stays as it is. A section's address is
// its name with hyphens, as an address is written: late_fees is saved at /admin/settings/late-fees.
export function saveSection(section: SectionName, values: Changes): Promise<Saved> {
  return call<Saved>("PATCH", `/admin/settings/${section.replaceAll("_", "-")}`, values);
}

// checkStripe tries Stripe's keys without saving them: those given, over those saved, which are its section's changes as
// a save would send them. A key Stripe refuses is refused under the setting it names.
export function checkStripe(settings: Changes): Promise<StripeCheck> {
  return call<StripeCheck>("POST", "/admin/settings/stripe/checks", settings);
}

// checkPayPal tries PayPal's keys without saving them: those given, over those saved, as checkStripe does Stripe's. Keys
// PayPal refuses are refused under the secret.
export function checkPayPal(settings: Changes): Promise<PayPalCheck> {
  return call<PayPalCheck>("POST", "/admin/settings/paypal/checks", settings);
}

// uploadBrandingFile uploads a picture for Settings › Branding, as a PNG (utils/rasterize draws an SVG as one first). It
// is kept once the setting that names it is saved: until then it is shown from the page's own copy. A file the server
// refuses (too large, too small, not a PNG, an icon not square) is refused under the field file.
export function uploadBrandingFile(purpose: PictureFor, file: Blob, name: string): Promise<UploadedFile> {
  return upload<UploadedFile>("/admin/settings/branding/files", file, name, { purpose });
}

// getPortalFacts reads what Settings › Customer portal says beside its settings.
export function getPortalFacts(signal?: AbortSignal): Promise<PortalFacts> {
  return call<PortalFacts>("GET", "/admin/settings/portal/facts", undefined, signal);
}

// revokeEveryLink stops at once every link sent to customers that opens something without signing in, for the reason
// given, which Activity keeps. It asks for the password typed lately (403 recent_sign_in_required), and a reason left
// out is refused under the field reason.
export function revokeEveryLink(reason: string): Promise<Revoked> {
  return call<Revoked>("POST", "/admin/settings/portal/revocations", { reason });
}

// getCounters reads where each count stands now, in the order Invoices & quotes shows them.
export function getCounters(signal?: AbortSignal): Promise<{ items: Count[] }> {
  return call<{ items: Count[] }>("GET", "/admin/counters", undefined, signal);
}

// raiseCounter moves a count up to next, the place the next document takes. A number at or below where the count stands
// is refused, under the field next.
export function raiseCounter(kind: string, next: number): Promise<Count> {
  return call<Count>("PUT", `/admin/counters/${encodeURIComponent(kind)}`, { next });
}

// getServer asks each part of the server how it stands.
export function getServer(): Promise<ServerReport> {
  return call<ServerReport>("GET", "/admin/server");
}

// testMail sends a test through Sending mail as typed, before it is saved: settings are the section's changes, as a save
// would send them.
export function testMail(to: string, settings: Changes): Promise<MailTest> {
  return call<MailTest>("POST", "/admin/settings/mail/tests", { to, settings });
}

// BouncesTest is what came of a try at the mailbox bounced email is read from (bouncesTestResponse): signed in or not,
// an answer.
export interface BouncesTest {
  signed_in: boolean;
  // The server and port that was tried, and the folder opened there, with how many messages it holds.
  server: string;
  folder: string;
  messages: number;
  // Why it could not be read, and the setting to look at for it, "" for none in particular.
  problem: string;
  setting: string;
  took_ms: number;
}

// testBounces signs in to the mailbox as typed, before it is saved, and opens its folder, which it changes nothing in:
// settings are the mailbox's changes, as a save would send them.
export function testBounces(settings: Changes): Promise<BouncesTest> {
  return call<BouncesTest>("POST", "/admin/settings/mail/bounces/tests", { settings });
}

// How a part of the domain check is drawn: as it should be, worth a look, wrong, or "" for neither, when it could not
// be told.
export type DomainState = "ok" | "warn" | "danger" | "";

// MailDomain is the check of the domain email is from (mailDomainResponse): whether it lets the mail server send for
// it, as the servers that receive the email check it, with SPF, DKIM and DMARC. state is "checked", or why nothing was:
// "no_server" with no mail server, "no_from" with no address to send from, when the parts' results are "". stand_in is
// that the development stand-in answered rather than DNS, as it does under MAIL_SENDER=log. A part that DNS did not
// answer for is "unanswered", with what DNS said (problem).
export interface MailDomain {
  state: "checked" | "no_server" | "no_from";
  from: string;
  domain: string;
  server: string;
  checked_at: string;
  stand_in: boolean;
  // What the SPF record says of the server, of the domain it is told email comes from (of), which is another than the
  // from address's when bounces go elsewhere: why it is broken or cannot tell, the term that decided it, in the record
  // of the domain named, and the server's address it is for when its addresses came to different results.
  spf: {
    of: string;
    result:
      | ""
      | "pass"
      | "fail"
      | "softfail"
      | "neutral"
      | "none"
      | "too_many_lookups"
      | "too_many_void"
      | "two_records"
      | "broken"
      | "cannot_tell"
      | "unanswered";
    state: DomainState;
    why: "" | "syntax" | "no_record" | "macros" | "exists" | "ptr" | "relay" | "no_address" | "provider";
    term: string;
    domain: string;
    address: string;
    problem: string;
  };
  // Whether DNS holds DKIM's key under the selector, at name ("s1._domainkey.example.com").
  dkim: {
    result: "" | "key" | "no_key" | "revoked" | "broken" | "no_selector" | "unanswered";
    state: DomainState;
    selector: string;
    name: string;
    problem: string;
  };
  // The policy the DMARC record asks for, and the domain whose record it is: the from address's, or its organization's.
  dmarc: {
    result: "" | "reject" | "quarantine" | "none" | "no_record" | "two_records" | "broken" | "unanswered";
    state: DomainState;
    domain: string;
    problem: string;
  };
}

// getMailDomain reads the domain check as it last came out, or, when what it checks has been saved since, waits for one
// of what is saved now.
export function getMailDomain(signal?: AbortSignal): Promise<MailDomain> {
  return call<MailDomain>("GET", "/admin/settings/mail/domain", undefined, signal);
}

// checkMailDomain checks the domain again, as saved, and answers how it came out.
export function checkMailDomain(): Promise<MailDomain> {
  return call<MailDomain>("POST", "/admin/settings/mail/domain/checks");
}

// A step of Test with my account (Settings › Staff sign-in): each server's (reach, bind, base), then the person's
// (person, password, groups), with how it went, why it failed, as the server names the reasons, and what the directory
// said.
export interface DirectoryStep {
  name: "reach" | "bind" | "base" | "person" | "password" | "groups";
  server: string;
  state: "not_reached" | "passed" | "failed";
  why:
    | ""
    | "not_answering"
    | "not_trusted"
    | "not_encrypted"
    | "refused"
    | "kept_out"
    | "nobody"
    | "several"
    | "no_group"
    | "otherwise";
  detail: string;
  took_ms: number;
}

// DirectoryTest is how far a Test came: the step a sign-in would not get past, or null; the servers that answered all
// they were asked; and who was found, with the role their groups give ("" for none) and the DN of the group that gave
// it. local_has_username is that a local account has the username found, so that they could not sign in with the
// directory, and you_are_local that whoever tested signs in with a local account, which stays as it is.
export interface DirectoryTest {
  steps: DirectoryStep[];
  stopped: DirectoryStep | null;
  answered: string[];
  took_ms: number;
  person: { username: string; name: string; email: string; role: string; group: string } | null;
  local_has_username: boolean;
  you_are_local: boolean;
}

// testDirectory signs in to the directory as the person testing, with Staff sign-in as typed: settings are the
// section's, unsaved, a bind password kept as saved sent as null. Nothing is saved, and whatever the directory said is
// an answer, not an error.
export function testDirectory(username: string, password: string, settings: Changes): Promise<DirectoryTest> {
  return call<DirectoryTest>("POST", "/admin/settings/signin/directory-tests", { username, password, settings });
}

// SignInFacts are what Settings › Staff sign-in says beside its settings: the certificates saved, by whom each is for and
// when it expires, the names of those who signed in with each group's role, by the group's DN, and how many of the
// staff who can sign in have set two-step sign-in up, of how many.
export interface SignInFacts {
  certificates: { subject: string; expires_at: string }[];
  signed_in: Record<string, string[]>;
  two_step: { set_up: number; of: number };
}

export function getSignInFacts(signal?: AbortSignal): Promise<SignInFacts> {
  return call<SignInFacts>("GET", "/admin/settings/signin/facts", undefined, signal);
}
