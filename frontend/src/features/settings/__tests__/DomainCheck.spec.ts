// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json } from "@/__tests__/staff";
import type { MailDomain } from "@/features/settings/api";
import DomainCheck from "@/features/settings/components/DomainCheck.vue";

const fetchMock = vi.fn<typeof fetch>();
// The check was made at 6:00 AM, which the row says as today's: the clock is held later that morning.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 9, 30));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

type Change = Partial<Omit<MailDomain, "spf" | "dkim" | "dmarc">> & {
  spf?: Partial<MailDomain["spf"]>;
  dkim?: Partial<MailDomain["dkim"]>;
  dmarc?: Partial<MailDomain["dmarc"]>;
};

// checked is the check of example.com as the drawing has it, which the stand-in answers: SPF passes, DKIM has its key,
// and DMARC asks nothing of receivers (p=none).
function checked(change: Change = {}): MailDomain {
  return {
    state: "checked",
    from: "billing@example.com",
    domain: "example.com",
    server: "mail.example.com",
    checked_at: new Date(2026, 11, 8, 6, 0).toISOString(),
    stand_in: false,
    ...change,
    spf: {
      of: "example.com",
      result: "pass",
      state: "ok",
      why: "",
      term: "ip4:192.0.2.0/24",
      domain: "example.com",
      address: "",
      problem: "",
      ...change.spf,
    },
    dkim: {
      result: "key",
      state: "ok",
      selector: "s1",
      name: "s1._domainkey.example.com",
      problem: "",
      ...change.dkim,
    },
    dmarc: { result: "none", state: "warn", domain: "example.com", problem: "", ...change.dmarc },
  };
}

// nothing is the answer with nothing checked, for the reason given.
const nothing = (state: "no_server" | "no_from"): MailDomain =>
  checked({
    state,
    server: "",
    spf: { of: "", result: "", state: "", term: "", domain: "" },
    dkim: { result: "", state: "", selector: "", name: "" },
    dmarc: { result: "", state: "", domain: "" },
  });

const subject = JSON.stringify(["billing@example.com", "mail.example.com", "starttls", "s1"]);

interface Props {
  from: string;
  subject: string;
  selector: string;
  dirty: boolean;
  was: string;
  error: string;
}

async function open(answer: MailDomain | Response = checked(), props: Partial<Props> = {}) {
  fetchMock.mockResolvedValueOnce(answer instanceof Response ? answer : json(answer));
  wrapper = mount(DomainCheck, {
    props: {
      from: "billing@example.com",
      subject,
      selector: "s1",
      dirty: false,
      was: "s1",
      error: "",
      "onUpdate:selector": (v: string) => void wrapper?.setProps({ selector: v }),
      ...props,
    },
  });
  await flushPromises();
  return wrapper;
}

// lines are the check's lines as they read, each with its dot's tone: "" for the plain dot.
const lines = (w: VueWrapper) =>
  w.findAll("li").map((li) => {
    const tone =
      li
        .get(".bc-dot")
        .classes()
        .find((c) => c !== "bc-dot") ?? "";
    return `${tone} | ${li.text()}`;
  });

// source is the line under the row as it reads: its parts stand apart by the line's gap, not by spaces between them.
const source = (w: VueWrapper) =>
  w
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");

const again = (w: VueWrapper) => w.get("button");

function sent(call: number): { method: string; path: string } {
  const [path, init] = fetchMock.mock.calls[call]!;
  return { method: init!.method!, path: String(path) };
}

// A read that waits until the test answers it.
function held(): { answer: (r: Response) => void; fail: (e: Error) => void } {
  let answer!: (r: Response) => void;
  let fail!: (e: Error) => void;
  fetchMock.mockReturnValueOnce(
    new Promise<Response>((resolve, reject) => {
      answer = resolve;
      fail = reject;
    }),
  );
  return { answer: (r) => answer(r), fail: (e) => fail(e) };
}

