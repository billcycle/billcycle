// SPDX-License-Identifier: Apache-2.0
// How the interface calls BillCycle's API: one request function, and the error it throws when the server refuses.

import { i18n, t } from "@/i18n";

// ApiError is a request the server refused, with the reason it gave: the words a person can be shown (message), the
// code the interface decides by (the server's apierr codes, which are API contract), what the server added to it
// (details) and the request's ID, which support can find in the server's log.
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly code = "",
    readonly details: Record<string, unknown> = {},
    readonly requestId = "",
  ) {
    super(message);
  }
}

// Refused is what the server sends when it refuses a request (response.Fail on the Go side).
export interface Refused {
  error?: string;
  code?: string;
  details?: Record<string, unknown>;
  request_id?: string;
}

// errorMessage is what to tell a person of a call that failed: what the server said when it refused, and that it could
// not be reached when there was no answer.
export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : t("errors.unreachable");
}

// isRefusal says whether e is the server refusing with this code, which is how a page tells a refusal it has words of
// its own for from the rest.
export function isRefusal(e: unknown, code: string): e is ApiError {
  return e instanceof ApiError && e.code === code;
}

// Who hears that the server answered 401 unauthorized, which is how it says a session has ended, and for which call.
// Staff and customers sign in separately, and a 401 from one session says nothing of the other: the path tells them
// apart. The stores that keep who is signed in listen; this file cannot import them, because they import it.
//
// A 401 with another code is a sign-in refused (a wrong password, a temporary password that has expired), which ends no
// session, and is the sign-in page's to say.
const unauthorizedListeners: ((path: string) => void)[] = [];

// onUnauthorized adds a listener, and returns what removes it again.
export function onUnauthorized(listener: (path: string) => void): () => void {
  unauthorizedListeners.push(listener);
  return () => {
    const at = unauthorizedListeners.indexOf(listener);
    if (at >= 0) {
      unauthorizedListeners.splice(at, 1);
    }
  };
}

// refusedField is the field of a form the server named when it refused what was typed in it (a 422's details.field), so
// that the page can say what went wrong under that field. It is empty when the server named none.
export function refusedField(e: unknown): string {
  return e instanceof ApiError && typeof e.details.field === "string" ? e.details.field : "";
}

// refusal is the ApiError for a refused request. It is exported for a request made without call(), such as an upload
// that reports its progress.
//
// A failure of the server's own (code internal_error, apierr.CodeInternal) is said in the interface's words: the server
// keeps what went wrong to its log, found by the request's ID, and says only "internal error", which tells a person
// nothing they can act on.
export function refusal(path: string, status: number, statusText: string, data: Refused): ApiError {
  if (status === 401 && data.code === "unauthorized") {
    for (const listener of [...unauthorizedListeners]) {
      listener(path);
    }
  }
  return new ApiError(
    status,
    data.code === "internal_error" ? t("errors.internal") : data.error || `${status} ${statusText}`.trim(),
    data.code ?? "",
    data.details ?? {},
    data.request_id ?? "",
  );
}

// apiURL is the address of what the API serves at path (what follows /api/v1, with its query), for the browser to open
// itself rather than through call(): a PDF, which it shows in its own viewer or saves.
export function apiURL(path: string): string {
  return `/api/v1${path}`;
}

// asking is the headers every request goes with: that it takes JSON, and the language the page is in, for the server to
// say a refusal in. The browser's own would say the languages it was set up with, whichever the page is in.
export function asking(): Record<string, string> {
  return { Accept: "application/json", "Accept-Language": i18n.global.locale.value };
}

// call makes a request to the API under /api/v1 and returns its JSON, or throws an ApiError with the server's words.
// path is what follows /api/v1, with its query. The session cookie goes with it on its own: the API is on the same
// origin.
export async function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(apiURL(path), {
    method,
    signal,
    headers: body === undefined ? asking() : { ...asking(), "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 204) {
    return undefined as T;
  }
  const data = (await res.json().catch(() => ({}))) as Refused;
  if (!res.ok) {
    throw refusal(path, res.status, res.statusText, data);
  }
  return data as T;
}

// upload sends a file to the API under /api/v1, as the field "file" of a multipart form with fields beside it, and
// returns the JSON the server answers, or throws an ApiError with the server's words. The browser writes the form's
// content type, with the boundary between its parts.
export async function upload<T>(
  path: string,
  file: Blob,
  name: string,
  fields: Record<string, string> = {},
): Promise<T> {
  const form = new FormData();
  for (const [field, value] of Object.entries(fields)) {
    form.append(field, value);
  }
  form.append("file", file, name);
  const res = await fetch(apiURL(path), { method: "POST", headers: asking(), body: form });
  const data = (await res.json().catch(() => ({}))) as Refused;
  if (!res.ok) {
    throw refusal(path, res.status, res.statusText, data);
  }
  return data as T;
}
