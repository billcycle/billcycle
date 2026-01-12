// SPDX-License-Identifier: Apache-2.0
// What the end-to-end tests and the server they run against agree on.

// A port of its own, so that a server somebody has running (the Go server on 8080, the development server on 18086)
// is never the one under test.
export const PORT = Number(process.env.E2E_PORT ?? 19086);
export const ADDRESS = `http://127.0.0.1:${PORT}`;

// The first Admin, added as somebody installing BillCycle adds one (billcycle admins add), with the password they would
// choose at their first sign-in (e2e/global-setup.ts). A test that needs admin signs in as them, and adds the people it
// uses itself.
export const ADMIN = {
  username: "admin",
  name: "Robin Hale",
  email: "robin@example.com",
  password: "orchard-signal-velvet-31",
} as const;