describe("Settings › Sending mail › Your domain", () => {
  it("says what the domain allows, as drawn, and when it was checked", async () => {
    const w = await open();
    expect(sent(0)).toEqual({ method: "GET", path: "/api/v1/admin/settings/mail/domain" });
    expect(w.get("h3").text()).toBe("Your domain");
    expect(w.get("h3 + p").text()).toBe("Whether example.com lets this server send as billing@example.com.");
    expect(lines(w)).toEqual([
      "ok | SPF allows mail.example.com",
      "ok | DKIM signs with the key in DNS",
      "warn | DMARC is p=none: mail that fails is delivered anyway",
    ]);
    expect(w.get("ul").classes()).toEqual(["list-unstyled", "mb-2", "d-grid", "gap-1", "small"]);
    expect(w.get("li").classes()).toEqual(["d-flex", "align-items-start", "gap-2", "bc-mail-line"]);
    expect(again(w).text()).toBe("Check again");
    expect(again(w).classes()).toEqual(
      expect.arrayContaining(["btn", "btn-outline-secondary", "btn-sm", "d-inline-flex"]),
    );
    expect(again(w).find(".bi-arrow-clockwise").exists()).toBe(true);
    expect(w.get<HTMLInputElement>("input").element.value).toBe("s1");
    expect(w.get("input").attributes("aria-label")).toBe("The DKIM selector, the name before ._domainkey in DNS");
    expect(source(w)).toBe("Checked today, 6:00 AM");
  });

  it("names the domain SPF is of when bounces go to another", async () => {
    const w = await open(checked({ spf: { of: "bounces.example.org", result: "none", state: "warn", domain: "" } }));
    expect(lines(w)[0]).toBe(
      "warn | SPF of bounces.example.org has no record: nothing says mail.example.com may send for bounces.example.org",
    );
  });

  it("says when the stand-in answered rather than DNS", async () => {
    const w = await open(checked({ stand_in: true }));
    expect(source(w)).toBe("Checked today, 6:00 AM · a stand-in answered, not DNS");
  });

  it.each([
    ["no_server" as const, "Checked once a server is set"],
    ["no_from" as const, "Checked once there is an address to send from"],
  ])("checks nothing with %s, and says what it waits for", async (state, words) => {
    const w = await open(nothing(state), state === "no_from" ? { from: "" } : {});
    expect(w.get(".text-body-secondary").text()).toBe(words);
    expect(w.find("ul").exists()).toBe(false);
    expect(w.find("button").exists()).toBe(false);
    expect(w.find(".src").exists()).toBe(false);
    expect(w.get("h3 + p").text()).toBe(
      state === "no_from"
        ? "Whether your domain lets this server send as the address mail is from."
        : "Whether example.com lets this server send as billing@example.com.",
    );
  });

  it.each<[string, Change, string]>([
    [
      "a fail",
      { spf: { result: "fail", state: "danger", term: "-all" } },
      "danger | SPF does not allow mail.example.com: mail it sends may be refused",
    ],
    [
      "a softfail",
      { spf: { result: "softfail", state: "warn", term: "~all" } },
      "warn | SPF doubts mail.example.com: mail it sends may go to spam",
    ],
    [
      "a neutral",
      { spf: { result: "neutral", state: "warn", term: "" } },
      "warn | SPF neither allows nor refuses mail.example.com: mail it sends gets no help from it",
    ],
    [
      "no record",
      { spf: { result: "none", state: "warn", term: "" } },
      "warn | SPF has no record: nothing says mail.example.com may send for example.com",
    ],
    [
      "too many lookups",
      { spf: { result: "too_many_lookups", state: "danger", term: "include:d11.example.com" } },
      "danger | SPF is broken: it takes more than 10 DNS lookups, past what receivers follow",
    ],
    [
      "too many names not there",
      { spf: { result: "too_many_void", state: "danger", term: "a:gone.example.com" } },
      "danger | SPF is broken: it looks up more than 2 names that are not there, past what receivers allow",
    ],
    [
      "two records",
      { spf: { result: "two_records", state: "danger", term: "", domain: "_spf.example.net" } },
      "danger | SPF is broken: _spf.example.net has more than one record, and receivers take none",
    ],
    [
      "a term it cannot read",
      { spf: { result: "broken", state: "danger", why: "syntax", term: "ip4:192.0.2.300" } },
      "danger | SPF is broken: example.com’s record has ip4:192.0.2.300, which receivers cannot read",
    ],
    [
      "an include of no record",
      {
        spf: {
          result: "broken",
          state: "danger",
          why: "no_record",
          term: "include:gone.example.net",
          domain: "gone.example.net",
        },
      },
      "danger | SPF is broken: it leads to gone.example.net, which has no record",
    ],
    [
      "a macro",
      { spf: { result: "cannot_tell", state: "", why: "macros", term: "include:%{d}._spf.example.net" } },
      " | SPF cannot be checked here: include:%{d}._spf.example.net is filled in for each email",
    ],
    [
      "an exists",
      { spf: { result: "cannot_tell", state: "", why: "exists", term: "exists:%{i}.spf.example.com" } },
      " | SPF cannot be checked here: exists:%{i}.spf.example.com asks DNS about each email",
    ],
    [
      "a ptr",
      { spf: { result: "cannot_tell", state: "", why: "ptr", term: "ptr" } },
      " | SPF cannot be checked here: ptr goes by the reverse DNS of whoever sends",
    ],
    [
      "a relay",
      { server: "localhost", spf: { result: "cannot_tell", state: "", why: "relay", term: "", domain: "" } },
      " | SPF cannot be checked: localhost is a relay, whose address on the internet is not known here",
    ],
    [
      "a server with no address",
      { spf: { result: "cannot_tell", state: "", why: "no_address", term: "", domain: "" } },
      " | SPF cannot be checked: mail.example.com has no address in DNS",
    ],
    [
      "a provider's server",
      { server: "smtp.example.net", spf: { result: "cannot_tell", state: "", why: "provider", term: "-all" } },
      " | SPF does not list smtp.example.net, but a provider’s mail may leave from other addresses: check that the record includes what your provider asks for",
    ],
    [
      "one address of a provider's server",
      {
        server: "smtp.example.net",
        spf: { result: "cannot_tell", state: "", why: "provider", term: "~all", address: "2001:db8::10" },
      },
      " | SPF does not list smtp.example.net at 2001:db8::10, but a provider’s mail may leave from other addresses: check that the record includes what your provider asks for",
    ],
    [
      "no answer",
      { spf: { result: "unanswered", state: "", term: "", problem: "lookup example.com: i/o timeout" } },
      " | SPF could not be looked up: lookup example.com: i/o timeout",
    ],
    [
      "one address of two failing",
      { spf: { result: "fail", state: "danger", term: "-all", address: "2001:db8::10" } },
      "danger | SPF does not allow mail.example.com at 2001:db8::10: mail it sends may be refused",
    ],
  ])("says what SPF says of %s", async (_, change, line) => {
    const w = await open(checked(change));
    expect(lines(w)[0]).toBe(line);
  });

  it.each<[string, Change, string]>([
    [
      "no key",
      { dkim: { result: "no_key", state: "danger" } },
      "danger | DKIM has no key at s1._domainkey.example.com: mail signed with it fails",
    ],
    [
      "a key revoked",
      { dkim: { result: "revoked", state: "danger" } },
      "danger | DKIM key at s1._domainkey.example.com is revoked: mail signed with it fails",
    ],
    [
      "a key it cannot read",
      { dkim: { result: "broken", state: "danger" } },
      "danger | DKIM key at s1._domainkey.example.com cannot be read: mail signed with it fails",
    ],
    [
      "no selector",
      { dkim: { result: "no_selector", state: "", selector: "", name: "" } },
      " | DKIM needs the selector your mail server signs with: set it below",
    ],
    [
      "no answer",
      { dkim: { result: "unanswered", state: "", problem: "lookup s1._domainkey.example.com: server misbehaving" } },
      " | DKIM could not be looked up: lookup s1._domainkey.example.com: server misbehaving",
    ],
  ])("says what DKIM says of %s", async (_, change, line) => {
    const w = await open(checked(change));
    expect(lines(w)[1]).toBe(line);
  });

  it.each<[string, Change, string]>([
    [
      "quarantine",
      { dmarc: { result: "quarantine", state: "ok" } },
      "ok | DMARC is p=quarantine: mail that fails goes to spam",
    ],
    ["reject", { dmarc: { result: "reject", state: "ok" } }, "ok | DMARC is p=reject: mail that fails is refused"],
    [
      "no record",
      { dmarc: { result: "no_record", state: "warn" } },
      "warn | DMARC has no record: receivers decide for themselves what to do with mail that fails",
    ],
    [
      "two records",
      { dmarc: { result: "two_records", state: "warn" } },
      "warn | DMARC has more than one record, so receivers ignore it",
    ],
    [
      "a record it cannot read",
      { dmarc: { result: "broken", state: "warn" } },
      "warn | DMARC cannot be read, so receivers ignore it",
    ],
    [
      "no answer",
      { dmarc: { result: "unanswered", state: "", problem: "lookup _dmarc.example.com: i/o timeout" } },
      " | DMARC could not be looked up: lookup _dmarc.example.com: i/o timeout",
    ],
    [
      "the organization's record",
      { domain: "mail.example.com", dmarc: { result: "reject", state: "ok", domain: "example.com" } },
      "ok | DMARC is p=reject: mail that fails is refused (example.com’s record)",
    ],
  ])("says what DMARC says of %s", async (_, change, line) => {
    const w = await open(checked(change));
    expect(lines(w)[2]).toBe(line);
  });

  it("checks again when asked, and says so while it does", async () => {
    const w = await open(checked({ dmarc: { result: "none", state: "warn" } }));
    const check = held();
    await again(w).trigger("click");
    expect(sent(1)).toEqual({ method: "POST", path: "/api/v1/admin/settings/mail/domain/checks" });
    expect(again(w).element.disabled).toBe(true);
    expect(again(w).find(".spinner-border").exists()).toBe(true);
    // A second press while it checks asks nothing more.
    await again(w).trigger("click");
    expect(fetchMock).toHaveBeenCalledTimes(2);

    check.answer(
      json(
        checked({ checked_at: new Date(2026, 11, 8, 9, 30).toISOString(), dmarc: { result: "reject", state: "ok" } }),
      ),
    );
    await flushPromises();
    expect(lines(w)[2]).toBe("ok | DMARC is p=reject: mail that fails is refused");
    expect(source(w)).toBe("Checked today, 9:30 AM");
    expect(again(w).element.disabled).toBe(false);
  });

  it("says why a check could not be made, and keeps what it had", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(json({ error: "Your role cannot do that.", code: "forbidden" }, 403));
    await again(w).trigger("click");
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Your role cannot do that.");
    expect(lines(w)[0]).toBe("ok | SPF allows mail.example.com");

    fetchMock.mockResolvedValueOnce(json(checked()));
    await again(w).trigger("click");
    await flushPromises();
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("says why the check could not be read", async () => {
    const w = await open(json({ error: "Something went wrong on our side.", code: "internal" }, 500));
    expect(w.get(".text-body-secondary").text()).toBe("Something went wrong on our side.");
    expect(w.find("ul").exists()).toBe(false);
  });

  it("reads the check again once what it checks is saved, and only its last answer counts", async () => {
    const w = await open();
    const first = held();
    await w.setProps({ subject: JSON.stringify(["billing@example.com", "smtp.example.net", "starttls", "s1"]) });
    expect(w.get(".text-body-secondary").text()).toBe("Checking…");
    expect(w.find(".src").exists()).toBe(false);
    const second = held();
    await w.setProps({ subject: JSON.stringify(["billing@example.com", "smtp.example.net", "tls", "s1"]) });
    expect(sent(2)).toEqual({ method: "GET", path: "/api/v1/admin/settings/mail/domain" });

    second.answer(json(checked({ server: "smtp.example.net" })));
    await flushPromises();
    // The answer to the read asked first comes last, and is put aside, as is its failure.
    first.answer(json(checked({ server: "mail.example.com" })));
    await flushPromises();
    expect(lines(w)[0]).toBe("ok | SPF allows smtp.example.net");

    const third = held();
    const fourth = held();
    await w.setProps({ subject: JSON.stringify(["billing@example.com", "smtp.example.net", "tls", "s2"]) });
    await w.setProps({ subject: JSON.stringify(["billing@example.com", "smtp.example.net", "tls", "s3"]) });
    fourth.answer(json(checked({ dkim: { selector: "s3", name: "s3._domainkey.example.com" } })));
    await flushPromises();
    third.fail(new TypeError("Failed to fetch"));
    await flushPromises();
    expect(w.find('[role="alert"]').exists()).toBe(false);
    expect(lines(w)[1]).toBe("ok | DKIM signs with the key in DNS");
  });

  it("waits for a selector changed to be saved before checking it, as any row says", async () => {
    const w = await open(checked({ dkim: { result: "no_selector", state: "", selector: "", name: "" } }), {
      selector: "",
      was: "none",
    });
    await w.get("input").setValue("s1");
    expect(w.emitted("update:selector")).toEqual([["s1"]]);
    await w.setProps({ dirty: true });
    expect(source(w)).toBe("Not saved yet · was none");
    expect(again(w).element.disabled).toBe(true);
    await again(w).trigger("click");
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await w.setProps({ error: "The DKIM selector must be the name before ._domainkey in DNS." });
    expect(w.get("input").classes()).toContain("is-invalid");
    expect(w.get(".input-group").classes()).toContain("has-validation");
    expect(w.get(".invalid-feedback").text()).toBe("The DKIM selector must be the name before ._domainkey in DNS.");
  });

  it("asks nothing more of a read once the page is left", async () => {
    let aborted = false;
    fetchMock.mockImplementationOnce(
      (_, init) =>
        new Promise<Response>((_resolve, reject) => {
          init!.signal!.addEventListener("abort", () => {
            aborted = true;
            reject(new DOMException("The operation was aborted.", "AbortError"));
          });
        }),
    );
    const w = mount(DomainCheck, {
      props: { from: "billing@example.com", subject, selector: "s1", dirty: false, was: "s1", error: "" },
    });
    expect(w.get(".text-body-secondary").text()).toBe("Checking…");
    w.unmount();
    await flushPromises();
    expect(aborted).toBe(true);
  });
});
