// SPDX-License-Identifier: Apache-2.0
// A server for the tests of admin's pages: each request answered by its method and address, as many times as it is
// asked, so that a page that reads in another order still gets its answers.

import { flushPromises } from "@vue/test-utils";
import type { Mock } from "vitest";

import { json } from "@/__tests__/staff";

export type Answers = Record<string, unknown | (() => Response)>;

// answer makes fetchMock answer each "METHOD /path" in answers: a function makes the response, anything else is the
// body of a 200. A path given with its query answers that query alone, and one given without answers it with any, for
// a page that asks as something is typed. A request nobody answers fails the test that made it.
export function answer(fetchMock: Mock<typeof fetch>, answers: Answers): void {
  fetchMock.mockImplementation((input, init) => {
    const asked = `${init?.method ?? "GET"} ${String(input).replace(/^\/api\/v1/, "")}`;
    const key = asked in answers ? asked : asked.replace(/\?.*$/, "");
    if (!(key in answers)) {
      return Promise.reject(new Error(`nobody answers ${asked}`));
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

// held is an answer the test keeps back until it gives it, for what a page says while it waits, or does once it has
// been left. answer goes in the answers; give answers with a response, or with the body of a 200, and waits until the
// page has done what it does with it.
export function held(): { answer: () => Response; give: (a: unknown) => Promise<void> } {
  let resolve!: (r: Response) => void;
  const kept = new Promise<Response>((r) => (resolve = r));
  return {
    answer: () => kept as unknown as Response,
    give: async (a) => {
      resolve(a instanceof Response ? a : json(a));
      await flushPromises();
    },
  };
}
