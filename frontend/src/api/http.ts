// SPDX-License-Identifier: Apache-2.0
// How the interface calls BillCycle's API: one request function, and the error it throws when the server refuses.

import { t } from "@/i18n";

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

// Who hears that the server answered 401, which is how it says a session has ended, and for which call. Staff and
// customers sign in separately, and a 401 from one session says nothing of the other: the path tells them apart. The
// stores that keep who is signed in listen, and so does the router; this file can import neither, because they import
// it.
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

// refusal is the ApiError for a refused request. It is exported for a request made without call(), such as an upload
// that reports its progress.
export function refusal(path: string, status: number, statusText: string, data: Refused): ApiError {
  if (status === 401) {
    for (const listener of [...unauthorizedListeners]) {
      listener(path);
    }
  }
  return new ApiError(
    status,
    data.error || `${status} ${statusText}`.trim(),
    data.code ?? "",
    data.details ?? {},
    data.request_id ?? "",
  );
}

// call makes a request to the API under /api/v1 and returns its JSON, or throws an ApiError with the server's words.
// path is what follows /api/v1, with its query. The session cookie goes with it on its own: the API is on the same
// origin.
export async function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    method,
    signal,
    headers:
      body === undefined
        ? { Accept: "application/json" }
        : { Accept: "application/json", "Content-Type": "application/json" },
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
