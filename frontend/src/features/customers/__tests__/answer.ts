// SPDX-License-Identifier: Apache-2.0
// A server for the tests of the customer pages: each request answered by its method and address, as many times as it
// is asked, so that a page that reads in another order still gets its answers.

import type { Mock } from "vitest";

import { json } from "@/__tests__/staff";

export type Answers = Record<string, unknown | (() => Response)>;

// answer makes fetchMock answer each "METHOD /path" in answers: a function makes the response, anything else is the
// body of a 200. A request nobody answers fails the test that made it.
export function answer(fetchMock: Mock<typeof fetch>, answers: Answers): void {
  fetchMock.mockImplementation((input, init) => {
    const key = `${init?.method ?? "GET"} ${String(input).replace(/^\/api\/v1/, "")}`;
    if (!(key in answers)) {
      return Promise.reject(new Error(`nobody answers ${key}`));
    }
    const a = answers[key];
    return Promise.resolve(typeof a === "function" ? (a as () => Response)() : json(a));
  });
}

// asked are the requests made, as "METHOD /path".
export function asked(fetchMock: Mock<typeof fetch>): string[] {
  return fetchMock.mock.calls.map(
    ([input, init]) => `${init?.method ?? "GET"} ${String(input).replace(/^\/api\/v1/, "")}`,
  );
}

// sent is the body of the last request made to key.
export function sent(fetchMock: Mock<typeof fetch>, key: string): unknown {
  const calls = fetchMock.mock.calls.filter(
    ([input, init]) => `${init?.method ?? "GET"} ${String(input).replace(/^\/api\/v1/, "")}` === key,
  );
  const body = calls.at(-1)?.[1]?.body;
  return body === undefined ? undefined : JSON.parse(String(body));
}
