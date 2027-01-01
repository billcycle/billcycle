// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError, apiURL, call, errorMessage, isRefusal, onUnauthorized, refusal, upload } from "@/api/http";
import { en } from "@/content/locales/en";

const fetchMock = vi.fn<typeof fetch>();
const json = (body: unknown, status = 200): Response => new Response(JSON.stringify(body), { status });

beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("apiURL", () => {
  it("is the address under /api/v1 of what the browser opens itself, with its query", () => {
    expect(apiURL("/links/4-Hq2Lk7/pdf?download=1")).toBe("/api/v1/links/4-Hq2Lk7/pdf?download=1");
  });
});

describe("call", () => {
  it("asks under /api/v1, with the body as JSON, and answers what the server said", async () => {
    fetchMock.mockResolvedValue(json({ id: 7, number: "INV-0007" }, 201));
    const answer = await call<{ number: string }>("POST", "/invoices", { customer_id: 3 });
    expect(answer.number).toBe("INV-0007");
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/invoices");
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe('{"customer_id":3}');
    expect((init?.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
  });

  it("sends no body and no content type when there is nothing to send, and passes the abort signal on", async () => {
    fetchMock.mockResolvedValue(json({ items: [] }));
    const stop = new AbortController();
    await call("GET", "/invoices", undefined, stop.signal);
    const init = fetchMock.mock.calls[0]?.[1];
    expect(init?.body).toBeUndefined();
    expect(init?.headers).toEqual({ Accept: "application/json", "Accept-Language": "en" });
    expect(init?.signal).toBe(stop.signal);
  });

  it("answers nothing to a 204", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await expect(call("DELETE", "/invoices/7")).resolves.toBeUndefined();
  });

  it("throws the server's refusal, with its words, its code, its details and the request's ID", async () => {
    fetchMock.mockResolvedValue(
      json(
        { error: "That invoice is already paid.", code: "conflict", details: { status: "paid" }, request_id: "req-9" },
        409,
      ),
    );
    const refused = await call("POST", "/invoices/7/void", {}).catch((e: unknown) => e);
    expect(refused).toBeInstanceOf(ApiError);
    const e = refused as ApiError;
    expect([e.status, e.message, e.code, e.details, e.requestId]).toEqual([
      409,
      "That invoice is already paid.",
      "conflict",
      { status: "paid" },
      "req-9",
    ]);
    expect(isRefusal(e, "conflict")).toBe(true);
    expect(isRefusal(e, "not_found")).toBe(false);
    expect(errorMessage(e)).toBe("That invoice is already paid.");
  });

  it("says a failure of the server's own in the interface's words, keeping its request ID for support", async () => {
    fetchMock.mockResolvedValue(json({ error: "internal error", code: "internal_error", request_id: "5d6d0aae" }, 500));
    const e = await call("GET", "/invoices").catch((x: unknown) => x);
    expect(e).toMatchObject({ status: 500, code: "internal_error", requestId: "5d6d0aae" });
    expect(errorMessage(e)).toBe(en.errors.internal);
  });

  it("says the status when a refusal has no words of its own", async () => {
    fetchMock.mockResolvedValue(new Response("<html>bad gateway</html>", { status: 502, statusText: "Bad Gateway" }));
    await expect(call("GET", "/invoices")).rejects.toThrow("502 Bad Gateway");
  });

  it("says, in the interface's language, that the server could not be reached when there was no answer", async () => {
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    const e = await call("GET", "/invoices").catch((x: unknown) => x);
    expect(errorMessage(e)).toBe(en.errors.unreachable);
  });

  it("tells who listens of a 401, with the path, until they stop listening", async () => {
    const heard: string[] = [];
    const stop = onUnauthorized((path) => heard.push(path));
    // A body is read once, so each call is answered with one of its own.
    fetchMock.mockImplementation(() => Promise.resolve(json({ error: "Sign in again.", code: "unauthorized" }, 401)));
    await call("GET", "/invoices").catch(() => undefined);
    await call("GET", "/portal/invoices?page=2").catch(() => undefined);
    const others: string[] = [];
    const stopOthers = onUnauthorized((path) => others.push(path));
    // Stopping twice, as a page gone from twice might, leaves the other listeners be.
    stop();
    stop();
    await call("GET", "/invoices").catch(() => undefined);
    stopOthers();
    expect(heard).toEqual(["/invoices", "/portal/invoices?page=2"]);
    expect(others).toEqual(["/invoices"]);
  });

  it("tells nobody of a sign-in refused, which ends no session", async () => {
    const heard: string[] = [];
    const stop = onUnauthorized((path) => heard.push(path));
    fetchMock.mockResolvedValue(
      json({ error: "That username and password do not match.", code: "invalid_credentials" }, 401),
    );
    const e = await call("POST", "/admin/sessions", { username: "sortiz", password: "x" }).catch((x: unknown) => x);
    stop();
    expect(heard).toEqual([]);
    expect(isRefusal(e, "invalid_credentials")).toBe(true);
  });
});

describe("refusal", () => {
  it("builds the same error for a request made without call", () => {
    const e = refusal("/uploads", 413, "Payload Too Large", { error: "The file is too large.", code: "too_large" });
    expect([e.status, e.message, e.code]).toEqual([413, "The file is too large.", "too_large"]);
  });
});

describe("upload", () => {
  it("sends the file as a form's field file, with the fields beside it, and answers what the server said", async () => {
    fetchMock.mockResolvedValue(json({ id: 12, purpose: "logo" }, 201));
    const file = new Blob(["\x89PNG"], { type: "image/png" });
    const answer = await upload<{ id: number }>("/admin/settings/branding/files", file, "logo.png", {
      purpose: "logo",
    });
    expect(answer.id).toBe(12);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/admin/settings/branding/files");
    expect(init?.method).toBe("POST");
    expect(init?.headers).toEqual({ Accept: "application/json", "Accept-Language": "en" });
    const form = init?.body as FormData;
    expect(form.get("purpose")).toBe("logo");
    expect((form.get("file") as File).name).toBe("logo.png");
  });

  it("throws the server's refusal", async () => {
    fetchMock.mockResolvedValue(
      json({ error: "The file is larger than 2 MB, the most this takes.", code: "too_large" }, 413),
    );
    const refused = upload("/admin/settings/branding/files", new Blob([]), "big.png");
    await expect(refused).rejects.toMatchObject({ status: 413, code: "too_large" });
  });

  it("says what the status says when the server's answer is not JSON", async () => {
    fetchMock.mockResolvedValue(new Response("<html>", { status: 502, statusText: "Bad Gateway" }));
    await expect(upload("/admin/settings/branding/files", new Blob([]), "a.png")).rejects.toMatchObject({
      status: 502,
      message: "502 Bad Gateway",
    });
  });
});
