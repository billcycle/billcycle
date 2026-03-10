// SPDX-License-Identifier: Apache-2.0
// What the end-to-end tests and the server they run against agree on.

// A port of its own, so that a server somebody has running (the Go server on 8080, the development server on 18086)
// is never the one under test.
export const PORT = Number(process.env.E2E_PORT ?? 19086);
export const ADDRESS = `http://127.0.0.1:${PORT}`;

// A test of a new install starts a server of its own (e2e/setup.spec.ts), on a port of its own: this one, plus its place
// among the tests running at once.
export const NEW_INSTALLS = PORT + 50;

// The first Admin, added as somebody installing BillCycle adds one (billcycle admins add), with the password they would
// choose at their first sign-in (e2e/global-setup.ts). A test that needs admin signs in as them, and adds the people it
// uses itself.
export const ADMIN = {
  username: "admin",
  name: "Robin Hale",
  email: "robin@example.com",
  password: "orchard-signal-velvet-31",
} as const;

// Home's heading for somebody signed in, by their first name. Home is the first day's page, welcoming, until the shared
// server has sent an invoice, and greets them after; other tests send invoices, so a test that does not send one itself
// takes either.
export function home(first: string): RegExp {
  return new RegExp(`^(Welcome to BillCycle|Hello, ${first})$`);
}
